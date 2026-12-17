package api

// Yalnız SSO girişi (ÜRÜN-92).
//
// OIDCSettings.OIDCOnly açıkken parola adımı (web POST /api/auth/login, mobil
// POST /api/mobile/login) 403 code=password_login_disabled döner. Kural yalnız
// SSO etkinken ve SSO'ya bağlı en az bir etkin yönetici varken uygulanır; bağ
// kaldırılırsa parola girişi kendiliğinden geri gelir. Kurtarma: panel
// BEKCI_PASSWORD_LOGIN=1 ile başlatılır. Kurulum (ilk kullanıcı) etkilenmez:
// o sırada SSO'ya bağlı yönetici olamaz.

import (
	"context"
	"net/http"
	"os"
)

func passwordLoginForced() bool { return os.Getenv("BEKCI_PASSWORD_LOGIN") == "1" }

// passwordLoginDisabledFor verilen SSO ayarlarıyla parola girişi kapalı mı.
func (s *Server) passwordLoginDisabledFor(ctx context.Context, o OIDCSettings) bool {
	if passwordLoginForced() || !o.Enabled || !o.OIDCOnly {
		return false
	}
	n, err := s.store.CountOIDCAdmins(ctx)
	return err == nil && n > 0
}

// denyPasswordLogin parola girişi kapalıysa 403 yazar ve true döner.
func (s *Server) denyPasswordLogin(w http.ResponseWriter, r *http.Request) bool {
	o, err := s.loadOIDC(r.Context())
	if err != nil || !s.passwordLoginDisabledFor(r.Context(), o) {
		return false
	}
	writeJSON(w, http.StatusForbidden, map[string]string{
		"error": "Bu panelde parola ile giriş kapalı; SSO ile giriş yapın", "code": "password_login_disabled",
	})
	return true
}
