package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kadirsungurlu/bekci/internal/engine"
	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Kullanıcı başına giden bildirim (test ve örnek) hız sınırı: bir editör
// dışarıya sınırsız istek gönderemesin ya da örnek diziyle mesaj yağmuru
// yapamasın.
const (
	notifTestPerMin     = 10 // test: kullanıcı başına dakikada
	notifSampleInterval = 60 // örnek dizisi: kullanıcı başına saniyede bir kez
)

// notifyLimiter test (dakikalık sabit pencere) ve örnek (asgari aralık)
// isteklerini kullanıcı kimliğine göre sınırlar.
type notifyLimiter struct {
	mu      sync.Mutex
	test    map[int64]*notifWindow
	samples map[int64]int64 // kullanıcı → son örnek dizisi zamanı (unix)
}

type notifWindow struct {
	start int64
	count int
}

func newNotifyLimiter() *notifyLimiter {
	return &notifyLimiter{test: map[int64]*notifWindow{}, samples: map[int64]int64{}}
}

func (l *notifyLimiter) allowTest(uid int64, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	minute := now.Unix() / 60
	w := l.test[uid]
	if w == nil || w.start != minute {
		w = &notifWindow{start: minute}
		l.test[uid] = w
	}
	w.count++
	return w.count <= notifTestPerMin
}

// allowSample izin verirse zamanı kaydeder; aksi halde kalan bekleme (saniye).
func (l *notifyLimiter) allowSample(uid int64, now time.Time) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	sec := now.Unix()
	if last, ok := l.samples[uid]; ok && sec-last < notifSampleInterval {
		return false, int(notifSampleInterval - (sec - last))
	}
	l.samples[uid] = sec
	return true, 0
}

type notificationInput struct {
	Name          string          `json:"name"`
	Type          string          `json:"type"`
	Config        json.RawMessage `json:"config"`
	IsDefault     bool            `json:"is_default"`
	Active        *bool           `json:"active"`
	ApplyExisting bool            `json:"apply_existing"` // mevcut tüm monitörlere bağla

	// Kurallar (eski istemci göndermezse: tüm türler, kural yok).
	// Events: alınacak olay türleri (boş/yok = hepsi). QuietHours: sessiz
	// saatler (yok/null = kapalı). DelayMin: gecikme (dk). EscalateMin:
	// eskalasyon (dk). Lang: kanalın bildirim dili ("" = ayarlardaki).
	Events      []string          `json:"events"`
	QuietHours  *store.QuietHours `json:"quiet_hours"`
	DelayMin    int               `json:"delay_min"`
	EscalateMin int               `json:"escalate_min"`
	Lang        string            `json:"lang"`
	// TagRules etiket kuralları: bu etiketi (= değeri) taşıyan her monitöre
	// açık bağlantıya ek olarak gönderir (yok/null = kural yok; tag_rules.go).
	TagRules []store.TagRule `json:"tag_rules"`
	// Fallback yedek kanal (Mesh-2): yok/null = yeni kanalda kapalı,
	// güncellemede değişmez (eski istemci işareti silmez).
	Fallback *bool `json:"fallback"`
	// GroupSec toplu kesinti özeti penceresi (sn, 0 = kapalı, ÜRÜN-46):
	// yok/null = yeni kanalda kapalı, güncellemede değişmez.
	GroupSec *int `json:"group_sec"`
	// RatePerHour kanal hız sınırı (saatte en çok ileti, 0 = kapalı, ÜRÜN-88):
	// yok/null = yeni kanalda kapalı, güncellemede değişmez.
	RatePerHour *int `json:"rate_per_hour"`
}

// Kural sınırları (dakika).
const (
	maxNotifyDelayMin    = 1440 // 24 saat
	maxNotifyEscalateMin = 1440
	maxNotifyGroupSec    = 600 // saniye; notify.maxGroupSec ile aynı
	maxNotifyRatePerHour = 1000
)

