package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/incoming"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Gelen uyarı (ÜRÜN-19, docs/GELEN-UYARI-TASARIM.md D2-D4, D7, D10).
// API işleyicisi ayrıştırılmış isteği Incoming ile runner goroutine'ine iletir;
// açma/kapama ve durum hesabı tek goroutine'de, tek DB işleminde yapılır.

// IncomingMaxOpen monitör başına aynı anda en çok açık uyarı (D9).
var IncomingMaxOpen = 1000 // testler küçültür

// incomingIdle incoming runner'ının zamanlayıcısı: denetim yok, yalnız istek.
const incomingIdle = 24 * time.Hour

// IncomingResult isteğin özeti (D11 yanıtı).
type IncomingResult struct {
	Opened   int `json:"opened"`
	Resolved int `json:"resolved"`
	Updated  int `json:"updated"`
	Ignored  int `json:"ignored"`
}

type incomingReq struct {
	p     *incoming.Payload
	reply chan incomingReply
}

type incomingReply struct {
	res IncomingResult
	err error
}

// Incoming ayrıştırılmış isteği monitörün runner'ına iletir ve sonucu bekler.
// Runner yoksa ya da durdurulduysa ErrPushPaused.
func (e *Engine) Incoming(ctx context.Context, monitorID int64, p *incoming.Payload) (IncomingResult, error) {
	e.mu.Lock()
	r := e.runners[monitorID]
	e.mu.Unlock()
	if r == nil {
		return IncomingResult{}, ErrPushPaused
	}
	req := incomingReq{p: p, reply: make(chan incomingReply, 1)}
	select {
	case r.incCh <- req:
	case <-r.done:
		return IncomingResult{}, ErrPushPaused
	case <-ctx.Done():
		return IncomingResult{}, ctx.Err()
	}
	select {
	case rep := <-req.reply:
		return rep.res, rep.err
	case <-ctx.Done():
		return IncomingResult{}, ctx.Err()
	}
}

