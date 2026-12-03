package api

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Tehlikeli eylemlerde cihaz imzası (MOBIL-TASARIM-2 4.2, P9).
//
// Uygulama Secure Enclave içinde bir P-256 anahtarı tutar (Face ID ile açılır);
// açık anahtar girişte ya da POST /api/mobile/devices/current/key ile kaydedilir.
// Tehlikeli istek X-Bekci-Onay: v1.<unix>.<imza base64 DER> başlığını taşır;
// imzalanan metin confirmMessage. Yalnız mobil belirteçle gelen isteklerde
// aranır: web oturumu ve API anahtarı etkilenmez.

const (
	confirmHeader = "X-Bekci-Onay"
	confirmSkew   = 60  // saniye: istemci saati farkı
	confirmReplay = 120 // saniye: aynı imza bu süre içinde ikinci kez kabul edilmez
	confirmDetail = "Face ID ile onaylandı"
)

// confirmTable tehlikeli uçlar (tek yer). Koşullu olanlar (toplu silme, yönetimi
// açma, başka cihazı silme) dangerousMobile içinde gövde/kimlikle ayrılır.
// respond: müdahale düzeyinde de açık uçlar; anahtarı olmayan cihazda bunlar
// imzasız geçer (eski uygulama), yönetim düzeyindekiler 428 alır.
var confirmTable = []struct {
	re      *regexp.Regexp
	respond bool
}{
	{re: regexp.MustCompile(`^DELETE /api/monitors/[0-9]+$`)},
	{re: regexp.MustCompile(`^POST /api/monitors/bulk$`)}, // eylem delete ise
	{re: regexp.MustCompile(`^DELETE /api/maintenance/[0-9]+$`)},
	{re: regexp.MustCompile(`^DELETE /api/incidents/[0-9]+$`)},
	{re: regexp.MustCompile(`^DELETE /api/announcements/[0-9]+$`)},
	{re: regexp.MustCompile(`^DELETE /api/tags/[0-9]+$`)},
	{re: regexp.MustCompile(`^PUT /api/users/[0-9]+$`)},
	{re: regexp.MustCompile(`^POST /api/users/[0-9]+/2fa/reset$`)},
	{re: regexp.MustCompile(`^POST /api/probes/update-all$`)},
	{re: regexp.MustCompile(`^PUT /api/servers/[0-9]+/checks/[^/]+$`)},
	{re: regexp.MustCompile(`^POST /api/mobile/devices/current/manage$`), respond: true}, // açma yönü
	{re: regexp.MustCompile(`^DELETE /api/mobile/devices/[0-9]+$`), respond: true},       // başka cihaz
}

const confirmMaxBody = 1 << 20

// dangerousMobile isteğin onay gerektirip gerektirmediği. body tam gövde,
// ownDevice isteği yapan cihazın kimliği. respond: müdahale düzeyi ucu.
func dangerousMobile(method, path string, body []byte, ownDevice int64) (dangerous, respond bool) {
	key := method + " " + path
	for _, e := range confirmTable {
		if !e.re.MatchString(key) {
			continue
		}
		switch {
		case path == "/api/monitors/bulk":
			var in struct {
				Action string `json:"action"`
			}
			// Çözülemeyen gövde işleyicide 400 alır; yine de imza istenir.
			if json.Unmarshal(body, &in) == nil && in.Action != "delete" {
				return false, false
			}
		case path == "/api/mobile/devices/current/manage":
			var in struct {
				On bool `json:"on"`
			}
			if json.Unmarshal(body, &in) == nil && !in.On {
				return false, false
			}
		case strings.HasPrefix(path, "/api/mobile/devices/"):
			id, _ := strconv.ParseInt(strings.TrimPrefix(path, "/api/mobile/devices/"), 10, 64)
			if id == ownDevice {
				return false, false
			}
		}
		return true, e.respond
	}
	return false, false
}

// confirmMessage imzalanan metin.
func confirmMessage(method, uri string, unix int64, body []byte) []byte {
	sum := sha256.Sum256(body)
	return []byte("bekci-onay-v1\n" + method + "\n" + uri + "\n" + strconv.FormatInt(unix, 10) + "\n" + hex.EncodeToString(sum[:]))
}

// parseConfirmKey açık anahtarı çözer: SPKI (DER) base64; iOS'un ham X9.63
// biçimi (65 bayt, 04||X||Y) de kabul edilir. Yalnız P-256.
func parseConfirmKey(s string) (*ecdsa.PublicKey, bool) {
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil || len(raw) == 0 || len(raw) > 512 {
		return nil, false
	}
	if len(raw) == 65 && raw[0] == 4 {
		pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), raw)
		return pub, err == nil
	}
	k, err := x509.ParsePKIXPublicKey(raw)
	if err != nil {
		return nil, false
	}
	pub, ok := k.(*ecdsa.PublicKey)
	if !ok || pub.Curve != elliptic.P256() {
		return nil, false
	}
	return pub, true
}

func validConfirmKey(s string) bool { _, ok := parseConfirmKey(s); return ok }

// confirmSeen tekrar önbelleği: (cihaz, unix, imza) -> görülme anı.
type confirmSeen struct {
	mu   sync.Mutex
	seen map[string]int64
}

