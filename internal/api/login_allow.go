package api

// Panel girişi IP izin listesi (ÜRÜN-62).
//
// AppSettings.LoginAllowNets boş değilse tarayıcıdan giriş (parola, 2FA
// adımı, OIDC başlatma) ve çerez oturumuyla yapılan her istek yalnız listedeki
// ağlardan kabul edilir; dışarıdan 403 code=ip_not_allowed. API anahtarı,
// mobil belirteç, ajan/push uçları ve genel durum sayfaları süzülmez.
// Kendini kilitlemeye karşı: kaydederken isteği yapan adres listede olmalı,
// loopback hep açık ve LOGIN_ALLOW_OFF=1 ortam değişkeni süzgeci kapatır.

import (
	"net/http"
	"net/netip"
	"os"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// loginAllowOff kurtarma anahtarı: panel LOGIN_ALLOW_OFF=1 ile başlatılırsa
// liste uygulanmaz (yönetici listeyi düzeltip yeniden başlatır).
func loginAllowOff() bool { return os.Getenv("LOGIN_ALLOW_OFF") == "1" }

// ipInLoginNets ip listedeki bir ağa düşüyor mu (boş liste = evet; loopback
// hep evet). Çözülemeyen adres reddedilir.
func ipInLoginNets(ip string, nets []string) bool {
	if len(nets) == 0 {
		return true
	}
	ad, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	ad = ad.Unmap()
	if ad.IsLoopback() {
		return true
	}
	for _, n := range nets {
		if p, err := store.ParseLoginNet(n); err == nil && p.Contains(ad) {
			return true
		}
	}
	return false
}

// loginIPAllowed bu istek panel girişine izinli bir adresten mi.
func (s *Server) loginIPAllowed(r *http.Request) bool {
	if loginAllowOff() {
		return true
	}
	return ipInLoginNets(clientIP(r), s.engine.Settings().LoginAllowNets)
}

// denyLoginIP izinsiz adresten gelen isteği 403 ile reddeder; reddettiyse true.
func (s *Server) denyLoginIP(w http.ResponseWriter, r *http.Request) bool {
	if s.loginIPAllowed(r) {
		return false
	}
	writeJSON(w, http.StatusForbidden, map[string]string{
		"error": "Bu adresten panele giriş izni yok (" + clientIP(r) + ")", "code": "ip_not_allowed",
	})
	return true
}