// handleIncoming runner goroutine'inde çalışır.
func (r *runner) handleIncoming(p *incoming.Payload) (IncomingResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	now := r.e.now()
	cfg := check.IncomingConfigOf(r.m.Config)
	// Bağımlılık (ÜRÜN-2): üst monitör DOWN ise yeni uyarıların bildirimi
	// bastırılır; olay açılır, geçmişe "üst monitör kapalı" yazılır.
	depName, depDown, _ := r.parentState(ctx)
	servers := r.incomingServerIndex(ctx, cfg)
	var res IncomingResult
	var evs []notify.Event
	var sevs []string
	err := r.e.store.IncomingTx(ctx, func(tx *store.Tx) error {
		res, evs = IncomingResult{}, nil // işlem yeniden denenirse baştan
		open, err := store.CountOpenIncomingAlertsTx(ctx, tx, r.m.ID)
		if err != nil {
			return err
		}
		quota, err := store.IncomingAlertTx(ctx, tx, r.m.ID, store.IncomingQuotaFP)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		quotaOpen := err == nil && quota.Status == store.IncomingFiring
		if quotaOpen {
			open-- // kota olayı sınıra sayılmaz
		}
		dropped := 0
		for i := range p.Alerts {
			a := &p.Alerts[i]
			if a.Fingerprint == store.IncomingQuotaFP { // ayrılmış ad
				res.Ignored++
				continue
			}
			// D12: ilk eşleşen kural; yok sayma yalnız yeni firing'e
			// (açık uyarının düzelmesi her zaman işlenir).
			route := cfg.Route(a.Labels)
			if route != nil && route.Severity != "" {
				a.Severity = route.Severity
			}
			prev, err := store.IncomingAlertTx(ctx, tx, r.m.ID, a.Fingerprint)
			exists := err == nil
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return err
			}
			if a.Status == incoming.StatusFiring {
				if exists && prev.Status == store.IncomingFiring {
					// D2: açık uyarının tekrarı: yeni olay ve bildirim yok;
					// şiddet ya da açıklama değiştiyse geçmişe kayıt.
					if err := incomingChange(ctx, tx, now, prev.IncidentID, a, p.Source); err != nil {
						return err
					}
					prev.LastSeen, prev.Severity = now.Unix(), a.Severity
					if err := store.UpsertIncomingAlertTx(ctx, tx, prev, false); err != nil {
						return err
					}
					res.Updated++
					continue
				}
				if route != nil && route.Drop {
					res.Ignored++
					continue
				}
				if open >= IncomingMaxOpen {
					res.Ignored++
					dropped++
					continue
				}
				data, _ := json.Marshal(a.Data(p.Source))
				id, err := store.OpenIncomingIncidentTx(ctx, tx, r.m.ID, now.Unix(), a.Title, string(data))
				if err != nil {
					return err
				}
				if err := store.UpsertIncomingAlertTx(ctx, tx, store.IncomingAlert{MonitorID: r.m.ID, Fingerprint: a.Fingerprint,
					IncidentID: id, Status: store.IncomingFiring, Severity: a.Severity, FirstSeen: now.Unix(), LastSeen: now.Unix()}, true); err != nil {
					return err
				}
				// D12 server_label: her yeni firing'de yeniden belirlenir.
				if err := store.SetIncomingAlertServerTx(ctx, tx, r.m.ID, a.Fingerprint, servers.match(cfg, a.Labels)); err != nil {
					return err
				}
				open++
				res.Opened++
				if depDown {
					if err := store.AddIncidentEventTx(ctx, tx, id, store.IncidentEvent{Time: now.Unix(), Kind: store.EventDependency,
						Message: "Üst monitör " + depName + " kapalı",
						Data:    store.EventData(map[string]any{"parent_id": r.m.DependsOn, "parent": depName, "state": depSuppressed})}); err != nil {
						return err
					}
					continue
				}
				evs = append(evs, routed(r.incomingEvent(notify.KindIncoming, now, id, a, cfg, 0), route))
				continue
			}
			// resolved
			if !exists || prev.Status != store.IncomingFiring {
				res.Ignored++
				continue
			}
			at := a.ResolvedAt(now)
			muted, err := store.IncidentHasEventTx(ctx, tx, prev.IncidentID, store.EventDependency)
			if err != nil {
				return err
			}
			started, closed, err := store.ResolveIncomingIncidentTx(ctx, tx, prev.IncidentID, at.Unix(), "")
			if err != nil {
				return err
			}
			prev.Status, prev.LastSeen = store.IncomingResolved, now.Unix()
			if err := store.UpsertIncomingAlertTx(ctx, tx, prev, false); err != nil {
				return err
			}
			open--
			res.Resolved++
			if closed && !muted { // bildirimi gitmemiş uyarının düzelmesi de gitmez
				evs = append(evs, routed(r.incomingEvent(notify.KindIncomingResolved, now, prev.IncidentID, a, cfg,
					time.Unix(at.Unix(), 0).Sub(time.Unix(started, 0))), route))
			}
		}
		ev, err := r.incomingQuota(ctx, tx, now, cfg, quota, quotaOpen, open, dropped)
		if err != nil {
			return err
		}
		if ev != nil {
			evs = append(evs, *ev)
		}
		sevs, err = store.OpenIncomingSeveritiesTx(ctx, tx, r.m.ID)
		return err
	})
	if err != nil {
		r.e.log.Error("gelen uyarı işlenemedi", "monitor", r.m.Name, "hata", err)
		return IncomingResult{}, err
	}
	r.incomingFinish(ctx, now, cfg, sevs, evs)
	return res, nil
}

// incomingFinish işlem sonrası: kalp atışı, SSE ve bildirimler.
func (r *runner) incomingFinish(ctx context.Context, now time.Time, cfg check.IncomingConfig, sevs []string, evs []notify.Event) {
	inMaint := r.e.InMaintenance(r.m.ID, now)
	r.incomingBeat(ctx, now, cfg, sevs, inMaint)
	for _, ev := range evs {
		r.e.hub.Publish("incident", map[string]any{"incident_id": ev.IncidentID, "kind": store.IncidentIncoming, "monitor_id": r.m.ID})
		if !inMaint { // D10: bakımda olay açılır, bildirim gitmez
			r.e.notifier.Notify(ev)
		}
	}
}

