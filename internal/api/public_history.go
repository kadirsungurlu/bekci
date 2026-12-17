package api

// Durum sayfası olay geçmişi arşivi (ÜRÜN-93):
//
//	GET /api/public/pages/{slug}/history?month=YYYY-MM
//
// Sayfanın olay penceresinden bağımsız olarak, başlangıcı o aya (sunucu saat
// dilimi) düşen monitör kesintileri ve elle açılan olaylar. Erişim kuralları
// ana sayfayla aynıdır (şifre / yalnız panel kullanıcıları); olaylar sayfada
// gizliyse 404.

import (
	"net/http"
	"strings"
	"time"
)

// publicHistoryLimit bir aydaki en çok olay sayısı.
const publicHistoryLimit = 500

type publicHistory struct {
	Month     string           `json:"month"`            // YYYY-MM
	Oldest    string           `json:"oldest,omitempty"` // en eski olayın ayı; olay yoksa boş
	Incidents []publicIncident `json:"incidents"`
	Truncated bool             `json:"truncated,omitempty"`
}

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.HandleFunc("GET /api/public/pages/{slug}/history", s.publicHistory)
	})
}

func (s *Server) publicHistory(w http.ResponseWriter, r *http.Request) {
	e, err := s.publicEntry(r.Context(), strings.ToLower(r.PathValue("slug")))
	if err != nil {
		s.dbError(w, err)
		return
	}
	if e == nil || !e.page.ShowIncidents {
		writeError(w, http.StatusNotFound, "Durum sayfası bulunamadı")
		return
	}
	p := e.page
	setResponseLang(w, p.Lang)
	if p.NoIndex {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	}
	if !s.pageAccess(r, p) {
		writeError(w, http.StatusUnauthorized, "Bu sayfa korumalı")
		return
	}
	loc := s.store.Location()
	now := s.now().In(loc)
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
	if m := r.URL.Query().Get("month"); m != "" {
		t, err := time.ParseInLocation("2006-01", m, loc)
		if err != nil || t.Year() < 2000 {
			writeError(w, http.StatusBadRequest, "Geçersiz ay (YYYY-MM)")
			return
		}
		if t.After(start) {
			t = start // gelecek ay: içinde olay olamaz, bu ay gösterilir
		}
		start = t
	}
	end := start.AddDate(0, 1, 0)
	ctx := r.Context()
	ids := p.MonitorIDs()
	incs, err := s.store.IncidentsStartedBetween(ctx, ids, start.Unix(), end.Unix(), publicHistoryLimit+1)
	if err != nil {
		s.dbError(w, err)
		return
	}
	manual, err := s.store.ManualIncidentsStartedBetween(ctx, p.ID, start.Unix(), end.Unix(), publicHistoryLimit+1)
	if err != nil {
		s.dbError(w, err)
		return
	}
	names, err := s.pageMonitorNames(ctx, p)
	if err != nil {
		s.dbError(w, err)
		return
	}
	list, err := s.buildPublicIncidents(ctx, incs, manual, names, publicHistoryLimit+1)
	if err != nil {
		s.dbError(w, err)
		return
	}
	out := publicHistory{Month: start.Format("2006-01"), Incidents: list}
	if len(list) > publicHistoryLimit {
		out.Incidents, out.Truncated = list[:publicHistoryLimit], true
	}
	oldest, err := s.store.OldestPageIncident(ctx, ids, p.ID)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if oldest > 0 {
		out.Oldest = time.Unix(oldest, 0).In(loc).Format("2006-01")
	}
	if p.Private() {
		w.Header().Set("Cache-Control", "private, no-store")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=60")
	}
	writeJSON(w, http.StatusOK, out)
}
