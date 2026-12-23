package api

import (
	"net/http"

	"github.com/kadirsungurlu/bekci/internal/check"
)

// GET /api/monitor-types: kayıtlı izleyici türleri ve deneysel işareti
// (SAĞLAM-3; tek kaynak check.Experimental).
func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("GET /api/monitor-types", s.auth(s.monitorTypes))
	})
}

type monitorTypeView struct {
	Type         string `json:"type"`
	Experimental bool   `json:"experimental"`
}

func (s *Server) monitorTypes(w http.ResponseWriter, r *http.Request) {
	out := []monitorTypeView{}
	for _, k := range check.Types() {
		out = append(out, monitorTypeView{Type: k, Experimental: check.Experimental(k)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"types": out, "experimental": check.ExperimentalTypes()})
}