func (in *notificationInput) toNotification() (store.Notification, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 100 {
		return store.Notification{}, errors.New("Ad 1-100 karakter olmalı")
	}
	p, ok := notify.Get(in.Type)
	if !ok {
		return store.Notification{}, errors.New("Geçersiz bildirim tipi")
	}
	cfg, err := p.Normalize(in.Config)
	if err != nil {
		return store.Notification{}, err
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	events := []string{}
	seen := map[string]bool{}
	for _, k := range in.Events {
		k = strings.TrimSpace(k)
		if !notify.ValidKind(k) {
			return store.Notification{}, errors.New("Geçersiz olay türü: " + k)
		}
		if !seen[k] {
			seen[k] = true
			events = append(events, k)
		}
	}
	if sameKindSet(events, notify.DefaultKinds()) {
		events = []string{} // varsayılan küme seçiliyse süzgeç yok (yeni türler de gelsin)
	}
	if in.QuietHours != nil {
		q := *in.QuietHours
		if err := q.Validate(); err != nil {
			return store.Notification{}, err
		}
		in.QuietHours = &q
	}
	if in.DelayMin < 0 || in.DelayMin > maxNotifyDelayMin {
		return store.Notification{}, fmt.Errorf("Gecikme 0-%d dakika olmalı", maxNotifyDelayMin)
	}
	if in.EscalateMin < 0 || in.EscalateMin > maxNotifyEscalateMin {
		return store.Notification{}, fmt.Errorf("Eskalasyon süresi 0-%d dakika olmalı", maxNotifyEscalateMin)
	}
	if in.GroupSec != nil && (*in.GroupSec < 0 || *in.GroupSec > maxNotifyGroupSec) {
		return store.Notification{}, fmt.Errorf("Özet penceresi 0-%d saniye olmalı", maxNotifyGroupSec)
	}
	if in.RatePerHour != nil && (*in.RatePerHour < 0 || *in.RatePerHour > maxNotifyRatePerHour) {
		return store.Notification{}, fmt.Errorf("Hız sınırı saatte 0-%d ileti olmalı", maxNotifyRatePerHour)
	}
	in.Lang = strings.TrimSpace(in.Lang)
	if in.Lang != "" && !i18n.Valid(in.Lang) {
		return store.Notification{}, errors.New("Bildirim dili tr veya en olmalı")
	}
	return store.Notification{Name: in.Name, Type: in.Type, Config: cfg, IsDefault: in.IsDefault, Active: active,
		Events: events, Quiet: in.QuietHours, DelayMin: in.DelayMin, EscalateMin: in.EscalateMin, Lang: in.Lang,
		Fallback: in.Fallback != nil && *in.Fallback, GroupSec: intOr(in.GroupSec, 0),
		RatePerHour: intOr(in.RatePerHour, 0)}, nil
}

// sameKindSet iki tür listesi aynı kümeyi mi anlatıyor (sıra önemsiz)?
func sameKindSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	set := make(map[string]bool, len(a))
	for _, k := range a {
		set[k] = true
	}
	for _, k := range b {
		if !set[k] {
			return false
		}
	}
	return true
}

func masked(n store.Notification) store.Notification {
	n.Config = notify.MaskSecrets(n.Type, n.Config)
	return n
}

