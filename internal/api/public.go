package api

// Herkese açık durum sayfası uç noktaları (giriş gerektirmez).
//
// Gizlilik: monitör kimlikleri ve ayarları, olay nedenleri (iç IP ve hata
// ayrıntısı içerebilir), push token'ları ve sayfada olmayan monitörler asla
// gösterilmez. Hedef adresler yalnızca sayfada "hedefleri göster" açıksa ve
// kullanıcı adı/şifre/sorgu kısmı atılarak gösterilir.
//
// Yük: sayfa verisi 30 saniye bellekte tutulur; sayfa veya duyuru değişince
// önbellek hemen boşaltılır.

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/engine"
	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/kadirsungurlu/bekci/internal/store"
	"golang.org/x/crypto/bcrypt"
)

const (
	pageCookie           = "uptime_sayfa"
	pageCookieMaxAge     = 30 * 24 * time.Hour
	pagePasswordMin      = 8  // yeni sayfa şifresinin en kısa uzunluğu (karakter)
	pageUnlockMaxPerPage = 50 // sayfa başına 15 dakikada toplam hatalı deneme (tüm IP'ler)
	publicDays           = 90
	publicHours          = 24
	publicRecentBeats    = 90 // "son kontroller" görünümünde en fazla çubuk (tek satır düzeni 90'a kadar gösterir)
	publicIncidentWindow = 14 * 86400
	publicIncidentLimit  = 100
)

// publicBar bir çubuk: "recent" görünümünde tek kontrol (up/down 0 veya 1;
// ikisi de 0 ise bekliyor/bakımda), diğerlerinde saat veya gün özeti.
type publicBar struct {
	T    int64 `json:"t"`
	Up   int64 `json:"up"`
	Down int64 `json:"down"`
}

type publicMonitor struct {
	Name   string `json:"name"`
	Status string `json:"status"` // up | down | pending | paused | maintenance
	// Uptime sayfanın UptimeWindow'u için: recent/24h görünümünde son 24 saat, 90d'de 90 gün.
	Uptime    *float64    `json:"uptime"`
	Uptime90d *float64    `json:"uptime_90d"` // eski istemciler için; yalnız 90d görünümünde dolu
	Bars      []publicBar `json:"bars"`
	Target    string      `json:"target,omitempty"`
	// Uptimes sayfada birden fazla uptime penceresi seçiliyse (uptime_windows)
	// pencere → yüzde (veri yoksa null). Eski istemciler yok sayar.
	Uptimes map[string]*float64 `json:"uptimes,omitempty"`
	// Slow monitör çalışıyor ama yanıt süresi eşiği aşıyor (açık yavaş yanıt
	// olayı). Yalnızca durum "up" iken ve yalnızca true olarak gönderilir;
	// eşik, ortalama ve olay kimliği gibi iç ayrıntılar verilmez. Genel durum,
	// grup durumu ve uptime yüzdeleri yavaşlıktan etkilenmez.
	Slow bool `json:"slow,omitempty"`
	// Latency son 24 sa saatlik ortalama yanıt süresi (sayfada show_latency
	// açıksa ve ölçüm varsa; public_latency.go).
	Latency *publicLatency `json:"latency,omitempty"`
}

type publicSection struct {
	Title    string            `json:"title"`
	Titles   map[string]string `json:"titles,omitempty"`
	Monitors []publicMonitor   `json:"monitors"`
}

type publicAnnouncement struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Body     string `json:"body"`
	Severity string `json:"severity"`
	StartsAt int64  `json:"starts_at"`
	EndsAt   int64  `json:"ends_at"`
	// Translations sayfanın dili dışındaki başlık/metin (ÜRÜN-49c).
	Translations map[string]store.AnnouncementText `json:"translations,omitempty"`
}

