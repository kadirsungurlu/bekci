package api

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/engine"
	"github.com/kadirsungurlu/bekci/internal/incoming"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Gelen uyarı ucu (ÜRÜN-19, docs/GELEN-UYARI-TASARIM.md D8-D11):
// Alertmanager/Grafana webhook'u. Belirteç adreste ya da Authorization: Bearer.
// CSRF muaf (server.go csrf), günlükte belirteç gizlenir (maskLogPath).

const (
	incomingPerMinIP      = 120     // D9: IP başına dakikalık istek
	incomingPerMinMonitor = 600     // D9: monitör başına dakikalık istek
	incomingMaxBody       = 1 << 20 // D9: 1 MiB
)

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.HandleFunc("POST /api/incoming/{token}", s.incoming)
		mux.HandleFunc("POST /api/incoming", s.incoming)
	})
}

func incomingFail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"ok": false, "error": msg})
}

func (s *Server) incoming(w http.ResponseWriter, r *http.Request) {
	if ok, retry := s.incomingRL.allow(clientIP(r), s.now()); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		incomingFail(w, http.StatusTooManyRequests, "çok fazla istek; biraz sonra tekrar deneyin")
		return
	}
	token := r.PathValue("token")
	if token == "" {
		if h := r.Header.Get("Authorization"); len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
			token = strings.TrimSpace(h[7:])
		}
	}
	notFound := func() { incomingFail(w, http.StatusNotFound, "gelen uyarı adresi bulunamadı") }
	if token == "" {
		notFound()
		return
	}
	id, err := s.store.ResolveIncomingToken(r.Context(), token, s.now().Unix())
	if errors.Is(err, store.ErrNotFound) {
		notFound()
		return
	} else if err != nil {
		incomingFail(w, http.StatusServiceUnavailable, "veritabanı kullanılamıyor")
		return
	}
	m, err := s.store.GetMonitor(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) || (err == nil && m.Type != check.TypeIncoming) {
		notFound()
		return
	} else if err != nil {
		incomingFail(w, http.StatusServiceUnavailable, "veritabanı kullanılamıyor")
		return
	}
	cfg := check.IncomingConfigOf(m.Config)
	if !cfg.Allowed(clientIP(r)) {
		notFound() // D9: izinli IP dışı belirteç yokmuş gibi
		return
	}
	if ok, retry := s.incomingMonRL.allow(strconv.FormatInt(id, 10), s.now()); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		incomingFail(w, http.StatusTooManyRequests, "bu monitör için çok fazla istek")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, incomingMaxBody))
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			incomingFail(w, http.StatusRequestEntityTooLarge, "gövde 1 MiB sınırını aşıyor")
			return
		}
		incomingFail(w, http.StatusBadRequest, "gövde okunamadı")
		return
	}
	p, err := incoming.Parse(body)
	if err != nil {
		incomingFail(w, http.StatusBadRequest, err.Error())
		return
	}
	if !m.Active { // D10: duraklatılmış monitör isteği yok sayar, gönderen yeniden denemesin
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "ignored": len(p.Alerts), "paused": true})
		return
	}
	res, err := s.engine.Incoming(r.Context(), id, p)
	if errors.Is(err, engine.ErrPushPaused) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "ignored": len(p.Alerts), "paused": true})
		return
	} else if err != nil {
		incomingFail(w, http.StatusServiceUnavailable, "uyarı işlenemedi; yeniden deneyin")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "opened": res.Opened, "resolved": res.Resolved, "updated": res.Updated, "ignored": res.Ignored})
}