// IncomingAutoResolveMsg D7 zaman aşımıyla kapanma kaydı.
const IncomingAutoResolveMsg = "Kaynak bildirmedi, zaman aşımıyla kapandı"

// incomingSweep otomatik kapanma taraması aralığı (birim cinsinden; üretimde 1 dk).
const incomingSweep = 60

// incomingDelay incoming runner'ının sıradaki uyanması: auto_resolve_min
// açıksa dakikada bir tarama, değilse yalnız gelen istekler.
func (r *runner) incomingDelay() time.Duration {
	if check.IncomingConfigOf(r.m.Config).AutoResolveMin > 0 {
		return r.unit(incomingSweep)
	}
	return incomingIdle
}

// incomingAutoResolve D7: auto_resolve_min boyunca yeniden firing gelmeyen
// açık uyarıların olaylarını kapatır; düzelme bildirimi gider (bildirimi
// bastırılmış uyarınınki gitmez). Kota olayı kendi kuralıyla kapanır.
func (r *runner) incomingAutoResolve() {
	cfg := check.IncomingConfigOf(r.m.Config)
	if cfg.AutoResolveMin <= 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	now := r.e.now()
	before := now.Add(-time.Duration(cfg.AutoResolveMin) * time.Minute).Unix()
	var evs []notify.Event
	var sevs []string
	n := 0
	err := r.e.store.IncomingTx(ctx, func(tx *store.Tx) error {
		evs, n = nil, 0
		stale, err := store.StaleIncomingAlertsTx(ctx, tx, r.m.ID, before)
		if err != nil || len(stale) == 0 {
			return err
		}
		for _, prev := range stale {
			muted, err := store.IncidentHasEventTx(ctx, tx, prev.IncidentID, store.EventDependency)
			if err != nil {
				return err
			}
			started, closed, err := store.ResolveIncomingIncidentTx(ctx, tx, prev.IncidentID, now.Unix(), IncomingAutoResolveMsg)
			if err != nil {
				return err
			}
			title := titleOr(prev)
			prev.Status = store.IncomingResolved
			if err := store.UpsertIncomingAlertTx(ctx, tx, prev, false); err != nil {
				return err
			}
			n++
			if closed && !muted {
				a := &incoming.Alert{Fingerprint: prev.Fingerprint, Severity: prev.Severity, Title: title, Message: IncomingAutoResolveMsg}
				ev := r.incomingEvent(notify.KindIncomingResolved, now, prev.IncidentID, a, cfg, now.Sub(time.Unix(started, 0)))
				if len(cfg.Routes) > 0 {
					// Etiketler saklanmadığı için kural bilinmez: düzelme yalnız
					// sorun bildirimini almış kanallara gider (dispatcher withDelivered).
					ev.Channels = []int64{}
				}
				evs = append(evs, ev)
			}
		}
		open, err := store.CountOpenIncomingAlertsTx(ctx, tx, r.m.ID)
		if err != nil {
			return err
		}
		quota, err := store.IncomingAlertTx(ctx, tx, r.m.ID, store.IncomingQuotaFP)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		quotaOpen := err == nil && quota.Status == store.IncomingFiring
		if quotaOpen {
			open--
		}
		ev, err := r.incomingQuota(ctx, tx, now, cfg, quota, quotaOpen, open, 0)
		if err != nil {
			return err
		}
		if ev != nil {
			evs = append(evs, *ev)
		}
		sevs, err = store.OpenIncomingSeveritiesTx(ctx, tx, r.m.ID)
		return err
	})
	if err != nil {
		r.e.log.Error("gelen uyarı otomatik kapanma yapılamadı", "monitor", r.m.Name, "hata", err)
		return
	}
	if n == 0 {
		return
	}
	r.incomingFinish(ctx, now, cfg, sevs, evs)
}

func titleOr(a store.IncomingAlert) string {
	if a.Title != "" {
		return a.Title
	}
	return "Uyarı"
}

// incomingQuotaSeverity kota olayının şiddeti: varsayılan down_severities
// dışında, monitörü DOWN yapmaz.
const incomingQuotaSeverity = "info"