type publicPageView struct {
	Slug          string               `json:"slug"`
	Title         string               `json:"title"`
	Description   string               `json:"description"`
	Footer        string               `json:"footer"`
	CustomCSS     string               `json:"custom_css,omitempty"`
	HasLogo       bool                 `json:"has_logo"`
	LogoURL       *string              `json:"logo_url"`
	UpdatedAt     int64                `json:"updated_at"`
	Range         string               `json:"range"`         // recent | 24h | 90d
	UptimeWindow  string               `json:"uptime_window"` // 24h | 90d: monitör "uptime" yüzdelerinin penceresi
	Status        string               `json:"status"`        // up | partial | down | unknown
	Sections      []publicSection      `json:"sections"`
	Announcements []publicAnnouncement `json:"announcements"`
	Incidents     []publicIncident     `json:"incidents"`
	// Maintenance sayfadaki monitörleri etkileyen süren ve 7 gün içindeki
	// planlı bakımlar (bakım bloğu görünürse; eski istemciler yok sayar).
	Maintenance []publicMaintenance `json:"maintenance"`
	// ShowIncidents false ise olay bölümü sayfada hiç gösterilmez (Incidents boş gelir).
	ShowIncidents bool `json:"show_incidents"`
	// Collapsible true ise ziyaretçi grupları açıp kapatabilir.
	Collapsible bool `json:"collapsible"`
	// Lang sayfanın dili (tr | en): arayüz sayfayı bu dilde gösterir.
	Lang string `json:"lang"`
	// HasPassword sayfa şifreli (ziyaretçi açmış): RSS bağlantısı gösterilmez,
	// akış yalnızca şifre çerezi olan tarayıcıya verilir.
	HasPassword bool `json:"has_password"`
	// Layout yerleşim, genişlik ve bölüm sırası/görünürlüğü. Gizli duyuru ve
	// grup bölümlerinin verisi gönderilmez (boş liste).
	Layout store.PageLayout `json:"layout"`
	// IncidentDays olay bölümünün penceresi (gün); UptimeWindows monitör
	// satırlarında gösterilen uptime pencereleri (boşsa tek pencere: UptimeWindow).
	IncidentDays  int      `json:"incident_days"`
	UptimeWindows []string `json:"uptime_windows"`
	// Subscribe ziyaretçi e-postayla abone olabilir (sayfada açık ve sistem
	// e-postası ayarlı; subscribers.go).
	Subscribe bool `json:"subscribe"`
	// ShowLatency monitör satırlarında yanıt süresi grafiği (ÜRÜN-20).
	ShowLatency bool `json:"show_latency,omitempty"`
	// Analytics ziyaretçi analitiği betiği (ÜRÜN-44; pages_analytics.go).
	Analytics *analyticsScript `json:"analytics,omitempty"`
	// NoIndex arama motorlarından gizle (ÜRÜN-80): arayüz meta robots ekler.
	NoIndex bool `json:"noindex,omitempty"`
	// Translations sayfanın kendi dili dışındaki metinler (ÜRÜN-49;
	// pages_i18n.go); istemci ziyaretçinin diline göre seçer.
	Translations map[string]store.PageText `json:"translations,omitempty"`
}

func logoURL(p store.StatusPage) *string {
	if !p.HasLogo {
		return nil
	}
	// Sürüm parametresi: logo değişince tarayıcı önbelleği (1 saat) atlanır.
	u := "/api/public/pages/" + p.Slug + "/logo?v=" + strconv.FormatInt(p.UpdatedAt, 10)
	return &u
}

func monitorStatus(m store.Monitor) string {
	if !m.Active {
		return "paused"
	}
	switch m.Status {
	case store.StatusUp:
		return "up"
	case store.StatusDown:
		return "down"
	case store.StatusMaintenance:
		return "maintenance"
	}
	return "pending"
}

// overallStatus genel durum: duraklatılmış ve bakımdaki monitörler sayılmaz;
// bekleyen (tekrar deneniyor) monitör henüz kesinti sayılmaz.
func overallStatus(statuses []string) string {
	var up, down, pending int
	for _, st := range statuses {
		switch st {
		case "up":
			up++
		case "down":
			down++
		case "pending":
			pending++
		}
	}
	switch {
	case up == 0 && down == 0:
		return "unknown"
	case down == 0:
		return "up"
	case up == 0 && pending == 0:
		return "down"
	}
	return "partial"
}

