package api

import (
	"net/http"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// PUT /api/notifications/{id}/active {active: bool}: kanalı aç/kapat (mobil
// "Daha fazla" ekranı, MOBIL-TASARIM-2 P7). Yalnız active değişir; gizli
// yapılandırma değerleri istemciye gitmez ve geri yazılmaz.
func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("PUT /api/notifications/{id}/active", s.editor(s.setNotificationActive))
	})
}

func (s *Server) setNotificationActive(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Active *bool `json:"active"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Active == nil {
		writeError(w, http.StatusBadRequest, "active alanı gerekli")
		return
	}
	n, err := s.store.GetNotification(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if n.Active != *in.Active {
		if err := s.store.SetNotificationActive(r.Context(), id, *in.Active, s.now().Unix()); err != nil {
			s.dbError(w, err)
			return
		}
		action := "notification.disable"
		if *in.Active {
			action = "notification.enable"
		}
		s.audit(r, store.User{}, action, "notification", n.ID, n.Name, n.Type)
		n, _ = s.store.GetNotification(r.Context(), id)
	}
	writeJSON(w, http.StatusOK, masked(n))
}
