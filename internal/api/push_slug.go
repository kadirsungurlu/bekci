package api

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"
	"sync"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// ÜRÜN-34: push sinyalini monitör adıyla gönderme (Healthchecks.io "ping key +
// slug" karşılığı). Panelde tek bir push anahtarı vardır (yönetici üretir,
// DB'de yalnız SHA-256 özeti); adres:
//
//	/api/push/k/{anahtar}/{slug}[/{start|fail|0-255}][?create=1]
//
// slug push monitörünün adından türetilir (pushSlug). Eşleşme yoksa 404;
// ?create=1 ile aynı adla push monitörü (aralık 1 gün, tolerans 1 sa,
// varsayılan kanallar) oluşturulur ve sinyal ona işlenir. Aynı slug'a
// birden çok monitör denk gelirse 409 (adı değiştirin ya da belirteç
// adresini kullanın).

const (
	pushKeySetting = "push_ping_key"
	// pushAutoMax otomatik oluşturmanın üst sınırı (toplam push monitörü):
	// sızan anahtarla sınırsız monitör açılmasın.
	pushAutoMax = 1000
)

// pushCreateMu aynı slug için eşzamanlı create=1 isteklerinin iki monitör
// açmasını önler (arama + oluşturma tek kilit altında).
var pushCreateMu sync.Mutex

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.HandleFunc("GET /api/push/k/{key}/{slug}", s.pushBySlug)
		mux.HandleFunc("POST /api/push/k/{key}/{slug}", s.pushBySlug)
		mux.HandleFunc("GET /api/push/k/{key}/{slug}/{op}", s.pushBySlug)
		mux.HandleFunc("POST /api/push/k/{key}/{slug}/{op}", s.pushBySlug)
		mux.Handle("GET /api/settings/push-key", s.admin(s.pushKeyState))
		mux.Handle("POST /api/settings/push-key", s.admin(s.pushKeyRotate))
		mux.Handle("DELETE /api/settings/push-key", s.admin(s.pushKeyDelete))
	})
}

// pushSlug adı adres parçasına çevirir: küçük harf, Türkçe harfler ASCII,
// harf/rakam dışı her dizi tek '-', baş/son '-' yok, en çok 64 karakter.
func pushSlug(name string) string {
	name = strings.NewReplacer("İ", "i", "I", "i", "ı", "i", "Ş", "s", "ş", "s", "Ğ", "g", "ğ", "g",
		"Ü", "u", "ü", "u", "Ö", "o", "ö", "o", "Ç", "c", "ç", "c").Replace(name)
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
			if b.Len() >= 64 {
				break
			}
			continue
		}
		dash = true
	}
	return b.String()
}

func (s *Server) pushBySlug(w http.ResponseWriter, r *http.Request) {
	if !s.pushRateOK(w, r) {
		return
	}
	notFound := func() {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "push monitörü bulunamadı"})
	}
	stored, _, err := s.store.GetSetting(r.Context(), pushKeySetting)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "sunucu hatası"})
		return
	}
	if stored == "" || subtle.ConstantTimeCompare([]byte(hashToken(r.PathValue("key"))), []byte(stored)) != 1 {
		notFound() // anahtar yok ya da yanlış: var olan slug'ları sızdırmamak için aynı yanıt
		return
	}
	slug := r.PathValue("slug")
	if slug == "" || pushSlug(slug) != slug {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "slug yalnız küçük harf, rakam ve '-' içerebilir (en çok 64)"})
		return
	}
	create := r.URL.Query().Get("create") == "1"
	if create {
		pushCreateMu.Lock()
		defer pushCreateMu.Unlock()
	}
	ms, err := s.store.ListMonitors(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "sunucu hatası"})
		return
	}
	var found []store.Monitor
	pushCount := 0
	for _, m := range ms {
		if m.Type != check.TypePush {
			continue
		}
		pushCount++
		if pushSlug(m.Name) == slug {
			found = append(found, m)
		}
	}
	switch {
	case len(found) > 1:
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": "bu ada birden çok push monitörü denk geliyor; adlarını ayırın"})
		return
	case len(found) == 1:
		s.pushSignal(w, r, found[0].PushToken, r.PathValue("op"))
		return
	case !create:
		notFound()
		return
	case pushCount >= pushAutoMax:
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "otomatik oluşturma sınırı doldu"})
		return
	}
	m, err := s.createPushBySlug(r, slug)
	if err != nil {
		s.log.Error("push monitörü oluşturulamadı", "slug", slug, "hata", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "sunucu hatası"})
		return
	}
	s.pushSignal(w, r, m.PushToken, r.PathValue("op"))
}

func (s *Server) createPushBySlug(r *http.Request, slug string) (store.Monitor, error) {
	in := monitorInput{Name: slug, Type: check.TypePush, Interval: store.MaxIntervalSec, Timeout: 5,
		Config: json.RawMessage(`{"grace_sec":3600}`)}
	m, err := in.toMonitor(false)
	if err != nil {
		return m, err
	}
	ids, err := s.store.DefaultNotificationIDs(r.Context())
	if err != nil {
		return m, err
	}
	m.PushToken = randomToken(24)
	if err := s.store.CreateMonitor(r.Context(), &m, ids); err != nil {
		return m, err
	}
	if err := s.engine.Reload(r.Context(), m.ID); err != nil {
		s.log.Error("monitör başlatılamadı", "monitor", m.Name, "hata", err)
	}
	s.audit(r, store.User{}, "monitor.create", "monitor", m.ID, m.Name, "push anahtarıyla otomatik")
	return m, nil
}

// pushKeyState: GET /api/settings/push-key -> {"set": bool}. Düz anahtar
// yalnız üretildiği POST yanıtında görünür.
func (s *Server) pushKeyState(w http.ResponseWriter, r *http.Request) {
	v, _, err := s.store.GetSetting(r.Context(), pushKeySetting)
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"set": v != ""})
}

// pushKeyRotate: POST /api/settings/push-key yeni anahtar üretir; eskisi
// hemen geçersiz olur.
func (s *Server) pushKeyRotate(w http.ResponseWriter, r *http.Request) {
	key := "bkp_" + randomToken(24)
	if err := s.store.SetSettings(r.Context(), map[string]string{pushKeySetting: hashToken(key)}); err != nil {
		s.dbError(w, err)
		return
	}
	s.audit(r, store.User{}, "settings.push_key", "settings", 0, "push anahtarı", "yenilendi")
	writeJSON(w, http.StatusOK, map[string]any{"set": true, "key": key})
}

// pushKeyDelete: DELETE /api/settings/push-key adla push'u kapatır.
func (s *Server) pushKeyDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.store.SetSettings(r.Context(), map[string]string{pushKeySetting: ""}); err != nil {
		s.dbError(w, err)
		return
	}
	s.audit(r, store.User{}, "settings.push_key", "settings", 0, "push anahtarı", "silindi")
	writeJSON(w, http.StatusOK, map[string]any{"set": false})
}
