package api

import (
	"net/http"
	"time"
)

// Olay istatistikleri (ÜRÜN-89): olay listesiyle aynı süzgeç ve görünürlük.
// Tarih verilmezse son 30 gün (başlangıcı bu pencerede olan olaylar).
func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("GET /api/incidents/stats", s.auth(s.incidentStats))
	})
}

const incidentStatsDefaultDays = 30

func (s *Server) incidentStats(w http.ResponseWriter, r *http.Request) {
	f, _, bad := incidentFilterOf(r)
	if bad != "" {
		writeError(w, http.StatusBadRequest, bad)
		return
	}
	now := time.Now().Unix()
	if f.From == 0 && f.To == 0 {
		f.From = now - incidentStatsDefaultDays*86400
	}
	st, err := s.store.IncidentStats(r.Context(), f, now)
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stats": st, "from": f.From, "to": f.To})
}