// incomingQuota D9: sınır aşılınca yeni uyarılar tek "kota doldu" olayında
// toplanır (sessiz kayıp yok); açık uyarı sayısı sınırın altına inince kapanır.
func (r *runner) incomingQuota(ctx context.Context, tx *store.Tx, now time.Time, cfg check.IncomingConfig,
	quota store.IncomingAlert, quotaOpen bool, open, dropped int) (*notify.Event, error) {
	a := &incoming.Alert{Fingerprint: store.IncomingQuotaFP, Severity: incomingQuotaSeverity,
		Title:   "Uyarı kotası doldu",
		Message: fmt.Sprintf("Aynı anda en çok %d açık uyarı tutulur; yeni uyarılar kaydedilmiyor", IncomingMaxOpen)}
	switch {
	case dropped > 0 && quotaOpen:
		return nil, store.AddIncidentEventTx(ctx, tx, quota.IncidentID, store.IncidentEvent{Time: now.Unix(), Kind: store.EventChange,
			Message: fmt.Sprintf("%d uyarı kota nedeniyle kaydedilmedi", dropped),
			Data:    store.EventData(map[string]any{"dropped": dropped})})
	case dropped > 0:
		data, _ := json.Marshal(map[string]any{"source": "bekci", "fingerprint": a.Fingerprint, "severity": a.Severity,
			"limit": IncomingMaxOpen, "dropped": dropped})
		id, err := store.OpenIncomingIncidentTx(ctx, tx, r.m.ID, now.Unix(), a.Title, string(data))
		if err != nil {
			return nil, err
		}
		if err := store.UpsertIncomingAlertTx(ctx, tx, store.IncomingAlert{MonitorID: r.m.ID, Fingerprint: a.Fingerprint,
			IncidentID: id, Status: store.IncomingFiring, Severity: a.Severity, FirstSeen: now.Unix(), LastSeen: now.Unix()}, true); err != nil {
			return nil, err
		}
		if err := store.AddIncidentEventTx(ctx, tx, id, store.IncidentEvent{Time: now.Unix(), Kind: store.EventChange,
			Message: fmt.Sprintf("%d uyarı kota nedeniyle kaydedilmedi", dropped),
			Data:    store.EventData(map[string]any{"dropped": dropped})}); err != nil {
			return nil, err
		}
		ev := r.incomingEvent(notify.KindIncoming, now, id, a, cfg, 0)
		return &ev, nil
	case quotaOpen && open < IncomingMaxOpen:
		started, closed, err := store.ResolveIncomingIncidentTx(ctx, tx, quota.IncidentID, now.Unix(), "Açık uyarı sayısı sınırın altına indi")
		if err != nil {
			return nil, err
		}
		quota.Status, quota.LastSeen = store.IncomingResolved, now.Unix()
		if err := store.UpsertIncomingAlertTx(ctx, tx, quota, false); err != nil {
			return nil, err
		}
		if !closed {
			return nil, nil
		}
		ev := r.incomingEvent(notify.KindIncomingResolved, now, quota.IncidentID, a, cfg, now.Sub(time.Unix(started, 0)))
		return &ev, nil
	}
	return nil, nil
}

// incomingChange D2: açık uyarının şiddeti ya da açıklaması değiştiyse olayın
// data'sını günceller ve işlem geçmişine "change" kaydı yazar.
func incomingChange(ctx context.Context, tx *store.Tx, now time.Time, incidentID int64, a *incoming.Alert, source string) error {
	old, err := store.IncomingIncidentDataTx(ctx, tx, incidentID)
	if errors.Is(err, store.ErrNotFound) {
		return nil // olay silinmiş ya da elle kapatılmış
	}
	if err != nil {
		return err
	}
	var prev struct {
		Severity    string            `json:"severity"`
		Annotations map[string]string `json:"annotations"`
	}
	_ = json.Unmarshal([]byte(old), &prev)
	desc := a.Annotations["description"]
	sevChanged := prev.Severity != a.Severity
	descChanged := prev.Annotations["description"] != desc
	if !sevChanged && !descChanged {
		return nil
	}
	var parts []string
	evData := map[string]any{}
	if sevChanged {
		parts = append(parts, fmt.Sprintf("Şiddet %s -> %s", prev.Severity, a.Severity))
		evData["severity_from"], evData["severity_to"] = prev.Severity, a.Severity
	}
	if descChanged {
		parts = append(parts, "Açıklama değişti")
		evData["description"] = a.Message
	}
	data, _ := json.Marshal(a.Data(source))
	return store.UpdateIncomingIncidentTx(ctx, tx, incidentID, string(data), store.IncidentEvent{Time: now.Unix(),
		Kind: store.EventChange, Message: strings.Join(parts, "; "), Data: store.EventData(evData)})
}

