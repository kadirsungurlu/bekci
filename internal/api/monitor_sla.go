package api

import (
	"fmt"
	"math"
	"net/http"
	"strconv"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// İzleyici başına SLA hedefi ve hata bütçesi (ÜRÜN-48, ücretsiz).
// Karar: hedef + bütçe göstergesi ücretsiz; çok monitörlü dönem raporu, CSV/PDF
// ve zamanlanmış gönderim Pro SLA raporunda kalır.
//
// PUT /api/monitors/{id}/sla {"target":99.9,"window_days":30} (editör+);
// target 0 hedefi kaldırır. Okuma GET /api/monitors/{id} yanıtındaki "sla" alanı.

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("PUT /api/monitors/{id}/sla", s.editor(s.putMonitorSLA))
	})
}

// slaView hata bütçesi göstergesi. Bütçe yüzde tanımlıdır:
// kalan = 1 - (100 - uptime) / (100 - hedef); süreler pencere uzunluğuna göre.
type slaView struct {
	Target     float64  `json:"target"`
	WindowDays int      `json:"window_days"`
	Uptime     *float64 `json:"uptime"`      // veri yoksa null
	Checks     int64    `json:"checks"`      // penceredeki denetim sayısı
	Down       int64    `json:"down"`        // başarısız denetim
	AllowedMin float64  `json:"allowed_min"` // pencerede izin verilen kesinti (dk)
	UsedMin    *float64 `json:"used_min"`    // harcanan (dk), veri yoksa null
	LeftPct    *float64 `json:"left_pct"`    // kalan bütçe yüzdesi (eksi olabilir)
	State      string   `json:"state"`       // ok | low | exhausted | nodata
}

func computeSLA(target float64, days int, up, down int64) slaView {
	v := slaView{Target: target, WindowDays: days, Checks: up + down, Down: down, State: "nodata"}
	v.AllowedMin = math.Round((100-target)/100*float64(days)*1440*10) / 10
	if up+down == 0 {
		return v
	}
	pct := 100 * float64(up) / float64(up+down)
	left := 100 * (1 - (100-pct)/(100-target))
	used := (100 - pct) / 100 * float64(days) * 1440
	left = math.Round(left*10) / 10
	used = math.Round(used*10) / 10
	v.Uptime, v.LeftPct, v.UsedMin = &pct, &left, &used
	switch {
	case left <= 0:
		v.State = "exhausted"
	case left < 25:
		v.State = "low"
	default:
		v.State = "ok"
	}
	return v
}

// monitorSLA monitörün hedefi varsa göstergeyi döner; yoksa nil.
func (s *Server) monitorSLA(r *http.Request, id int64) (*slaView, error) {
	h, err := s.store.MonitorSLA(r.Context(), id)
	if err != nil || h == nil {
		return nil, err
	}
	up, down, err := s.store.MonitorUpDown(r.Context(), id, s.now().Unix()-int64(h.WindowDays)*86400)
	if err != nil {
		return nil, err
	}
	v := computeSLA(h.Target, h.WindowDays, up, down)
	return &v, nil
}

func (s *Server) putMonitorSLA(w http.ResponseWriter, r *http.Request) {
	m, ok := s.visibleMonitor(w, r)
	if !ok {
		return
	}
	var in struct {
		Target     float64 `json:"target"`
		WindowDays int     `json:"window_days"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.WindowDays == 0 {
		in.WindowDays = 30
	}
	if in.Target != 0 && (math.IsNaN(in.Target) || in.Target < store.SLAMinTarget || in.Target > store.SLAMaxTarget) {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("SLA hedefi %%%g ile %%%g arasında olmalı", store.SLAMinTarget, store.SLAMaxTarget))
		return
	}
	if !store.SLAWindowOK(in.WindowDays) {
		writeError(w, http.StatusBadRequest, "Pencere 7, 30 ya da 90 gün olmalı")
		return
	}
	if err := s.store.SetMonitorSLA(r.Context(), m.ID, in.Target, in.WindowDays, s.now().Unix()); err != nil {
		s.dbError(w, err)
		return
	}
	detail := "kaldırıldı"
	if in.Target != 0 {
		detail = "%" + strconv.FormatFloat(in.Target, 'f', -1, 64) + " / " + strconv.Itoa(in.WindowDays) + " gün"
	}
	s.audit(r, store.User{}, "monitor.sla", "monitor", m.ID, m.Name, detail)
	v, err := s.monitorSLA(r, m.ID)
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sla": v})
}