// once kayıt yoksa ekler ve true döner; varsa (tekrar) false.
func (c *confirmSeen) once(key string, now int64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.seen == nil {
		c.seen = map[string]int64{}
	}
	if len(c.seen) > 256 {
		for k, t := range c.seen {
			if now-t > confirmReplay {
				delete(c.seen, k)
			}
		}
	}
	if t, ok := c.seen[key]; ok && now-t <= confirmReplay {
		return false
	}
	c.seen[key] = now
	return true
}

var confirmCache confirmSeen

// mobileConfirm mobil belirteçle gelen tehlikeli isteğin imzasını denetler.
// ok=false ise 428 yazılmıştır. Gövde okunup isteğe geri konur; geçerli
// imzada u.Confirmed işaretlenir (işlem kaydı).
func (s *Server) mobileConfirm(w http.ResponseWriter, r *http.Request, u *store.User) (*http.Request, bool) {
	key := r.Method + " " + r.URL.Path
	match := false
	for _, e := range confirmTable {
		if e.re.MatchString(key) {
			match = true
			break
		}
	}
	if !match {
		return r, true
	}
	var body []byte
	if r.Body != nil {
		b, err := io.ReadAll(io.LimitReader(r.Body, confirmMaxBody+1))
		if err != nil || len(b) > confirmMaxBody {
			writeError(w, http.StatusRequestEntityTooLarge, "İstek gövdesi çok büyük")
			return r, false
		}
		body = b
		r.Body = io.NopCloser(bytes.NewReader(b))
	}
	d, err := s.store.MobileDeviceByKey(r.Context(), u.APIKeyID)
	if err != nil {
		s.dbError(w, err)
		return r, false
	}
	dangerous, respond := dangerousMobile(r.Method, r.URL.Path, body, d.ID)
	if !dangerous {
		return r, true
	}
	if d.ConfirmKey == "" {
		if respond {
			return r, true // anahtarsız eski uygulama: müdahale düzeyi ucu
		}
		confirmFail(w, "no_key", "Bu işlem için cihazın onay anahtarını kaydedin")
		return r, false
	}
	pub, ok := parseConfirmKey(d.ConfirmKey)
	if !ok {
		confirmFail(w, "no_key", "Bu işlem için cihazın onay anahtarını kaydedin")
		return r, false
	}
	v := r.Header.Get(confirmHeader)
	if v == "" {
		confirmFail(w, "missing", "Bu işlem cihazda onay ister")
		return r, false
	}
	parts := strings.SplitN(v, ".", 3)
	if len(parts) != 3 || parts[0] != "v1" {
		confirmFail(w, "invalid", "Onay imzası geçersiz")
		return r, false
	}
	unix, err := strconv.ParseInt(parts[1], 10, 64)
	sig, err2 := base64.StdEncoding.DecodeString(parts[2])
	if err != nil || err2 != nil || len(sig) == 0 || len(sig) > 128 {
		confirmFail(w, "invalid", "Onay imzası geçersiz")
		return r, false
	}
	now := s.now().Unix()
	if unix > now+confirmSkew || unix < now-confirmSkew {
		confirmFail(w, "expired", "Onay imzasının süresi geçmiş; cihaz saatini denetleyin")
		return r, false
	}
	hash := sha256.Sum256(confirmMessage(r.Method, r.URL.RequestURI(), unix, body))
	if !ecdsa.VerifyASN1(pub, hash[:], sig) {
		confirmFail(w, "invalid", "Onay imzası geçersiz")
		return r, false
	}
	if !confirmCache.once(strconv.FormatInt(d.ID, 10)+"."+parts[1]+"."+parts[2], now) {
		confirmFail(w, "replay", "Bu onay imzası zaten kullanıldı")
		return r, false
	}
	u.Confirmed = true
	return r, true
}

func confirmFail(w http.ResponseWriter, reason, msg string) {
	writeJSON(w, http.StatusPreconditionRequired, map[string]string{
		"error": msg, "code": "confirm_required", "reason": reason,
	})
}

// POST /api/mobile/devices/current/key {key, password}: isteği yapan cihazın
// onay anahtarını kaydeder ya da değiştirir (biyometri değişince). Parola zorunlu.
func (s *Server) mobileConfirmKey(w http.ResponseWriter, r *http.Request) {
	d, ok := s.currentMobileDevice(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "Bu uç yalnız mobil cihaz belirteciyle kullanılır")
		return
	}
	var in struct {
		Key      string `json:"key"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if _, ok := parseConfirmKey(in.Key); !ok {
		writeError(w, http.StatusBadRequest, "Onay anahtarı geçersiz")
		return
	}
	owner, err := s.store.UserByID(r.Context(), userFrom(r).ID)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if owner.PasswordHash == "" {
		writeError(w, http.StatusBadRequest, "Parolası olmayan hesapta onay anahtarı kaydedilemez")
		return
	}
	if !s.checkPassword(w, r, owner, in.Password) {
		return
	}
	now := s.now().Unix()
	if err := s.store.SetMobileConfirmKey(r.Context(), d.ID, in.Key, now); err != nil {
		s.dbError(w, err)
		return
	}
	detail := "anahtar kaydedildi"
	if d.ConfirmKey != "" {
		detail = "anahtar değişti"
	}
	s.audit(r, store.User{}, "mobile_device.key", "mobile_device", d.ID, d.Name, detail)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "confirm_key_at": now})
}
