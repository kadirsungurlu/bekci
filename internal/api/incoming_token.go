package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Gelen uyarı belirteç yönetimi (ÜRÜN-19d, D8/D14): durum ve oluştur/yenile.
// Düz belirteç yalnız POST yanıtında bir kez döner; DB'de özet tutulur.
func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("GET /api/monitors/{id}/incoming-token", s.editor(s.incomingTokenState))
		mux.Handle("POST /api/monitors/{id}/incoming-token", s.editor(s.rotateIncomingToken))
		mux.Handle("GET /api/monitors/{id}/incoming-alerts", s.auth(s.openIncomingAlerts))
	})
}

type incomingTokenView struct {
	Exists     bool   `json:"exists"`
	CreatedAt  int64  `json:"created_at,omitempty"`
	LastUsedAt int64  `json:"last_used_at,omitempty"`
	Token      string `json:"token,omitempty"`
}

func (s *Server) incomingMonitor(w http.ResponseWriter, r *http.Request) (store.Monitor, bool) {
	m, ok := s.visibleMonitor(w, r)
	if ok && m.Type != check.TypeIncoming {
		writeError(w, http.StatusBadRequest, "Yalnızca gelen uyarı monitörünün belirteci vardır")
		return m, false
	}
	return m, ok
}

// incomingTokenState: GET /api/monitors/{id}/incoming-token.
func (s *Server) incomingTokenState(w http.ResponseWriter, r *http.Request) {
	m, ok := s.incomingMonitor(w, r)
	if !ok {
		return
	}
	in, err := s.store.IncomingToken(r.Context(), m.ID)
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, incomingTokenView{})
		return
	}
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, incomingTokenView{Exists: true, CreatedAt: in.CreatedAt, LastUsedAt: in.LastUsedAt})
}

// rotateIncomingToken: POST /api/monitors/{id}/incoming-token. Yeni belirteç
// üretilir, eskisi hemen geçersiz olur (yanlış belirteç 404).
func (s *Server) rotateIncomingToken(w http.ResponseWriter, r *http.Request) {
	m, ok := s.incomingMonitor(w, r)
	if !ok {
		return
	}
	now := time.Now().Unix()
	tok, err := s.store.RotateIncomingToken(r.Context(), m.ID, now)
	if err != nil {
		s.dbError(w, err)
		return
	}
	s.audit(r, store.User{}, "monitor.incoming_token", "monitor", m.ID, m.Name, "")
	writeJSON(w, http.StatusOK, incomingTokenView{Exists: true, CreatedAt: now, Token: tok})
}

// openIncomingAlerts: GET /api/monitors/{id}/incoming-alerts (ÜRÜN-19d-2).
// Monitörü gören herkes açık uyarıları görür (en çok 1000, D9 kotası).
func (s *Server) openIncomingAlerts(w http.ResponseWriter, r *http.Request) {
	m, ok := s.incomingMonitor(w, r)
	if !ok {
		return
	}
	list, err := s.store.OpenIncomingAlerts(r.Context(), m.ID)
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}