// publicTarget hedef adresinden kullanıcı adı/şifre, sorgu ve parça kısmını atar.
func publicTarget(t string) string {
	if u, err := url.Parse(t); err == nil && u.Scheme != "" && u.Host != "" {
		u.User, u.RawQuery, u.Fragment, u.ForceQuery = nil, "", "", false
		return u.String()
	}
	// Şemasız veritabanı hedefleri (sqlTarget: kullanıcı@makine:port/db) de
	// kullanıcı adını genel sayfaya taşımasın (GUV-Ş5).
	if i := strings.LastIndex(t, "@"); i > 0 && !strings.ContainsAny(t[:i], " /") {
		return t[i+1:]
	}
	return t
}

// monitorData sayfadaki monitörlerin herkese açık verisi: durum, çubuklar,
// uptime yüzdesi ve istenirse hedef (Name: monitörün kendi adı). Kullanılan
// çubuk kapsamını ve uptime penceresini de taşır.
type monitorData struct {
	pub      map[int64]publicMonitor
	barRange string
	window   string
}

func (s *Server) publicMonitorData(ctx context.Context, ids []int64, barRange string, showTargets bool, now int64, windows ...string) (monitorData, error) {
	d := monitorData{pub: map[int64]publicMonitor{}}
	mons, err := s.store.MonitorsByIDs(ctx, ids)
	if err != nil {
		return d, err
	}
	// Ek uptime pencereleri: 24h saatlik özetten, 7d/30d/90d günlük özetten.
	windows = store.NormalizeUptimeWindows(windows)
	var winHourly, winDaily map[int64][]store.Bucket
	if len(windows) > 0 {
		var winDays int
		for _, w := range windows {
			switch w {
			case "7d":
				winDays = max(winDays, 7)
			case "30d":
				winDays = max(winDays, 30)
			case "90d":
				winDays = max(winDays, 90)
			}
		}
		if slices.Contains(windows, "24h") {
			if winHourly, err = s.store.HourlyFor(ctx, ids, now-now%3600-(publicHours-1)*3600); err != nil {
				return d, err
			}
		}
		if winDays > 0 {
			if winDaily, err = s.store.DailyFor(ctx, ids, s.store.DayStarts(now, winDays)[0]); err != nil {
				return d, err
			}
		}
	}
	// Çubuk zaman dilimleri (recent dışındakiler için) ve özet verisi.
	var (
		slots   []int64
		buckets map[int64][]store.Bucket
		recent  map[int64][]store.Beat
	)
	switch barRange {
	case store.BarRange90d:
		slots = s.store.DayStarts(now, publicDays)
		buckets, err = s.store.DailyFor(ctx, ids, slots[0])
	case store.BarRange24h:
		first := now - now%3600 - (publicHours-1)*3600
		for i := 0; i < publicHours; i++ {
			slots = append(slots, first+int64(i)*3600)
		}
		buckets, err = s.store.HourlyFor(ctx, ids, first)
	default:
		barRange = store.BarRangeRecent
		recent, err = s.store.RecentBeats(ctx, ids, publicRecentBeats)
		if err == nil {
			// Yüzde için son 24 saatin saatlik özeti (liste ekranıyla aynı pencere).
			buckets, err = s.store.HourlyFor(ctx, ids, now-now%3600-(publicHours-1)*3600)
		}
	}
	if err != nil {
		return d, err
	}
	d.barRange, d.window = barRange, "24h"
	if barRange == store.BarRange90d {
		d.window = "90d"
	}
	for _, id := range ids {
		m, ok := mons[id]
		if !ok {
			continue // sayfaya eklendikten sonra silinmiş
		}
		pub := publicMonitor{Name: m.Name, Status: monitorStatus(m), Bars: []publicBar{}}
		pub.Slow = pub.Status == "up" && m.Slow
		var up, down int64
		for _, b := range buckets[m.ID] {
			up += b.Up
			down += b.Down
		}
		if barRange == store.BarRangeRecent {
			for _, b := range recent[m.ID] {
				bar := publicBar{T: b.Time}
				switch b.Status {
				case store.StatusUp:
					bar.Up = 1
				case store.StatusDown:
					bar.Down = 1
				}
				pub.Bars = append(pub.Bars, bar)
			}
		} else {
			bySlot := make(map[int64]store.Bucket, len(buckets[m.ID]))
			for _, b := range buckets[m.ID] {
				bySlot[b.Time] = b
			}
			for _, t := range slots {
				b := bySlot[t]
				pub.Bars = append(pub.Bars, publicBar{T: t, Up: b.Up, Down: b.Down})
			}
		}
		if up+down > 0 {
			pct := math.Round(100000*float64(up)/float64(up+down)) / 1000
			pub.Uptime = &pct
			if barRange == store.BarRange90d {
				pub.Uptime90d = &pct
			}
		}
		if showTargets {
			pub.Target = publicTarget(engine.Target(m))
		}
		if len(windows) > 0 {
			pub.Uptimes = make(map[string]*float64, len(windows))
			for _, w := range windows {
				var bs []store.Bucket
				if w == "24h" {
					bs = winHourly[m.ID]
				} else {
					days := map[string]int{"7d": 7, "30d": 30, "90d": 90}[w]
					since := s.store.DayStarts(now, days)[0]
					for _, b := range winDaily[m.ID] {
						if b.Time >= since {
							bs = append(bs, b)
						}
					}
				}
				pub.Uptimes[w] = uptimeOf(bs)
			}
		}
		d.pub[m.ID] = pub
	}
	return d, nil
}

