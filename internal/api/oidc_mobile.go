package api

// Mobil OIDC girişi (503). Akış:
//  1. Uygulama GET /api/mobile/oidc/start?redirect=bekci://oidc&challenge=<S256>
//     adresini sistem tarayıcı oturumunda (ASWebAuthenticationSession) açar.
//     challenge = base64url(sha256(verifier)), dolgusuz 43 karakter.
//  2. Sağlayıcı web akışıyla aynı /api/auth/oidc/callback adresine döner
//     (sağlayıcıda ek dönüş adresi gerekmez). Mobil state'te oturum çerezi
//     açılmaz; 60 sn geçerli, tek kullanımlık kod üretilip
//     bekci://oidc?code=... (hata: ?error=<kod>) adresine 302 yapılır.
//  3. Uygulama POST /api/mobile/oidc/exchange {code, verifier, cihaz alanları}
//     ile /api/mobile/login ile aynı yanıtı (ubm_ belirteci) alır.
// Kod yalnız SHA-256 özetiyle DB'de (oidc_mobile_codes): çok kopyalı panelde de çalışır.
// 2FA: web SSO girişi TOTP sormaz (kimlik sağlayıcıya bırakılır); mobilde de sorulmaz.

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

const (
	// mobileOIDCRedirect izin verilen tek dönüş adresi (açık yönlendirme yok).
	mobileOIDCRedirect     = "bekci://oidc"
	mobileOIDCCodeTTL      = 60 * time.Second
	oidcMobileCookiePrefix = "m."
)

// challenge: base64url(sha256) dolgusuz = 43 karakter; verifier RFC 7636 (43-128).
var (
	oidcChallengeRe = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	oidcVerifierRe  = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)
)

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.HandleFunc("GET /api/mobile/oidc/start", s.mobileOIDCStart)
		mux.HandleFunc("POST /api/mobile/oidc/exchange", s.mobileOIDCExchange)
	})
}

// GET /api/mobile/oidc/start (kimliksiz, tarayıcıda açılır).
func (s *Server) mobileOIDCStart(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	redirect := q.Get("redirect")
	if redirect == "" {
		redirect = mobileOIDCRedirect
	}
	if redirect != mobileOIDCRedirect {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Dönüş adresi yalnız " + mobileOIDCRedirect + " olabilir", "code": "redirect"})
		return
	}
	if q.Get("challenge_method") != "" && q.Get("challenge_method") != "S256" {
		s.oidcMobileFail(w, r, "challenge", nil)
		return
	}
	ch := q.Get("challenge")
	if !oidcChallengeRe.MatchString(ch) {
		s.oidcMobileFail(w, r, "challenge", nil)
		return
	}
	s.oidcBegin(w, r, store.OIDCState{MobileRedirect: redirect, Challenge: ch}, oidcMobileCookiePrefix, s.oidcMobileFail)
}

// oidcMobileFail uygulamaya hata koduyla döner (kod listesi oidcFail ile aynı).
func (s *Server) oidcMobileFail(w http.ResponseWriter, r *http.Request, code string, err error) {
	if err != nil {
		s.log.Warn("Mobil OIDC girişi başarısız", "neden", code, "hata", err)
	} else {
		s.log.Warn("Mobil OIDC girişi başarısız", "neden", code)
	}
	clearOIDCCookie(w, r)
	http.Redirect(w, r, mobileOIDCRedirect+"?error="+url.QueryEscape(code), http.StatusFound)
}

// oidcMobileFinish callback'in mobil sonu: oturum yerine tek kullanımlık kod.
func (s *Server) oidcMobileFinish(w http.ResponseWriter, r *http.Request, u store.User, st store.OIDCState, issuer, subject string) {
	ctx := r.Context()
	now := s.now()
	code := randomToken(32)
	if err := s.store.CreateOIDCMobileCode(ctx, hashToken(code), u.ID, st.Challenge, now.Add(mobileOIDCCodeTTL).Unix(), now.Unix()); err != nil {
		s.oidcMobileFail(w, r, "server", err)
		return
	}
	clearOIDCCookie(w, r)
	s.store.TouchOIDC(ctx, issuer, subject, now.Unix())
	s.audit(r, u, "login.oidc", "user", u.ID, u.Username, "issuer: "+issuer+", mobil")
	http.Redirect(w, r, mobileOIDCRedirect+"?code="+url.QueryEscape(code), http.StatusFound)
}

// POST /api/mobile/oidc/exchange: kod + verifier -> /api/mobile/login yanıtı.
func (s *Server) mobileOIDCExchange(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code     string `json:"code"`
		Verifier string `json:"verifier"`
		mobileDeviceIn
	}
	if !readJSON(w, r, &in) {
		return
	}
	if msg := in.normalize(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	ip := clientIP(r)
	now := s.now()
	if ok, wait := s.limiter.allowKeys(now, "ip:"+ip); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		writeError(w, http.StatusTooManyRequests, "Çok fazla başarısız deneme; biraz sonra tekrar deneyin")
		return
	}
	bad := func(code, msg string) {
		s.limiter.failKey("ip:"+ip, loginMaxPerIP, now)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg, "code": code})
	}
	if in.Code == "" || len(in.Code) > 128 || !oidcVerifierRe.MatchString(in.Verifier) {
		bad("oidc_code", "Kod veya doğrulayıcı geçersiz")
		return
	}
	userID, challenge, err := s.store.ConsumeOIDCMobileCode(r.Context(), hashToken(in.Code), now.Unix())
	if errors.Is(err, store.ErrNotFound) {
		bad("oidc_code", "Kod geçersiz, kullanılmış ya da süresi dolmuş")
		return
	}
	if err != nil {
		s.dbError(w, err)
		return
	}
	sum := sha256.Sum256([]byte(in.Verifier))
	if subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(challenge)) != 1 {
		bad("oidc_verifier", "Doğrulayıcı eşleşmiyor")
		return
	}
	if o, err := s.loadOIDC(r.Context()); err != nil || !o.Enabled {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "SSO girişi kapalı", "code": "oidc_disabled"})
		return
	}
	u, err := s.store.UserByID(r.Context(), userID)
	if errors.Is(err, store.ErrNotFound) {
		bad("oidc_code", "Kullanıcı bulunamadı")
		return
	}
	if err != nil {
		s.dbError(w, err)
		return
	}
	if u.Disabled {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Hesap devre dışı", "code": "account_disabled"})
		return
	}
	s.limiter.success(ip)
	s.issueMobileToken(w, r, u, in.mobileDeviceIn, "SSO")
}