func (s *Server) listNotifications(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListNotifications(r.Context())
	if err != nil {
		s.dbError(w, err)
		return
	}
	for i := range list {
		list[i] = masked(list[i])
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) createNotification(w http.ResponseWriter, r *http.Request) {
	var in notificationInput
	if !readJSON(w, r, &in) {
		return
	}
	n, err := in.toNotification()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if n.TagRules, err = s.normalizeTagRules(r.Context(), in.TagRules); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.CreateNotification(r.Context(), &n, in.ApplyExisting); err != nil {
		s.dbError(w, err)
		return
	}
	n, _ = s.store.GetNotification(r.Context(), n.ID) // etiket adlarıyla
	s.audit(r, store.User{}, "notification.create", "notification", n.ID, n.Name, joinDetail(n.Type, tagRulesDetail(n.TagRules), fallbackDetail(false, n.Fallback)))
	writeJSON(w, http.StatusCreated, masked(n))
}

func (s *Server) updateNotification(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	old, err := s.store.GetNotification(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if st, err := s.store.LoadSettings(r.Context()); err == nil && st.SystemMailChannelID == id && keyNoSystemMail(w, r) {
		return
	}
	var in notificationInput
	if !readJSON(w, r, &in) {
		return
	}
	if in.Type == old.Type {
		merged, err := notify.MergeSecrets(in.Type, in.Config, old.Config)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		in.Config = merged
	}
	n, err := in.toNotification()
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	n.ID, n.CreatedAt = id, old.CreatedAt
	if in.GroupSec == nil {
		n.GroupSec = old.GroupSec
	}
	if in.RatePerHour == nil {
		n.RatePerHour = old.RatePerHour
	}
	if in.Fallback == nil {
		n.Fallback = old.Fallback
	}
	if in.TagRules == nil {
		n.TagRules = old.TagRules // eski istemci: kurallar değişmez
	} else if n.TagRules, err = s.normalizeTagRules(r.Context(), in.TagRules); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.UpdateNotification(r.Context(), &n, in.ApplyExisting); err != nil {
		s.dbError(w, err)
		return
	}
	n, _ = s.store.GetNotification(r.Context(), n.ID)
	s.audit(r, store.User{}, "notification.update", "notification", n.ID, n.Name, joinDetail(n.Type, tagRulesDetail(n.TagRules), fallbackDetail(old.Fallback, n.Fallback)))
	writeJSON(w, http.StatusOK, masked(n))
}

func (s *Server) deleteNotification(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	old, err := s.store.GetNotification(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if err := s.store.DeleteNotification(r.Context(), id); err != nil {
		s.dbError(w, err)
		return
	}
	s.audit(r, store.User{}, "notification.delete", "notification", id, old.Name, old.Type)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// testNotification formdaki (henüz kaydedilmemiş olabilir) ayarla test gönderir.
// Kayıtlı bir kanal düzenleniyorsa maskeli gizli alanlar kayıttan tamamlanır.
func (s *Server) testNotification(w http.ResponseWriter, r *http.Request) {
	if !s.notifyRL.allowTest(userFrom(r).ID, s.now()) {
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, "Çok fazla test isteği; bir dakika sonra tekrar deneyin")
		return
	}
	var in struct {
		ID     int64           `json:"id"`
		Type   string          `json:"type"`
		Config json.RawMessage `json:"config"`
		Lang   string          `json:"lang"` // kanalın dili (boş: ayarlardaki)
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Lang != "" && !i18n.Valid(in.Lang) {
		writeError(w, http.StatusBadRequest, "Bildirim dili tr veya en olmalı")
		return
	}
	p, ok := notify.Get(in.Type)
	if !ok {
		writeError(w, http.StatusBadRequest, "Geçersiz bildirim tipi")
		return
	}
	cfg := in.Config
	if in.ID > 0 {
		old, err := s.store.GetNotification(r.Context(), in.ID)
		if err != nil {
			s.dbError(w, err)
			return
		}
		if old.Type == in.Type {
			merged, err := notify.MergeSecrets(in.Type, cfg, old.Config)
			if err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			cfg = merged
		}
	}
	cfg, err := p.Normalize(cfg)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.notifier.TestLang(in.Type, cfg, in.Lang); err != nil {
		// 502 değil: önündeki proxy (Cloudflare vb.) 502 gövdesini kendi sayfasıyla
		// değiştirebilir ve arayüz hatanın nedenini göremez.
		writeError(w, http.StatusUnprocessableEntity, "Gönderilemedi: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// sampleNotifications kayıtlı kanala her bildirim türünden birer örnek
// gönderir (arka planda, sırayla). Adlar paneldeki ilk monitör ve sunucudan
// alınır; mesajlarda "örnek bildirim" notu vardır. Sonuçlar loga yazılır.
func (s *Server) sampleNotifications(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ch, err := s.store.GetNotification(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	// Örnek dizisi ~10 mesaj gönderir; kullanıcı başına en fazla 60 saniyede bir.
	if ok, wait := s.notifyRL.allowSample(userFrom(r).ID, s.now()); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(wait))
		writeError(w, http.StatusTooManyRequests, "Örnek bildirimler çok sık istendi; "+strconv.Itoa(wait)+" saniye sonra tekrar deneyin")
		return
	}
	n := notify.SampleNames{}
	if mons, err := s.store.ListMonitors(r.Context()); err == nil {
		for _, m := range mons {
			if m.Type == "http" {
				n.Monitor, n.MonitorID, n.Target = m.Name, m.ID, engine.Target(m)
				n.MonitorURL = s.engine.MonitorURL(m.ID)
				break
			}
		}
	}
	if list, err := s.store.ListProbesOfKind(r.Context(), store.ProbeKindServer); err == nil && len(list) > 0 {
		p := list[0]
		v := s.servers.View(r.Context(), p, nil, true)
		n.Server, n.ServerID, n.ServerURL = p.Name, p.ID, s.servers.URL(p.ID)
		if v.Host != nil {
			n.Host = v.Host.Hostname
		}
		if v.Latest != nil && len(v.Latest.Disks) > 0 {
			n.DiskMount = v.Latest.Disks[0].Mount
		}
	}
	lang := s.notifier.Lang(r.Context())
	if ch.Lang != "" {
		lang = i18n.Or(ch.Lang) // örnekler kanalın kendi dilinde
	}
	events := notify.SampleEvents(n, s.now(), lang)
	name := ch.Name
	s.notifier.SendSamples(ch.Type, ch.Config, events, 2*time.Second, func(ev notify.Event, err error) {
		if err != nil {
			s.log.Warn("örnek bildirim gönderilemedi", "kanal", name, "olay", ev.Kind, "metrik", ev.Metric, "hata", err)
			return
		}
		s.log.Info("örnek bildirim gönderildi", "kanal", name, "olay", ev.Kind, "metrik", ev.Metric)
	})
	s.audit(r, store.User{}, "notification.samples", "notification", id, ch.Name, fmt.Sprintf("%d örnek", len(events)))
	writeJSON(w, http.StatusAccepted, map[string]int{"count": len(events)})
}

// fallbackDetail yedek kanal işaretinin değişimini işlem kaydına yazar
// (değişmediyse boş).
func fallbackDetail(old, cur bool) string {
	switch {
	case cur && !old:
		return "yedek kanal açıldı"
	case old && !cur:
		return "yedek kanal kapatıldı"
	}
	return ""
}

// intOr işaretçi boşsa varsayılanı döner.
func intOr(p *int, def int) int {
	if p == nil {
		return def
	}
	return *p
}