// uptimeOf özet kovalarının toplam uptime yüzdesi (veri yoksa nil).
func uptimeOf(bs []store.Bucket) *float64 {
	var up, down int64
	for _, b := range bs {
		up += b.Up
		down += b.Down
	}
	if up+down == 0 {
		return nil
	}
	pct := math.Round(100000*float64(up)/float64(up+down)) / 1000
	return &pct
}

// buildPublicPage sayfanın herkese açık JSON'unu hesaplar.
func (s *Server) buildPublicPage(ctx context.Context, p store.StatusPage) ([]byte, error) {
	now := s.now().Unix()
	ids := p.MonitorIDs()
	data, err := s.publicMonitorData(ctx, ids, p.BarRange, p.ShowTargets, now, p.UptimeWindows...)
	if err != nil {
		return nil, err
	}
	if p.ShowLatency {
		lat, err := s.publicLatencies(ctx, ids, now)
		if err != nil {
			return nil, err
		}
		data.setLatency(lat)
	}
	layout := store.NormalizeLayout(p.Layout, p.ShowIncidents)
	view := publicPageView{ShowLatency: p.ShowLatency, NoIndex: p.NoIndex, Analytics: analyticsView(p.Analytics), Translations: publicTranslations(p),
		Slug: p.Slug, Title: p.Title, Description: p.Description, Footer: p.Footer, CustomCSS: p.CustomCSS,
		HasLogo: p.HasLogo, LogoURL: logoURL(p), UpdatedAt: now, Range: data.barRange, UptimeWindow: data.window,
		Sections: []publicSection{}, Announcements: []publicAnnouncement{}, Incidents: []publicIncident{}, Maintenance: []publicMaintenance{},
		Layout: layout, IncidentDays: p.IncidentDays, UptimeWindows: store.NormalizeUptimeWindows(p.UptimeWindows),
	}
	names := map[int64]string{}
	var statuses []string
	for _, sec := range p.Sections {
		ps := publicSection{Title: sec.Title, Titles: sectionTitlesFor(sec.Titles, p.Lang), Monitors: []publicMonitor{}}
		for _, pm := range sec.Monitors {
			pub, ok := data.pub[pm.ID]
			if !ok {
				continue // sayfaya eklendikten sonra silinmiş
			}
			if pm.Name != "" {
				pub.Name = pm.Name
			}
			names[pm.ID] = pub.Name
			statuses = append(statuses, pub.Status)
			ps.Monitors = append(ps.Monitors, pub)
		}
		view.Sections = append(view.Sections, ps)
	}
	view.Status = overallStatus(statuses)
	// Gruplar bölümü gizliyse genel durum yine tüm monitörlerden hesaplanır,
	// monitör ayrıntıları gönderilmez.
	if !layout.Visible(store.BlockGroups) {
		view.Sections = []publicSection{}
	}

	if layout.Visible(store.BlockAnnouncements) {
		anns, err := s.store.ActiveAnnouncements(ctx, p.ID, now)
		if err != nil {
			return nil, err
		}
		view.Announcements = toPublicAnnouncements(anns, p.Lang)
	}
	if layout.Visible(store.BlockMaintenance) {
		mw, err := s.publicMaintenance(ctx, p, names, s.now())
		if err != nil {
			return nil, err
		}
		view.Maintenance = mw
	}
	view.ShowIncidents, view.Collapsible, view.Lang, view.HasPassword = p.ShowIncidents, p.Collapsible, i18n.Or(p.Lang), p.Private()
	_, view.Subscribe = s.subscribable(ctx, p)
	if !p.ShowIncidents {
		return json.Marshal(view)
	}
	// Olay nedeni bilerek yok: iç IP ve hata ayrıntısı içerebilir. Elle açılan
	// olaylar başlık, önem ve güncellemeleriyle gelir.
	incs, err := s.publicIncidents(ctx, p, names, now)
	if err != nil {
		return nil, err
	}
	view.Incidents = incs
	return json.Marshal(view)
}

