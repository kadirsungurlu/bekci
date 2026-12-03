package api

import (
	"net/http"
	"regexp"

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
	"/api/mobile/devices": true,
}

var (
	mobileReadRe  = regexp.MustCompile(`^/api/maintenance/[0-9]+$`)
	mobileWriteRe = regexp.MustCompile(`^(POST|DELETE) /api/incidents/[0-9]+/(ack|snooze)$|` +
		`^POST /api/maintenance/[0-9]+/(pause|resume|end)$|` +
		`^POST /api/mobile/(maintenance|push)$|^DELETE /api/mobile/push$|^DELETE /api/mobile/devices/[0-9]+$`)
)

func mobileScopeAllows(method, path string) bool {
	if method == http.MethodGet || method == http.MethodHead {
		return readScopeAllows(method, path) || mobileReadExact[path] || mobileReadRe.MatchString(path)
	}
	return mobileWriteRe.MatchString(method + " " + path)
}

// scopeAllows anahtar kapsamının isteğe izin verip vermediği.
func scopeAllows(scope, method, path string) bool {
	switch scope {
	case store.ScopeFull:
		return true
	case store.ScopeRead:
		return readScopeAllows(method, path)
	case store.ScopeMobile:
		return mobileScopeAllows(method, path)
	}
	return false
}
