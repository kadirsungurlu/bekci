package api

import (
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/engine"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Elle izleyici (ÜRÜN-101): POST /api/monitors/{id}/manual {status, msg}.
func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("POST /api/monitors/{id}/manual", s.editor(s.setManualStatus))
	})
}

func (s *Server) setManualStatus(w http.ResponseWriter, r *http.Request) {
	m, ok := s.visibleMonitor(w, r)
	if !ok {
		return
	}
	if m.Type != check.TypeManual {
		writeError(w, http.StatusBadRequest, "Yalnız elle izleyicinin durumu elle belirlenir")
		return
	}
	var in struct {
		Status string `json:"status"`
		Msg    string `json:"msg"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	var up bool
	switch in.Status {
	case "up":
		up = true
	case "down":
	default:
		writeError(w, http.StatusBadRequest, "Durum up ya da down olmalı")
		return
	}
	msg := strings.TrimSpace(in.Msg)
	if utf8.RuneCountInString(msg) > check.ManualMsgMax {
		writeError(w, http.StatusBadRequest, "Açıklama en çok 500 karakter olabilir")
		return
	}
	if !m.Active {
		writeError(w, http.StatusConflict, "İzleyici durdurulmuş")
		return
	}
	if err := s.engine.Manual(r.Context(), m.ID, up, msg); err != nil {
		if errors.Is(err, engine.ErrManualNotRunning) {
			writeError(w, http.StatusConflict, "İzleyici durdurulmuş")
			return
		}
		s.dbError(w, err)
		return
	}
	s.audit(r, store.User{}, "monitor.manual", "monitor", m.ID, m.Name, in.Status)
	s.respondMonitor(w, r, m.ID, http.StatusOK)
}
