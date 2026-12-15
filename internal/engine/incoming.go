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
const IncomingMaxOpen = 1000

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
	var res IncomingResult
	var evs []notify.Event
	var sevs []string
	err := r.e.store.IncomingTx(ctx, func(tx *store.Tx) error {
		res, evs = IncomingResult{}, nil // işlem yeniden denenirse baştan
		open, err := store.CountOpenIncomingAlertsTx(ctx, tx, r.m.ID)
		if err != nil {
			return err
		}
		for i := range p.Alerts {
			a := &p.Alerts[i]
			prev, err := store.IncomingAlertTx(ctx, tx, r.m.ID, a.Fingerprint)
			exists := err == nil
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return err
			}
			if a.Status == incoming.StatusFiring {
				if exists && prev.Status == store.IncomingFiring {
					// D2: açık uyarının tekrarı: yeni olay ve bildirim yok.
					prev.LastSeen, prev.Severity = now.Unix(), a.Severity
					if err := store.UpsertIncomingAlertTx(ctx, tx, prev, false); err != nil {
						return err
					}
					res.Updated++
					continue
				}
				if open >= IncomingMaxOpen {
					res.Ignored++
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
				open++
				res.Opened++
				evs = append(evs, r.incomingEvent(notify.KindIncoming, now, id, a, cfg, 0))
				continue
			}
			// resolved
			if !exists || prev.Status != store.IncomingFiring {
				res.Ignored++
				continue
			}
			at := a.ResolvedAt(now)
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
			if closed {
				evs = append(evs, r.incomingEvent(notify.KindIncomingResolved, now, prev.IncidentID, a, cfg,
					time.Unix(at.Unix(), 0).Sub(time.Unix(started, 0))))
			}
		}
		sevs, err = store.OpenIncomingSeveritiesTx(ctx, tx, r.m.ID)
		return err
	})
	if err != nil {
		r.e.log.Error("gelen uyarı işlenemedi", "monitor", r.m.Name, "hata", err)
		return IncomingResult{}, err
	}
	if res.Ignored > 0 && res.Opened+res.Resolved+res.Updated < len(p.Alerts) {
		r.e.log.Debug("gelen uyarı: yok sayılanlar", "monitor", r.m.Name, "sayi", res.Ignored)
	}
	inMaint := r.e.InMaintenance(r.m.ID, now)
	r.incomingBeat(ctx, now, cfg, sevs, inMaint)
	for _, ev := range evs {
		r.e.hub.Publish("incident", map[string]any{"incident_id": ev.IncidentID, "kind": store.IncidentIncoming, "monitor_id": r.m.ID})
		if !inMaint { // D10: bakımda olay açılır, bildirim gitmez
			r.e.notifier.Notify(ev)
		}
	}
	return res, nil
}

// incomingEvent gelen uyarı bildirimi; şiddet down_severities dışındaysa uyarı seviyesi.
func (r *runner) incomingEvent(kind string, now time.Time, incidentID int64, a *incoming.Alert, cfg check.IncomingConfig, downtime time.Duration) notify.Event {
	ev := notify.Event{
		Kind: kind, MonitorID: r.m.ID, MonitorName: r.m.Name, MonitorType: r.m.Type,
		Target: r.checker.Target(r.m.Config), Message: a.Message, Time: now, Downtime: downtime,
		URL: r.e.MonitorURL(r.m.ID), IncidentID: incidentID, IncidentURL: r.e.IncidentURL(incidentID),
		AlertTitle: a.Title, AlertFP: a.Fingerprint, Severity: a.Severity, Level: notify.LevelCritical,
	}
	if !cfg.IsDown(a.Severity) {
		ev.Level = notify.LevelWarning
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