// incidentWindow sayfanın olay penceresi (saniye; ayarı yoksa 14 gün).
func incidentWindow(p store.StatusPage) int64 {
	if store.ValidIncidentDays(p.IncidentDays) {
		return int64(p.IncidentDays) * 86400
	}
	return publicIncidentWindow
}

func toPublicAnnouncements(anns []store.Announcement, pageLang string) []publicAnnouncement {
	out := make([]publicAnnouncement, 0, len(anns))
	for _, a := range anns {
		out = append(out, publicAnnouncement{
			ID: a.ID, Title: a.Title, Body: a.Body, Severity: a.Severity, StartsAt: a.StartsAt, EndsAt: a.EndsAt,
			Translations: annTranslationsFor(a.Translations, pageLang),
		})
	}
	return out
}

// publicEntry yayındaki sayfanın önbellekteki hazır halini döner; sayfa yoksa
// veya yayında değilse nil. Bulunamayan kısa adlar önbelleğe alınmaz (bellek
// şişirilemesin); onların maliyeti tek bir indeksli sorgudur.
func (s *Server) publicEntry(ctx context.Context, slug string) (*pageEntry, error) {
	if !slugRe.MatchString(slug) {
		return nil, nil
	}
	ps := s.pages
	get := func() (*pageEntry, uint64) {
		ps.mu.RLock()
		defer ps.mu.RUnlock()
		if e := ps.cache[slug]; e != nil && s.now().Before(e.expires) {
			return e, ps.gen
		}
		return nil, ps.gen
	}
	if e, _ := get(); e != nil {
		return e, nil
	}
	ps.buildMu.Lock()
	defer ps.buildMu.Unlock()
	e, gen := get() // beklerken başka istek hesaplamış olabilir
	if e != nil {
		return e, nil
	}
	p, err := s.store.PageBySlug(ctx, slug)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !p.Published) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	e = &pageEntry{page: p, expires: s.now().Add(publicCacheTTL)}
	if e.payload, err = s.buildPublicPage(ctx, p); err != nil {
		return nil, err
	}
	if p.HasLogo {
		if e.logo, e.logoType, err = s.store.PageLogo(ctx, p.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
	}
	ps.mu.Lock()
	if ps.gen == gen { // hesaplama sırasında sayfa değiştiyse eski veri yazılmaz
		ps.cache[slug] = e
	}
	ps.mu.Unlock()
	return e, nil
}