// incomingEvent gelen uyarı bildirimi; şiddet down_severities dışındaysa uyarı seviyesi.
func (r *runner) incomingEvent(kind string, now time.Time, incidentID int64, a *incoming.Alert, cfg check.IncomingConfig, downtime time.Duration) notify.Event {
	ev := notify.Event{
		Kind: kind, MonitorID: r.m.ID, MonitorName: r.m.Name, MonitorType: r.m.Type,
		Target: r.checker.Target(r.m.Config), Message: a.Message, Time: now, Downtime: downtime,
		URL: r.e.MonitorURL(r.m.ID), IncidentID: incidentID, IncidentURL: r.e.IncidentURL(incidentID),
		AlertTitle: a.Title, AlertFP: a.Fingerprint, Severity: a.Severity, Level: notify.LevelCritical,
		Note: r.m.Description, Runbook: r.m.RunbookURL,
	}
	if !cfg.IsDown(a.Severity) {
		ev.Level = notify.LevelWarning
	}
	return ev
}

// routed eşleme kuralı kanal belirtiyorsa bildirim yalnız onlara gider.
func routed(ev notify.Event, route *check.IncomingRoute) notify.Event {
	if route != nil && len(route.Channels) > 0 {
		ev.Channels = append([]int64(nil), route.Channels...)
	}
	return ev
}

// incomingStatus açık uyarıların şiddetlerinden monitör durumu (D3).
func incomingStatus(cfg check.IncomingConfig, sevs []string) (int, string) {
	if len(sevs) == 0 {
		return store.StatusUp, "Açık uyarı yok"
	}
	var uniq []string
	down := false
	for _, s := range sevs {
		if cfg.IsDown(s) {
			down = true
		}
		if !slices.Contains(uniq, s) {
			uniq = append(uniq, s)
		}
	}
	slices.Sort(uniq)
	msg := fmt.Sprintf("%d uyarı açık (%s)", len(sevs), strings.Join(uniq, ", "))
	if down {
		return store.StatusDown, msg
	}
	return store.StatusUp, msg
}

// incomingBeat her istekte bir kalp atışı yazar (D3); runner'ın kendi olay
// açma/kapama yolu bu türde kullanılmaz (çift bildirim olmasın).
func (r *runner) incomingBeat(ctx context.Context, now time.Time, cfg check.IncomingConfig, sevs []string, inMaint bool) {
	status, msg := incomingStatus(cfg, sevs)
	if inMaint {
		status, msg = store.StatusMaintenance, fmt.Sprintf("Bakımda (%s)", msg)
	}
	var lastChange int64
	if status != store.StatusMaintenance && status != r.confirmed {
		lastChange = now.Unix()
	}
	err := r.e.store.RecordBeat(ctx, store.BeatUpdate{
		Beat:         store.Beat{MonitorID: r.m.ID, Time: now.Unix(), Status: status, PingMs: -1, Message: msg, Location: r.beatLocation(now)},
		LastChangeAt: lastChange,
	})
	if err != nil {
		r.e.log.Error("gelen uyarı kalp atışı kaydedilemedi", "monitor", r.m.Name, "hata", err)
		return
	}
	r.e.rate.add(now, 1)
	if lastChange > 0 {
		r.confirmed, r.m.LastChangeAt = status, lastChange
	}
	r.m.Status, r.m.LastCheckAt, r.m.LastMessage, r.m.LastPingMs = status, now.Unix(), msg, -1
	r.e.hub.Publish("beat", map[string]any{
		"monitor_id": r.m.ID, "status": status, "time": now.Unix(), "ping": -1,
		"message": msg, "last_change_at": r.m.LastChangeAt, "cert_expires_at": r.m.CertExpiresAt, "slow": r.m.Slow,
	})
}
