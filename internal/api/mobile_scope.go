package api

import (
	"context"
	"net/http"
	"regexp"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Mobil cihaz belirteci (ubm_, kapsam store.ScopeMobile) izin listesi.
//
// Kural read kapsamıyla aynıdır: burada adı geçmeyen uç (yeni eklenenler dahil)
// mobil belirtece kapalıdır. Okuma tarafı read listesinin üstüne bakım, canlı
// akış ve mobil uçları ekler; yazma tarafı yalnız uygulamanın ihtiyacıdır
// (olay onay/erteleme, bakım başlatma/bitirme, kendi cihazı ve push kaydı).
// Rol yine de geçerlidir: izleyici belirteç ack/bakım uçlarında 403 alır.

const mobileKeyPrefix = "ubm_"

var mobileReadExact = map[string]bool{
	"/api/maintenance":    true,
	"/api/events":         true,
	"/api/mobile/home":    true,
	"/api/mobile/more":    true,
	"/api/mobile/devices": true,
}

var (
	mobileReadRe  = regexp.MustCompile(`^/api/maintenance/[0-9]+$`)
	mobileWriteRe = regexp.MustCompile(`^(POST|DELETE) /api/incidents/[0-9]+/(ack|snooze)$|` +
		`^POST /api/maintenance/[0-9]+/(pause|resume|end)$|^POST /api/monitors/[0-9]+/(pause|resume)$|` +
		`^POST /api/mobile/(maintenance|push|push/test)$|^DELETE /api/mobile/push$|^DELETE /api/mobile/devices/[0-9]+$|` +
		`^POST /api/mobile/devices/current/(manage|key)$`)
)

// mobileExtRes eklentilerin (Pro) müdahale düzeyinde mobil belirtece açtığı
// uçlar: desen "YÖNTEM /yol" biçiminde, ^...$ ile. Yalnız init'te eklenir.
var mobileExtRes []*regexp.Regexp

// RegisterMobileRoute müdahale düzeyindeki mobil belirtece bir uç açar (ör. Pro
// nöbet: `^GET /api/pro/nobet/simdi$`). Rol sarmalayıcıları yine geçerlidir.
func RegisterMobileRoute(pattern string) {
	mobileExtRes = append(mobileExtRes, regexp.MustCompile(pattern))
}

// Mobil erişim düzeyleri (MOBIL-TASARIM-2 4.1).
const (
	mobileWatch   = "watch"   // yalnız izle: belirteç rolü viewer
	mobileRespond = "respond" // müdahale (varsayılan): mobileScopeAllows
	mobileManage  = "manage"  // yönetim: müdahale + mobileManageAllows
)

// mobileManageRe yönetim düzeyinin ek uçları (MOBIL-TASARIM-2 3.1). Panelde
// kalanlar (3.2: yedek/içe aktarma, ayar yazma, lisans yazma, OIDC, API
// anahtarları, kullanıcı ekleme/silme/parola, durum sayfası düzenleme/logo,
// kontrol noktası ekleme/belirteç, sunucu ekleme) burada YOK: yönetim düzeyinde
// de mobile_scope ile reddedilir. Rol sarmalayıcıları ayrıca geçerlidir.
var mobileManageRe = regexp.MustCompile(strings.Join([]string{
	// izleyiciler
	`^POST /api/monitors$`, `^(PUT|DELETE) /api/monitors/[0-9]+$`, `^POST /api/monitors/[0-9]+/clone$`,
	`^POST /api/monitors/bulk$`, `^PUT /api/monitors/[0-9]+/(notifications|tags|locations)$`,
	`^GET /api/monitors/[0-9]+/locations$`,
	// olaylar
	`^POST /api/incidents$`, `^(PUT|DELETE) /api/incidents/[0-9]+$`, `^POST /api/incidents/[0-9]+/updates$`,
	`^DELETE /api/incidents/[0-9]+/updates/[0-9]+$`,
	// bakım
	`^POST /api/maintenance$`, `^(PUT|DELETE) /api/maintenance/[0-9]+$`,
	// durum sayfaları ve duyurular
	`^GET /api/status-pages$`, `^(GET|POST) /api/status-pages/[0-9]+/announcements$`,
	`^(PUT|DELETE) /api/announcements/[0-9]+$`,
	// bildirim kanalları (gizli değerler panelde)
	`^GET /api/notifications$`, `^POST /api/notifications/test$`, `^PUT /api/notifications/[0-9]+/active$`,
	// etiketler
	`^(GET|POST) /api/tags$`, `^(PUT|DELETE) /api/tags/[0-9]+$`,
	// sunucular
	`^PUT /api/servers/[0-9]+/(alerts|notifications)$`, `^PUT /api/servers/[0-9]+/inventory/certs/[^/]+$`,
	`^GET /api/servers/[0-9]+/checks$`, `^PUT /api/servers/[0-9]+/checks/[^/]+$`,
	// kontrol noktaları, bağlantı matrisi
	`^GET /api/probes$`, `^POST /api/probes/[0-9]+/update$`, `^POST /api/probes/update-all$`, `^GET /api/mesh$`,
	// kullanıcılar (ekleme, silme, parola panelde)
	`^GET /api/users$`, `^PUT /api/users/[0-9]+$`, `^POST /api/users/[0-9]+/2fa/reset$`,
	// işlem kaydı, ayarlar ve lisans (yalnız okuma)
	`^GET /api/audit$`, `^GET /api/audit/facets$`, `^GET /api/settings$`, `^GET /api/license/detail$`,
	// başka cihazın yönetim izni (yönetici)
	`^PUT /api/mobile/devices/[0-9]+/manage$`,
}, "|"))

// mobileSessionExempt sessionOnly (apikeys.go) kapsamındaki ama yönetim
// düzeyinde mobil belirtece açılan uçlar; kapsam denetimi yine çalışır.
var mobileSessionExempt = regexp.MustCompile(`^PUT /api/users/[0-9]+$|^POST /api/users/[0-9]+/2fa/reset$`)

func mobileScopeAllows(method, path string) bool {
	if method == http.MethodGet || method == http.MethodHead {
		if readScopeAllows(method, path) || mobileReadExact[path] || mobileReadRe.MatchString(path) {
			return true
		}
	}
	if method == http.MethodHead {
		method = http.MethodGet
	}
	key := method + " " + path
	for _, re := range mobileExtRes {
		if re.MatchString(key) {
			return true
		}
	}
	return mobileWriteRe.MatchString(key)
}

// mobileManageAllows yönetim düzeyinin ek uçları.
func mobileManageAllows(method, path string) bool {
	if method == http.MethodHead {
		method = http.MethodGet
	}
	return mobileManageRe.MatchString(method + " " + path)
}

// mobileScopeCode mobil belirtecin isteğe kararı: "" izinli, "mobile_manage_off"
// (uç yönetim düzeyinde, cihazda yönetim kapalı), "mobile_scope" (uç mobile kapalı).
func mobileScopeCode(manage bool, method, path string) string {
	switch {
	case mobileScopeAllows(method, path):
		return ""
	case !mobileManageAllows(method, path):
		return "mobile_scope"
	case manage:
		return ""
	}
	return "mobile_manage_off"
}

// scopeAllows anahtar kapsamının isteğe izin verip vermediği. manage yalnız
// mobil belirteçte anlamlıdır: cihazın etkin yönetim izni (cihaz + panel anahtarı).
func scopeAllows(scope string, manage bool, method, path string) bool {
	switch scope {
	case store.ScopeFull:
		return true
	case store.ScopeRead:
		return readScopeAllows(method, path)
	case store.ScopeMobile:
		return mobileScopeCode(manage, method, path) == ""
	}
	return false
}

// keyScopeCode anahtarın isteğe kararı: "" izinli; değilse 403 kodu
// (read_only_key | mobile_scope | mobile_manage_off | "-" tam yetkili değil, kapsamsız).
// Cihaz yönetim izni yalnız gerektiğinde (yönetim ucu) okunur.
func (s *Server) keyScopeCode(ctx context.Context, k store.APIKey, method, path string) string {
	switch k.Scope {
	case store.ScopeFull:
		return ""
	case store.ScopeRead:
		if readScopeAllows(method, path) {
			return ""
		}
		return "read_only_key"
	case store.ScopeMobile:
		code := mobileScopeCode(false, method, path)
		if code == "mobile_manage_off" && s.mobileManageOn(ctx, k.ID) {
			return ""
		}
		return code
	}
	return "-"
}

// mobileManageOn belirtecin cihazında yönetim etkin mi (cihaz izni ve panel anahtarı).
func (s *Server) mobileManageOn(ctx context.Context, keyID int64) bool {
	if !s.mobileManageSetting(ctx) {
		return false
	}
	on, err := s.store.MobileManageByKey(ctx, keyID)
	return err == nil && on
}

// mobileManageSetting panel genelinde mobil yönetime izin (Ayarlar > Genel).
func (s *Server) mobileManageSetting(ctx context.Context) bool {
	a, err := s.store.LoadSettings(ctx)
	return err == nil && a.MobileManageOn()
}

// mobileAccess cihazın etkin düzeyi (watch | respond | manage).
func mobileAccess(d store.MobileDevice, panelOn bool) string {
	switch {
	case d.Manage && panelOn:
		return mobileManage
	case d.Role == store.RoleViewer:
		return mobileWatch
	}
	return mobileRespond
}