// pageSecret şifreli sayfa çerezlerinin HMAC anahtarı (ilk kullanımda oluşur).
func (s *Server) pageSecret(ctx context.Context) ([]byte, error) {
	s.pages.mu.RLock()
	key := s.pages.secret
	s.pages.mu.RUnlock()
	if key != nil {
		return key, nil
	}
	v, err := s.store.Secret(ctx, "page_secret", func() string {
		b := make([]byte, 32)
		rand.Read(b)
		return hex.EncodeToString(b)
	})
	if err != nil {
		return nil, err
	}
	s.pages.mu.Lock()
	s.pages.secret = []byte(v)
	s.pages.mu.Unlock()
	return []byte(v), nil
}

// unlockToken sayfa kimliği, güncel şifre özeti ve bitiş zamanına bağlı
// imza ("<bitiş unix>.<imza>"): şifre değişince (veya kaldırılıp yeniden
// konunca) eski çerezler geçersiz olur; çerez çalınsa bile en çok 30 gün işler.
func (s *Server) unlockToken(ctx context.Context, p store.StatusPage, exp int64) (string, error) {
	key, err := s.pageSecret(ctx)
	if err != nil {
		return "", err
	}
	e := strconv.FormatInt(exp, 10)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(strconv.FormatInt(p.ID, 10) + "\x00" + p.PasswordHash + "\x00" + e))
	return e + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

// pageMember istekte geçerli bir panel oturumu var mı (ÜRÜN-69 "yalnız panel
// kullanıcıları"). Yalnız tarayıcı oturum çerezi sayılır (API anahtarı değil);
// giriş IP izin listesi, şifre değiştirme ve 2FA zorunluluğu da uygulanır.
// Çerez panelin alan adına bağlı olduğundan özel alan adında çalışmaz.
func (s *Server) pageMember(r *http.Request) bool {
	u, _, ok := s.currentUser(r)
	if !ok || u.MustChangePassword || s.need2FA(u) || !s.loginIPAllowed(r) {
		return false
	}
	return true
}

// pageAccess ziyaretçi sayfayı görebilir mi: herkese açık sayfa, ya da
// (yalnız panel kullanıcıları açıksa) oturumlu kullanıcı, ya da (şifreliyse)
// sayfayı şifreyle açmış tarayıcı. İkisi birlikte açıksa biri yeter.
func (s *Server) pageAccess(r *http.Request, p store.StatusPage) bool {
	if !p.Private() {
		return true
	}
	if p.MembersOnly && s.pageMember(r) {
		return true
	}
	return p.HasPassword && s.unlocked(r, p)
}

func (s *Server) unlocked(r *http.Request, p store.StatusPage) bool {
	now := s.now().Unix()
	for _, c := range r.CookiesNamed(pageCookie) {
		e, _, ok := strings.Cut(c.Value, ".")
		if !ok {
			continue
		}
		exp, err := strconv.ParseInt(e, 10, 64)
		if err != nil || exp <= now || exp > now+int64(pageCookieMaxAge/time.Second)+60 {
			continue
		}
		want, err := s.unlockToken(r.Context(), p, exp)
		if err != nil {
			s.log.Error("durum sayfası anahtarı okunamadı", "hata", err)
			return false
		}
		if hmac.Equal([]byte(c.Value), []byte(want)) {
			return true
		}
	}
	return false
}

// publicResolve istek bir durum sayfasının özel alan adına geldiyse sayfanın
// kısa adını döner; arayüz kökte hangi sayfayı göstereceğini buradan öğrenir.
func (s *Server) publicResolve(w http.ResponseWriter, r *http.Request) {
	if d, ok := s.domainPageFor(r); ok && d.published {
		writeJSON(w, http.StatusOK, map[string]any{"slug": d.slug})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"slug": nil})
}

