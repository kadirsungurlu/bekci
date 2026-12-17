package api

// Durum sayfaları: yönetim API'si (editör ve yönetici), önbellekler ve özel
// alan adı koruması. Herkese açık uç noktalar public.go'da.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/kadirsungurlu/bekci/internal/store"
	"golang.org/x/crypto/bcrypt"
)

var slugRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,48}[a-z0-9])?$`)

const (
	maxPageSections = 20
	maxPageMonitors = 200
	maxLogoBytes    = 512 << 10
	publicCacheTTL  = 30 * time.Second
)

// Logo olarak kabul edilen türler. SVG bilerek yok: içinde betik taşıyabilir.
var logoTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/webp": true}

var announcementSeverities = map[string]bool{"info": true, "warning": true, "danger": true, "success": true}

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("GET /api/status-pages", s.editor(s.listPages))
		mux.Handle("POST /api/status-pages", s.editor(s.createPage))
		mux.Handle("GET /api/status-pages/{id}", s.editor(s.getPage))
		mux.Handle("PUT /api/status-pages/{id}", s.editor(s.updatePage))
		mux.Handle("DELETE /api/status-pages/{id}", s.editor(s.deletePage))
		mux.Handle("GET /api/status-pages/{id}/preview", s.editor(s.previewPage))
		mux.Handle("POST /api/status-pages/preview-data", s.editor(s.previewData))
		mux.Handle("GET /api/status-pages/{id}/logo", s.editor(s.getPageLogo))
		mux.Handle("PUT /api/status-pages/{id}/logo", s.editor(s.putPageLogo))
		mux.Handle("DELETE /api/status-pages/{id}/logo", s.editor(s.deletePageLogo))
		mux.Handle("GET /api/status-pages/{id}/announcements", s.editor(s.listAnnouncements))
		mux.Handle("POST /api/status-pages/{id}/announcements", s.editor(s.createAnnouncement))
		mux.Handle("PUT /api/announcements/{id}", s.editor(s.updateAnnouncement))
		mux.Handle("DELETE /api/announcements/{id}", s.editor(s.deleteAnnouncement))

		// Herkese açık (giriş gerektirmez). Şifre açma isteği de CSRF başlığı
		// (X-Uptime: 1) ister: arayüz zaten gönderir; başka bir sitenin formu
		// ziyaretçi adına şifre denemesi yapamaz.
		mux.HandleFunc("GET /api/public/resolve", s.publicResolve)
		mux.HandleFunc("GET /api/public/pages/{slug}", s.publicPage)
		mux.HandleFunc("POST /api/public/pages/{slug}/unlock", s.publicUnlock)
		mux.HandleFunc("GET /api/public/pages/{slug}/logo", s.publicLogo)
		mux.HandleFunc("GET /api/public/pages/{slug}/events", s.publicEvents)
	})
}

// Önbellekler -------------------------------------------------------------------------

// pagesState durum sayfalarının bellekteki durumu: özel alan adı eşlemesi,
// herkese açık sayfa önbelleği ve şifre denemesi sınırı.
type pagesState struct {
	limiter *loginLimiter // şifre denemeleri; giriş sınırından ayrı

	mu      sync.RWMutex
	domains map[string]domainPage // nil: henüz yüklenmedi
	cache   map[string]*pageEntry // kısa ad → hazır sayfa
	gen     uint64                // her değişiklikte artar; eski hesaplama önbelleğe yazılmaz
	secret  []byte                // şifreli sayfa çerezi imza anahtarı

	buildMu sync.Mutex // aynı anda tek hesaplama: önbellek boşken gelen yığılma veritabanını yormasın
}

type domainPage struct {
	id        int64
	slug      string
	published bool
}

type pageEntry struct {
	page     store.StatusPage
	payload  []byte // herkese açık JSON
	logo     []byte
	logoType string
	expires  time.Time
}

func newPagesState() *pagesState {
	return &pagesState{limiter: newLoginLimiter(), cache: map[string]*pageEntry{}}
}

// reloadDomains alan adı eşlemesini veritabanından yeniden kurar.
func (s *Server) reloadDomains(ctx context.Context) error {
	list, err := s.store.ListPages(ctx)
	if err != nil {
		return err
	}
	m := make(map[string]domainPage)
	for _, p := range list {
		if p.CustomDomain != "" {
			m[p.CustomDomain] = domainPage{p.ID, p.Slug, p.Published}
		}
	}
	s.pages.mu.Lock()
	s.pages.domains = m
	s.pages.mu.Unlock()
	return nil
}

// pagesChanged sayfa veya duyuru değişince önbellekleri boşaltır.
func (s *Server) pagesChanged(ctx context.Context) {
	s.pages.mu.Lock()
	s.pages.gen++
	s.pages.cache = map[string]*pageEntry{}
	s.pages.mu.Unlock()
	s.markAllLive()
	if err := s.reloadDomains(ctx); err != nil {
		s.log.Error("durum sayfası alan adları yüklenemedi", "hata", err)
	}
}

// requestHost isteğin sunucu adı: port atılır, küçük harfe çevrilir.
func requestHost(r *http.Request) string {
	h := r.Host
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	return strings.TrimSuffix(strings.ToLower(h), ".")
}

// domainPageFor istek bir durum sayfasının özel alan adına geldiyse o sayfayı döner.
func (s *Server) domainPageFor(r *http.Request) (domainPage, bool) {
	return s.domainPage(r.Context(), requestHost(r))
}

// customDomainOnly: istek bir durum sayfasının özel alan adına geldiyse yalnızca
// arayüz dosyaları, /healthz, /api/public/ ve /api/push/ sunulur; diğer tüm
// API uç noktaları (giriş, yönetim) 404 döner. Böylece özel alan adında
// oturum açılamaz, geçerli bir oturum çerezi olsa bile yönetim API'sine ulaşılamaz.
func (s *Server) customDomainOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := path.Clean("/" + r.URL.Path)
		if (strings.HasPrefix(p, "/api/") && !strings.HasPrefix(p, "/api/public/") && !strings.HasPrefix(p, "/api/push/")) || p == "/metrics" {
			if _, ok := s.domainPageFor(r); ok {
				writeError(w, http.StatusNotFound, "Bulunamadı")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// Yönetim API'si --------------------------------------------------------------------

type pageInput struct {
	Slug         string              `json:"slug"`
	Title        string              `json:"title"`
	Description  string              `json:"description"`
	Footer       string              `json:"footer"`
	Sections     []store.PageSection `json:"sections"`
	CustomDomain string              `json:"custom_domain"`
	ShowTargets  *bool               `json:"show_targets"`
	Published    *bool               `json:"published"`
	// BarRange: recent (son kontroller, varsayılan) | 24h | 90d; yok = değişmez.
	BarRange *string `json:"bar_range"`
	// ShowIncidents: son 14 günün olayları herkese açık sayfada görünsün mü; yok = değişmez.
	ShowIncidents *bool `json:"show_incidents"`
	// Collapsible: gruplar açılıp kapanabilsin mi; yok = değişmez.
	Collapsible *bool `json:"collapsible"`
	// Lang: herkese açık sayfanın dili (tr | en); yok = değişmez (yeni sayfada oluşturanın arayüz dili).
	Lang *string `json:"lang"`
	// Layout: yerleşim (list | grid | compact | rows), genişlik, bölüm
	// sırası/görünürlüğü, uptime yüzdesi (show_uptime, yok = gösterilir) ve
	// ızgara sütun sayısı (columns 1-6, 0/yok = otomatik);
	// yok/null = değişmez.
	// Bilinmeyen değerler varsayılana çekilir (hata değildir). Olaylar
	// bölümünün görünürlüğü show_incidents ile aynı alandır: ikisi birden
	// gönderilirse show_incidents geçerlidir.
	Layout json.RawMessage `json:"layout"`
	// Password: yok/null = değişmez, "" = kaldır, dolu = yeni şifre.
	Password *string `json:"password"`
	// IncidentDays: olay bölümünün penceresi (7 | 14 | 30 | 90); yok = değişmez.
	IncidentDays *int `json:"incident_days"`
	// UptimeWindows: monitör satırlarındaki uptime pencereleri (24h, 7d, 30d,
	// 90d'den seçim; boş liste = çubuk kapsamına göre tek pencere); yok = değişmez.
	UptimeWindows *[]string `json:"uptime_windows"`
	// Subscriptions: ziyaretçiler e-postayla abone olabilsin mi (sistem
	// e-postası gerekir); yok = değişmez.
	Subscriptions *bool `json:"subscriptions"`
	// MaintRemindHours abonelere bakımdan kaç saat önce hatırlatılır (0 = yok; ÜRÜN-68).
	MaintRemindHours *int `json:"maint_remind_hours"`
	// ShowLatency: monitör satırlarında son 24 sa yanıt süresi grafiği.
	ShowLatency *bool `json:"show_latency"`
	// MembersOnly: sayfayı yalnız oturumlu panel kullanıcıları görsün (ÜRÜN-69); yok = değişmez.
	MembersOnly *bool `json:"members_only"`
	// NoIndex: arama motorlarından gizle (ÜRÜN-80); yok = değişmez.
	NoIndex *bool `json:"noindex"`
	// CustomCSS: herkese açık sayfaya eklenecek CSS (en çok 20 KB; @import,
	// dış url() ve HTML yasak); yok = değişmez, "" = kaldır.
	CustomCSS *string `json:"custom_css"`
	// Analytics: ziyaretçi analitiği (pages_analytics.go); yok = değişmez,
	// {"provider":""} kapatır.
	Analytics *store.PageAnalytics `json:"analytics"`
	// Translations: diğer dillerde başlık/açıklama/alt bilgi (pages_i18n.go;
	// ÜRÜN-49); yok = değişmez, {} = hepsini kaldır.
	Translations *map[string]store.PageText `json:"translations"`
}

// layoutInput dizilim girdisinin gevşek biçimi: bilinmeyen alanlar yok sayılır.
type layoutInput struct {
	Style string `json:"style"`
	Width string `json:"width"`
	// ShowUptime yok = gösterilir (dizilim bütün olarak değişir).
	ShowUptime *bool `json:"show_uptime"`
	Columns    int   `json:"columns"` // 0/yok = otomatik; 1-6 dışı otomatik sayılır
	Blocks     []struct {
		ID      string `json:"id"`
		Visible *bool  `json:"visible"`
	} `json:"blocks"`
}

// parseLayout dizilim girdisini çözer. null veya boş ise ok=false (değişmez).
// incidents: girdide olaylar bölümü varsa görünürlüğü.
func parseLayout(raw json.RawMessage) (l store.PageLayout, incidents *bool, ok bool, err error) {
	if len(raw) == 0 || string(raw) == "null" {
		return l, nil, false, nil
	}
	var in layoutInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return l, nil, false, badInput("Sayfa dizilimi geçersiz")
	}
	l.Style, l.Width, l.ShowUptime, l.Columns = in.Style, in.Width, in.ShowUptime, in.Columns
	for _, b := range in.Blocks {
		vis := b.Visible == nil || *b.Visible
		if b.ID == store.BlockIncidents && incidents == nil {
			incidents = &vis
		}
		l.Blocks = append(l.Blocks, store.PageBlock{ID: b.ID, Visible: vis})
	}
	return l, incidents, true, nil
}

// inputError kullanıcıya gösterilecek doğrulama hatası (400 veya 409).
type inputError struct {
	status int
	msg    string
}

func (e *inputError) Error() string { return e.msg }

func badInput(msg string) error { return &inputError{http.StatusBadRequest, msg} }

// writeInputError doğrulama hatasını uygun durum koduyla, diğer hataları sunucu hatası olarak yazar.
func (s *Server) writeInputError(w http.ResponseWriter, err error) {
	var ie *inputError
	if errors.As(err, &ie) {
		writeError(w, ie.status, ie.msg)
		return
	}
	s.dbError(w, err)
}

func runes(s string) int { return utf8.RuneCountInString(s) }

// validHostname küçük harfli, noktalı bir alan adı mı (IP adresi değil).
func validHostname(h string) bool {
	if len(h) > 253 || !strings.Contains(h, ".") {
		return false
	}
	labels := strings.Split(h, ".")
	for _, l := range labels {
		if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for _, c := range l {
			if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
				return false
			}
		}
	}
	tld := labels[len(labels)-1]
	return strings.Trim(tld, "0123456789") != "" // son parça tamamen rakamsa IP adresidir
}

// isPageAdmin kullanıcının özel alan adı alanını değiştirme yetkisi var mı
// (yalnızca yönetici).
func isPageAdmin(u store.User) bool {
	return store.RoleRank(u.Role) >= store.RoleRank(store.RoleAdmin)
}

// baseHost BASE_URL'in sunucu adı (boş olabilir).
func (s *Server) baseHost() string {
	u, err := url.Parse(s.BaseURL)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
}

// reservedSlugs durum sayfası adresi olamayacak kelimeler: uygulamanın kendi
// yollarıyla ve arayüzdeki "yeni" ekranıyla karışabilecek adlar. Sayfalar
// /durum/<ad> altında yayınlandığı için "durum" ve "status" gibi doğal adlar
// serbesttir.
var reservedSlugs = map[string]bool{
	"new": true, "api": true, "admin": true, "login": true, "logout": true,
	"healthz": true, "metrics": true, "assets": true, "static": true,
}

// normalizePage girdiyi doğrular ve sayfaya uygular. old nil ise yeni sayfa.
// reqHost isteğin geldiği sunucu adı (özel alan adı kendini kilitlemesin diye).
// isAdmin özel alan adı alanını değiştirme yetkisi (yalnızca yönetici).
func (s *Server) normalizePage(ctx context.Context, in *pageInput, old *store.StatusPage, reqHost string, isAdmin bool) (store.StatusPage, error) {
	p := store.StatusPage{Published: true, BarRange: store.BarRangeRecent, ShowIncidents: true, IncidentDays: store.DefaultIncidentDays, UptimeWindows: []string{}}
	if old != nil {
		p = *old
	}
	p.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	if !slugRe.MatchString(p.Slug) {
		return p, badInput("Adres 1-50 karakter olmalı; küçük harf, rakam ve tire kullanılabilir (başta ve sonda tire olamaz)")
	}
	if reservedSlugs[p.Slug] {
		return p, badInput("Bu adres ayrılmış; başka bir adres seçin")
	}
	p.Title = strings.TrimSpace(in.Title)
	if n := runes(p.Title); n < 1 || n > 100 {
		return p, badInput("Başlık 1-100 karakter olmalı")
	}
	p.Description = strings.TrimSpace(in.Description)
	if runes(p.Description) > 1000 {
		return p, badInput("Açıklama en fazla 1000 karakter olabilir")
	}
	p.Footer = strings.TrimSpace(in.Footer)
	if runes(p.Footer) > 500 {
		return p, badInput("Alt bilgi en fazla 500 karakter olabilir")
	}
	if in.CustomCSS != nil {
		css, err := cleanCustomCSS(*in.CustomCSS)
		if err != nil {
			return p, err
		}
		p.CustomCSS = css
	}
	if in.Analytics != nil {
		a, err := cleanAnalytics(in.Analytics)
		if err != nil {
			return p, err
		}
		p.Analytics = a
	}

	if len(in.Sections) > maxPageSections {
		return p, badInput(fmt.Sprintf("En fazla %d grup eklenebilir", maxPageSections))
	}
	sections := make([]store.PageSection, 0, len(in.Sections))
	seen := map[int64]bool{}
	var ids []int64
	for _, sec := range in.Sections {
		sec.Title = strings.TrimSpace(sec.Title)
		if runes(sec.Title) > 100 {
			return p, badInput("Grup adı en fazla 100 karakter olabilir")
		}
		titles, err := cleanSectionTitles(sec.Titles)
		if err != nil {
			return p, err
		}
		sec.Titles = titles
		// Etikete bağlı grup: etiket var olmalı; etiketle gelen (auto)
		// monitörler saklanmaz, okunurken yeniden hesaplanır.
		if sec.TagID < 0 {
			sec.TagID = 0
		}
		if sec.TagID > 0 {
			if _, err := s.store.GetTag(ctx, sec.TagID); err != nil {
				if errors.Is(err, store.ErrNotFound) {
					return p, badInput(tagNotFoundMessage)
				}
				return p, err
			}
			v, err := normalizeTagValue(sec.TagValue)
			if err != nil {
				return p, badInput(err.Error())
			}
			sec.TagValue = v
		} else {
			sec.TagValue = ""
		}
		mons := make([]store.PageMonitor, 0, len(sec.Monitors))
		for _, m := range sec.Monitors {
			if m.Auto {
				continue
			}
			m.Name = strings.TrimSpace(m.Name)
			if runes(m.Name) > 100 {
				return p, badInput("Görünen ad en fazla 100 karakter olabilir")
			}
			if seen[m.ID] {
				return p, badInput("Bir monitör sayfaya yalnızca bir kez eklenebilir")
			}
			seen[m.ID] = true
			ids = append(ids, m.ID)
			mons = append(mons, m)
		}
		sec.Monitors = mons
		sections = append(sections, sec)
	}
	if len(ids) > maxPageMonitors {
		return p, badInput(fmt.Sprintf("Bir sayfada en fazla %d monitör olabilir", maxPageMonitors))
	}
	existing, err := s.store.MonitorsByIDs(ctx, ids)
	if err != nil {
		return p, err
	}
	for _, id := range ids {
		if _, ok := existing[id]; !ok {
			return p, badInput("Seçilen monitörlerden biri bulunamadı")
		}
	}
	p.Sections = sections

	// Unicode ad punycode'a çevrilir (vekil ve ask ucu xn-- biçimini görür).
	domainOK := true
	p.CustomDomain = ""
	if strings.TrimSpace(in.CustomDomain) != "" {
		p.CustomDomain, domainOK = normalizeDomain(in.CustomDomain)
		if !domainOK {
			p.CustomDomain = strings.TrimSpace(in.CustomDomain)
		}
	}
	// Özel alan adını yalnızca yönetici belirleyebilir veya değiştirebilir;
	// editör alanı değiştirmeyen bir kaydı yine de saklayabilir. Böylece bir
	// editör sayfayı kendi alan adına (ör. uygulamanın adresine) yönlendirip
	// yönetim arayüzünü kilitleyemez.
	oldDomain := ""
	if old != nil {
		oldDomain = old.CustomDomain
	}
	if p.CustomDomain != oldDomain && !isAdmin {
		return p, &inputError{http.StatusForbidden, "Özel alan adını yalnızca yöneticiler değiştirebilir"}
	}
	if p.CustomDomain != "" {
		if !domainOK {
			return p, badInput("Geçerli bir alan adı girin (ör. durum.ornek.com); http:// ve / olmadan")
		}
		// Uygulamanın kendi adresi (BASE_URL) ya da isteğin geldiği adres
		// olamaz; aksi halde o alan adında yönetim API'si (giriş dahil)
		// kapanır ve kimse arayüze erişemez. BASE_URL boşken de isteğin
		// geldiği adres kontrol edilir.
		if base := s.baseHost(); (base != "" && p.CustomDomain == base) || p.CustomDomain == reqHost {
			return p, badInput("Özel alan adı uygulamanın kendi adresi olamaz")
		}
	}
	if in.ShowLatency != nil {
		p.ShowLatency = *in.ShowLatency
	}
	if in.ShowTargets != nil {
		p.ShowTargets = *in.ShowTargets
	}
	if in.BarRange != nil {
		if !store.ValidBarRange(*in.BarRange) {
			return p, badInput("Çubuk görünümü recent, 24h veya 90d olmalı")
		}
		p.BarRange = *in.BarRange
	}
	layout, layoutIncidents, hasLayout, err := parseLayout(in.Layout)
	if err != nil {
		return p, err
	}
	switch {
	case in.ShowIncidents != nil:
		p.ShowIncidents = *in.ShowIncidents
	case layoutIncidents != nil:
		p.ShowIncidents = *layoutIncidents
	}
	if hasLayout {
		p.Layout = layout
	}
	p.Layout = store.NormalizeLayout(p.Layout, p.ShowIncidents)
	if in.Collapsible != nil {
		p.Collapsible = *in.Collapsible
	}
	if in.IncidentDays != nil {
		if !store.ValidIncidentDays(*in.IncidentDays) {
			return p, badInput("Olay penceresi 7, 14, 30 veya 90 gün olmalı")
		}
		p.IncidentDays = *in.IncidentDays
	}
	if in.UptimeWindows != nil {
		for _, w := range *in.UptimeWindows {
			if !slices.Contains(store.UptimeWindowOptions, w) {
				return p, badInput("Uptime penceresi 24h, 7d, 30d veya 90d olmalı")
			}
		}
		p.UptimeWindows = store.NormalizeUptimeWindows(*in.UptimeWindows)
	}
	if in.Lang != nil {
		if !i18n.Valid(*in.Lang) {
			return p, badInput("Sayfa dili tr veya en olmalı")
		}
		p.Lang = *in.Lang
	}
	if in.Published != nil {
		p.Published = *in.Published
	}
	if in.Subscriptions != nil {
		if *in.Subscriptions && (old == nil || !old.Subscriptions) {
			if _, ok := s.systemMailer(ctx); !ok {
				return p, badInput("Abonelik için önce Ayarlar > Giriş'te sistem e-postası seçin")
			}
		}
		p.Subscriptions = *in.Subscriptions
	}
	if in.MaintRemindHours != nil {
		if *in.MaintRemindHours < 0 || *in.MaintRemindHours > store.MaxMaintRemindHours {
			return p, badInput(fmt.Sprintf("Bakım hatırlatması 0 ile %d saat arasında olmalı", store.MaxMaintRemindHours))
		}
		p.MaintRemindHours = *in.MaintRemindHours
	} else if old == nil {
		p.MaintRemindHours = 24
	}
	if in.MembersOnly != nil {
		p.MembersOnly = *in.MembersOnly
	}
	if in.NoIndex != nil {
		p.NoIndex = *in.NoIndex
	}
	if in.Password != nil {
		if *in.Password == "" {
			p.PasswordHash = ""
		} else {
			// Yeni şifre en az 8 karakter; daha kısa eski şifreler çalışmaya devam eder.
			if runes(*in.Password) < pagePasswordMin || len(*in.Password) > 72 {
				return p, badInput("Sayfa şifresi 8-72 karakter olmalı")
			}
			hash, err := bcrypt.GenerateFromPassword([]byte(*in.Password), bcryptCost)
			if err != nil {
				return p, err
			}
			p.PasswordHash = string(hash)
		}
	}
	p.HasPassword = p.PasswordHash != ""
	if in.Translations != nil {
		tr, err := cleanTranslations(*in.Translations, p.Lang)
		if err != nil {
			return p, err
		}
		p.Translations = tr
	}

	// Benzersizlik: kullanıcıya anlaşılır mesaj (yazımdaki UNIQUE hatası yedek kontrol).
	if other, err := s.store.PageBySlug(ctx, p.Slug); err == nil && other.ID != p.ID {
		return p, errSlugTaken
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		return p, err
	}
	if p.CustomDomain != "" {
		if other, err := s.store.PageByDomain(ctx, p.CustomDomain); err == nil && other.ID != p.ID {
			return p, errDomainTaken
		} else if err != nil && !errors.Is(err, store.ErrNotFound) {
			return p, err
		}
	}
	return p, nil
}

var (
	errSlugTaken   = &inputError{http.StatusConflict, "Bu adres başka bir durum sayfasında kullanılıyor"}
	errDomainTaken = &inputError{http.StatusConflict, "Bu alan adı başka bir durum sayfasında kullanılıyor"}
)

// conflictError yazım sırasındaki benzersizlik hatasını anlaşılır hataya çevirir.
func conflictError(err error) error {
	switch store.PageConflict(err) {
	case "slug":
		return errSlugTaken
	case "custom_domain":
		return errDomainTaken
	}
	return err
}

// pageViews yönetim ekranı için sayfalar: silinmiş monitörler gruplardan
// çıkarılır (aksi halde sayfa kaydedilirken "bulunamadı" hatası alınırdı).
func (s *Server) pageViews(ctx context.Context, pages []store.StatusPage) ([]store.StatusPage, error) {
	pages, _, err := s.pageViewsWith(ctx, pages)
	return pages, err
}

// pageViewsWith pageViews'ın sayfalardaki (var olan) monitörleri de dönen biçimi.
func (s *Server) pageViewsWith(ctx context.Context, pages []store.StatusPage) ([]store.StatusPage, map[int64]store.Monitor, error) {
	var ids []int64
	for _, p := range pages {
		ids = append(ids, p.MonitorIDs()...)
	}
	existing, err := s.store.MonitorsByIDs(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	for i, p := range pages {
		sections := make([]store.PageSection, len(p.Sections))
		for j, sec := range p.Sections {
			mons := make([]store.PageMonitor, 0, len(sec.Monitors))
			for _, m := range sec.Monitors {
				if _, ok := existing[m.ID]; ok {
					mons = append(mons, m)
				}
			}
			sections[j] = store.PageSection{Title: sec.Title, Monitors: mons, TagID: sec.TagID, TagValue: sec.TagValue, Titles: sec.Titles}
		}
		pages[i].Sections = sections
	}
	return pages, existing, nil
}

// pageSummary liste ekranındaki sayfa kartının özeti: anlık durum, uptime
// ortalamaları, son olay ve önizleme küçük resmi için grup başına monitör durumları.
type pageSummary struct {
	Status   string `json:"status"` // up | partial | down | unknown (herkese açık sayfayla aynı kural)
	Monitors int    `json:"monitors"`
	Down     int    `json:"down"`
	// Uptime24h/Uptime30d sayfadaki monitörlerin yüzdelerinin ortalaması; veri yoksa null.
	Uptime24h    *float64             `json:"uptime_24h"`
	Uptime30d    *float64             `json:"uptime_30d"`
	Sections     []pageSummarySection `json:"sections"`
	LastIncident *publicIncident      `json:"last_incident"` // en yeni süren olay; yoksa son 90 günün en yeni olayı; yoksa null
	Ongoing      int                  `json:"ongoing"`       // süren olay sayısı
}

type pageSummarySection struct {
	Title    string   `json:"title"`
	Statuses []string `json:"statuses"` // monitör sırasıyla up | down | pending | paused | maintenance
}

type pageListItem struct {
	store.StatusPage
	Summary pageSummary `json:"summary"`
}

const (
	summaryIncidentWindow = 90 * 86400
	summaryIncidentLimit  = 1000
)

// pageSummaries tüm sayfaların özetini sayfa sayısından bağımsız, sabit sayıda
// sorguyla hesaplar (saatlik ve günlük özet, olaylar: birer sorgu).
func (s *Server) pageSummaries(ctx context.Context, pages []store.StatusPage, mons map[int64]store.Monitor) ([]pageListItem, error) {
	out := make([]pageListItem, len(pages))
	var ids []int64
	seen := map[int64]bool{}
	for _, p := range pages {
		for _, id := range p.MonitorIDs() {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	now := s.now().Unix()
	hourly, err := s.store.HourlyFor(ctx, ids, now-now%3600-(publicHours-1)*3600)
	if err != nil {
		return nil, err
	}
	daily, err := s.store.DailyFor(ctx, ids, s.store.DayStarts(now, 30)[0])
	if err != nil {
		return nil, err
	}
	incs, err := s.store.IncidentsFor(ctx, ids, now-summaryIncidentWindow, summaryIncidentLimit)
	if err != nil {
		return nil, err
	}
	pct := func(bs []store.Bucket) (float64, bool) {
		var up, down int64
		for _, b := range bs {
			up += b.Up
			down += b.Down
		}
		if up+down == 0 {
			return 0, false
		}
		return 100 * float64(up) / float64(up+down), true
	}
	avg := func(sum float64, n int) *float64 {
		if n == 0 {
			return nil
		}
		v := math.Round(1000*sum/float64(n)) / 1000
		return &v
	}
	for i, p := range pages {
		sum := pageSummary{Sections: []pageSummarySection{}}
		names := map[int64]string{}
		var statuses []string
		var s24, s30 float64
		var n24, n30 int
		for _, sec := range p.Sections {
			ss := pageSummarySection{Title: sec.Title, Statuses: []string{}}
			for _, pm := range sec.Monitors {
				m, ok := mons[pm.ID]
				if !ok {
					continue
				}
				names[m.ID] = pm.Name
				if pm.Name == "" {
					names[m.ID] = m.Name
				}
				st := monitorStatus(m)
				ss.Statuses = append(ss.Statuses, st)
				statuses = append(statuses, st)
				if st == "down" {
					sum.Down++
				}
				if v, ok := pct(hourly[m.ID]); ok {
					s24 += v
					n24++
				}
				if v, ok := pct(daily[m.ID]); ok {
					s30 += v
					n30++
				}
			}
			sum.Sections = append(sum.Sections, ss)
		}
		sum.Monitors = len(statuses)
		sum.Status = overallStatus(statuses)
		sum.Uptime24h, sum.Uptime30d = avg(s24, n24), avg(s30, n30)
		// Süren olay varsa en yeni süren olay gösterilir: daha yeni ama çözülmüş
		// bir olay süren kesintiyi gizlemesin. Yoksa en yeni olay.
		var latest, ongoing *publicIncident
		for _, in := range incs { // en yeniden eskiye
			name, ok := names[in.MonitorID]
			if !ok {
				continue
			}
			pi := &publicIncident{Monitor: name, StartedAt: in.StartedAt, ResolvedAt: in.ResolvedAt}
			if latest == nil {
				latest = pi
			}
			if in.ResolvedAt == 0 {
				if ongoing == nil {
					ongoing = pi
				}
				sum.Ongoing++
			}
		}
		sum.LastIncident = latest
		if ongoing != nil {
			sum.LastIncident = ongoing
		}
		out[i] = pageListItem{StatusPage: p, Summary: sum}
	}
	return out, nil
}

func (s *Server) listPages(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListPages(r.Context())
	var mons map[int64]store.Monitor
	if err == nil {
		list, mons, err = s.pageViewsWith(r.Context(), list)
	}
	var items []pageListItem
	if err == nil {
		items, err = s.pageSummaries(r.Context(), list, mons)
	}
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) respondPage(w http.ResponseWriter, r *http.Request, id int64, status int) {
	p, err := s.store.GetPage(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	list, err := s.pageViews(r.Context(), []store.StatusPage{p})
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, status, list[0])
}

func (s *Server) getPage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	s.respondPage(w, r, id, http.StatusOK)
}

// pageDetail işlem kaydı için kısa özet.
func pageDetail(p store.StatusPage) string {
	parts := []string{"/durum/" + p.Slug}
	if p.CustomDomain != "" {
		parts = append(parts, "alan adı: "+p.CustomDomain)
	}
	if !p.Published {
		parts = append(parts, "yayında değil")
	}
	if p.HasPassword {
		parts = append(parts, "şifreli")
	}
	if p.MembersOnly {
		parts = append(parts, "yalnız panel kullanıcıları")
	}
	return strings.Join(parts, ", ")
}

func (s *Server) createPage(w http.ResponseWriter, r *http.Request) {
	var in pageInput
	if !readJSON(w, r, &in) {
		return
	}
	if in.Lang == nil {
		// Dil belirtilmezse yeni sayfa oluşturan kullanıcının arayüz dilinde başlar.
		l := userLang(r)
		in.Lang = &l
	}
	p, err := s.normalizePage(r.Context(), &in, nil, requestHost(r), isPageAdmin(userFrom(r)))
	if err != nil {
		s.writeInputError(w, err)
		return
	}
	if err := s.store.CreatePage(r.Context(), &p); err != nil {
		s.writeInputError(w, conflictError(err))
		return
	}
	s.pagesChanged(r.Context())
	s.audit(r, store.User{}, "status_page.create", "status_page", p.ID, p.Title, pageDetail(p))
	s.respondPage(w, r, p.ID, http.StatusCreated)
}

func (s *Server) updatePage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	old, err := s.store.GetPage(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	var in pageInput
	if !readJSON(w, r, &in) {
		return
	}
	p, err := s.normalizePage(r.Context(), &in, &old, requestHost(r), isPageAdmin(userFrom(r)))
	if err != nil {
		s.writeInputError(w, err)
		return
	}
	if err := s.store.UpdatePage(r.Context(), &p); err != nil {
		s.writeInputError(w, conflictError(err))
		return
	}
	s.pagesChanged(r.Context())
	detail := pageDetail(p)
	switch {
	case old.HasPassword && !p.HasPassword:
		detail += ", şifre kaldırıldı"
	case p.PasswordHash != old.PasswordHash:
		detail += ", şifre değiştirildi"
	}
	s.audit(r, store.User{}, "status_page.update", "status_page", id, p.Title, detail)
	s.respondPage(w, r, id, http.StatusOK)
}

func (s *Server) deletePage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	old, err := s.store.GetPage(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if err := s.store.DeletePage(r.Context(), id); err != nil {
		s.dbError(w, err)
		return
	}
	s.pagesChanged(r.Context())
	s.audit(r, store.User{}, "status_page.delete", "status_page", id, old.Title, "/durum/"+old.Slug)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// previewPage yayında olmayan veya şifreli sayfanın herkese açık görünümü
// (önbelleğe alınmaz, şifre sorulmaz).
func (s *Server) previewPage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := s.store.GetPage(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	data, err := s.buildPublicPage(r.Context(), p)
	if err != nil {
		s.dbError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(data)
}

// previewDataInput düzenleyicideki canlı önizlemenin veri isteği: kaydedilmemiş
// monitör listesi ve çubuk ayarı.
type previewDataInput struct {
	PageID      int64   `json:"page_id"` // 0: yeni sayfa (duyuru yok)
	MonitorIDs  []int64 `json:"monitor_ids"`
	BarRange    string  `json:"bar_range"` // bilinmeyen: recent
	ShowTargets bool    `json:"show_targets"`
	ShowLatency bool    `json:"show_latency"`
	// IncidentDays olay penceresi (geçersiz: 14); UptimeWindows ek uptime pencereleri.
	IncidentDays  int      `json:"incident_days"`
	UptimeWindows []string `json:"uptime_windows"`
}

type previewIncident struct {
	MonitorID  int64 `json:"monitor_id"`
	StartedAt  int64 `json:"started_at"`
	ResolvedAt int64 `json:"resolved_at"`
}

// previewDataView monitör kimliğine göre herkese açık veriler (yalnızca
// editörlere; kimlikler düzenleyicinin gruplarıyla eşlemek için).
type previewDataView struct {
	Range         string                  `json:"range"`
	UptimeWindow  string                  `json:"uptime_window"`
	UpdatedAt     int64                   `json:"updated_at"`
	Monitors      map[int64]publicMonitor `json:"monitors"`
	Incidents     []previewIncident       `json:"incidents"`
	Announcements []publicAnnouncement    `json:"announcements"`
}

// previewData düzenleyicideki canlı önizleme için monitör verileri: sayfa
// kaydedilmeden, istemcideki ayarlarla herkese açık sayfa çizilir. Genel
// durum, grup düzeni ve dizilim istemcide hesaplanır.
func (s *Server) previewData(w http.ResponseWriter, r *http.Request) {
	var in previewDataInput
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	seen := map[int64]bool{}
	ids := make([]int64, 0, len(in.MonitorIDs))
	for _, id := range in.MonitorIDs {
		if id > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) > maxPageMonitors {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Bir sayfada en fazla %d monitör olabilir", maxPageMonitors))
		return
	}
	if !store.ValidBarRange(in.BarRange) {
		in.BarRange = store.BarRangeRecent
	}
	now := s.now().Unix()
	view := previewDataView{Incidents: []previewIncident{}, Announcements: []publicAnnouncement{}}
	if in.PageID > 0 {
		pg, err := s.store.GetPage(ctx, in.PageID)
		if err != nil {
			s.dbError(w, err)
			return
		}
		anns, err := s.store.ActiveAnnouncements(ctx, in.PageID, now)
		if err != nil {
			s.dbError(w, err)
			return
		}
		view.Announcements = toPublicAnnouncements(anns, pg.Lang)
	}
	data, err := s.publicMonitorData(ctx, ids, in.BarRange, in.ShowTargets, now, in.UptimeWindows...)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if in.ShowLatency {
		lat, err := s.publicLatencies(ctx, ids, now)
		if err != nil {
			s.dbError(w, err)
			return
		}
		data.setLatency(lat)
	}
	view.Range, view.UptimeWindow, view.UpdatedAt, view.Monitors = data.barRange, data.window, now, data.pub
	incs, err := s.store.IncidentsFor(ctx, ids, now-incidentWindow(store.StatusPage{IncidentDays: in.IncidentDays}), publicIncidentLimit)
	if err != nil {
		s.dbError(w, err)
		return
	}
	for _, in := range incs {
		view.Incidents = append(view.Incidents, previewIncident{MonitorID: in.MonitorID, StartedAt: in.StartedAt, ResolvedAt: in.ResolvedAt})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, view)
}

// Logo ------------------------------------------------------------------------------

func writeLogo(w http.ResponseWriter, data []byte, typ, cacheControl string) {
	h := w.Header()
	h.Set("Content-Type", typ)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", cacheControl)
	h.Set("Content-Security-Policy", "default-src 'none'")
	w.Write(data)
}

func (s *Server) getPageLogo(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	data, typ, err := s.store.PageLogo(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeLogo(w, data, typ, "private, no-cache")
}

// putPageLogo ham gövdeyle logo yükler. Başlıktaki tür, içeriğin gerçek
// türüyle (http.DetectContentType) aynı olmalı; SVG kabul edilmez.
func (s *Server) putPageLogo(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := s.store.GetPage(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	declared, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if !logoTypes[declared] {
		writeError(w, http.StatusUnsupportedMediaType, "Logo PNG, JPEG veya WebP olmalı")
		return
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, maxLogoBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Logo okunamadı")
		return
	}
	if len(data) > maxLogoBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "Logo en fazla 512 KB olabilir")
		return
	}
	if len(data) == 0 {
		writeError(w, http.StatusBadRequest, "Logo dosyası boş")
		return
	}
	if http.DetectContentType(data) != declared {
		writeError(w, http.StatusUnsupportedMediaType, "Dosya içeriği PNG, JPEG veya WebP değil")
		return
	}
	if err := s.store.SetPageLogo(r.Context(), id, data, declared); err != nil {
		s.dbError(w, err)
		return
	}
	s.pagesChanged(r.Context())
	s.audit(r, store.User{}, "status_page.logo", "status_page", id, p.Title, fmt.Sprintf("%s, %d KB", declared, (len(data)+1023)/1024))
	s.respondPage(w, r, id, http.StatusOK)
}

func (s *Server) deletePageLogo(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := s.store.GetPage(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if err := s.store.SetPageLogo(r.Context(), id, nil, ""); err != nil {
		s.dbError(w, err)
		return
	}
	s.pagesChanged(r.Context())
	s.audit(r, store.User{}, "status_page.logo_delete", "status_page", id, p.Title, "")
	s.respondPage(w, r, id, http.StatusOK)
}

// Duyurular -------------------------------------------------------------------------

type announcementInput struct {
	Title    string `json:"title"`
	Body     string `json:"body"`
	Severity string `json:"severity"`
	StartsAt int64  `json:"starts_at"`
	EndsAt   int64  `json:"ends_at"`
	// Translations diğer dildeki başlık/metin (ÜRÜN-49c); nil = değişmez.
	Translations map[string]store.AnnouncementText `json:"translations"`
	// Yalnızca eklemede: duyurunun kopyası şu sayfalara da eklenir (PageIDs)
	// ya da tüm sayfalara (AllPages). Kopyalar bağımsız kayıtlardır; sonradan
	// her sayfada ayrı düzenlenir.
	PageIDs  []int64 `json:"page_ids"`
	AllPages bool    `json:"all_pages"`
}

func (s *Server) normalizeAnnouncement(in announcementInput, a *store.Announcement) error {
	a.Title = strings.TrimSpace(in.Title)
	if n := runes(a.Title); n < 1 || n > 200 {
		return badInput("Duyuru başlığı 1-200 karakter olmalı")
	}
	a.Body = strings.TrimSpace(in.Body)
	if runes(a.Body) > 5000 {
		return badInput("Duyuru metni en fazla 5000 karakter olabilir")
	}
	a.Severity = in.Severity
	if a.Severity == "" {
		a.Severity = "info"
	}
	if !announcementSeverities[a.Severity] {
		return badInput("Önem derecesi info, warning, danger veya success olmalı")
	}
	if in.StartsAt < 0 || in.EndsAt < 0 {
		return badInput("Geçersiz zaman")
	}
	a.StartsAt = in.StartsAt
	if a.StartsAt == 0 {
		a.StartsAt = s.now().Unix()
	}
	a.EndsAt = in.EndsAt
	if a.EndsAt != 0 && a.EndsAt <= a.StartsAt {
		return badInput("Bitiş zamanı başlangıçtan sonra olmalı")
	}
	if in.Translations != nil {
		tr, err := cleanAnnTranslations(in.Translations)
		if err != nil {
			return err
		}
		a.Translations = tr
	}
	return nil
}

func (s *Server) listAnnouncements(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.store.GetPage(r.Context(), id); err != nil {
		s.dbError(w, err)
		return
	}
	list, err := s.store.ListAnnouncements(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) createAnnouncement(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := s.store.GetPage(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	var in announcementInput
	if !readJSON(w, r, &in) {
		return
	}
	a := store.Announcement{PageID: id}
	if err := s.normalizeAnnouncement(in, &a); err != nil {
		s.writeInputError(w, err)
		return
	}
	// Diğer sayfalara kopya: var olan sayfalar, bu sayfa hariç, tekilleştirilmiş.
	var others []store.StatusPage
	if in.AllPages || len(in.PageIDs) > 0 {
		pages, err := s.store.ListPages(r.Context())
		if err != nil {
			s.dbError(w, err)
			return
		}
		want := map[int64]bool{}
		for _, pid := range in.PageIDs {
			want[pid] = true
		}
		for _, op := range pages {
			if op.ID != id && (in.AllPages || want[op.ID]) {
				others = append(others, op)
				delete(want, op.ID)
			}
		}
		delete(want, id)
		if len(want) > 0 && !in.AllPages {
			writeError(w, http.StatusBadRequest, "Seçilen durum sayfalarından biri bulunamadı")
			return
		}
	}
	if err := s.store.CreateAnnouncement(r.Context(), &a); err != nil {
		s.dbError(w, err)
		return
	}
	names := []string{p.Title}
	for _, op := range others {
		c := a
		c.ID, c.PageID = 0, op.ID
		if err := s.store.CreateAnnouncement(r.Context(), &c); err != nil {
			s.dbError(w, err)
			return
		}
		names = append(names, op.Title)
		s.subNotifyAnnouncement(op, c)
	}
	s.subNotifyAnnouncement(p, a)
	s.pagesChanged(r.Context())
	detail := "sayfa: " + p.Title + ", " + a.Severity
	if len(others) > 0 {
		detail = "sayfalar: " + strings.Join(names, ", ") + "; " + a.Severity
	}
	s.audit(r, store.User{}, "announcement.create", "announcement", a.ID, a.Title, detail)
	writeJSON(w, http.StatusCreated, struct {
		store.Announcement
		Copies int `json:"copies"` // diğer sayfalara eklenen kopya sayısı
	}{a, len(others)})
}

func (s *Server) updateAnnouncement(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, err := s.store.GetAnnouncement(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	var in announcementInput
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.normalizeAnnouncement(in, &a); err != nil {
		s.writeInputError(w, err)
		return
	}
	if err := s.store.UpdateAnnouncement(r.Context(), &a); err != nil {
		s.dbError(w, err)
		return
	}
	s.pagesChanged(r.Context())
	s.audit(r, store.User{}, "announcement.update", "announcement", a.ID, a.Title, a.Severity)
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) deleteAnnouncement(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, err := s.store.GetAnnouncement(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if err := s.store.DeleteAnnouncement(r.Context(), id); err != nil {
		s.dbError(w, err)
		return
	}
	s.pagesChanged(r.Context())
	s.audit(r, store.User{}, "announcement.delete", "announcement", id, a.Title, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