func (s *Server) publicPage(w http.ResponseWriter, r *http.Request) {
	e, err := s.publicEntry(r.Context(), r.PathValue("slug"))
	if err != nil {
		s.dbError(w, err)
		return
	}
	if e == nil {
		writeError(w, http.StatusNotFound, "Durum sayfası bulunamadı")
		return
	}
	setResponseLang(w, e.page.Lang)
	if e.page.NoIndex {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	}
	if !s.pageAccess(r, e.page) {
		msg := "Bu sayfa şifre korumalı"
		if !e.page.HasPassword {
			msg = "Bu sayfa yalnız panel kullanıcılarına açık"
		}
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error": msg, "password_required": true, "has_password": e.page.HasPassword,
			"members_only": e.page.MembersOnly,
			"title":        e.page.Title, "has_logo": e.page.HasLogo, "logo_url": logoURL(e.page),
			"lang": i18n.Or(e.page.Lang),
		})
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	if e.page.Private() {
		h.Set("Cache-Control", "private, no-store")
	} else {
		h.Set("Cache-Control", "public, max-age=30")
	}
	w.Write(e.payload)
}

// publicUnlock şifreli sayfayı açar: doğru şifrede 30 gün geçerli, HttpOnly
// bir çerez verilir. Denemeler IP+sayfa başına sınırlanır (giriş sınırıyla
// aynı kurallar, ayrı sayaçlar).
func (s *Server) publicUnlock(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	slug := r.PathValue("slug")
	e, err := s.publicEntry(r.Context(), slug)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if e == nil {
		writeError(w, http.StatusNotFound, "Durum sayfası bulunamadı")
		return
	}
	setResponseLang(w, e.page.Lang)
	if !e.page.HasPassword {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	// İki sayaç: IP (IPv6'da /64) + sayfa başına 5 hata, ve dağıtık tahmine
	// karşı sayfa başına toplam 50 hata (15 dk). Toplam sınır dolunca yalnız
	// yeni açma denemeleri bekler; çerezi olan ziyaretçiler sayfayı görmeye
	// devam eder. Giriş sınırından ayrı.
	ip := clientIP(r)
	ipKey := "sayfa:" + slug + " " + limitKey(ip)
	pageKey := "sayfa-toplam:" + slug
	lim := s.pages.limiter
	if ok, wait := lim.allowKeys(s.now(), ipKey, pageKey); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		writeError(w, http.StatusTooManyRequests, "Çok fazla hatalı deneme. "+strconv.Itoa(int(wait.Minutes())+1)+" dakika sonra tekrar deneyin.")
		return
	}
	if len(in.Password) > 72 || bcrypt.CompareHashAndPassword([]byte(e.page.PasswordHash), []byte(in.Password)) != nil {
		lim.failKey(ipKey, loginMaxPerIP, s.now())
		lim.failKey(pageKey, pageUnlockMaxPerPage, s.now())
		s.log.Warn("durum sayfası için hatalı şifre", "ip", ip, "sayfa", slug)
		writeError(w, http.StatusUnauthorized, "Şifre hatalı")
		return
	}
	lim.reset(ipKey)
	token, err := s.unlockToken(r.Context(), e.page, s.now().Add(pageCookieMaxAge).Unix())
	if err != nil {
		s.dbError(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		// Çerez sadece bu sayfanın API yoluna gider (logo dahil); başka sayfalara ve yönetim API'sine gitmez.
		Name: pageCookie, Value: token, Path: "/api/public/pages/" + e.page.Slug,
		Expires: s.now().Add(pageCookieMaxAge), MaxAge: int(pageCookieMaxAge.Seconds()),
		HttpOnly: true, Secure: isHTTPS(r), SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// publicLogo yayındaki sayfanın logosu. Logo şifreli sayfalarda da açıktır
// (şifre ekranında gösterilir).
func (s *Server) publicLogo(w http.ResponseWriter, r *http.Request) {
	e, err := s.publicEntry(r.Context(), r.PathValue("slug"))
	if err != nil {
		s.dbError(w, err)
		return
	}
	if e == nil || len(e.logo) == 0 {
		writeError(w, http.StatusNotFound, "Logo bulunamadı")
		return
	}
	writeLogo(w, e.logo, e.logoType, "public, max-age=3600")
}
