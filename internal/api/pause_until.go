package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Süreli duraklatma (ÜRÜN-31): POST /api/monitors/{id}/pause {"for_min":N}.
// Gövde yoksa ya da for_min 0 ise süresiz (eski istemciler, mobil, toplu işlem).
// Süre dolunca arka plan görevi monitörü yeniden başlatır ve işlem kaydı yazar.

const pauseSweepEvery = 30 * time.Second

func init() {
	backgroundTasks = append(backgroundTasks, func(s *Server, ctx context.Context, _ string) { s.pauseSweepLoop(ctx) })
}

// pauseForMin isteğe bağlı gövdeden süreyi (dakika) okur; geçersizse 400 yazar.
func pauseForMin(w http.ResponseWriter, r *http.Request) (int, bool) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 4096))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Geçersiz istek gövdesi: "+err.Error())
		return 0, false
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return 0, true
	}
	var body struct {
		ForMin int `json:"for_min"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "Geçersiz istek gövdesi: "+err.Error())
		return 0, false
	}
	if body.ForMin < 0 || body.ForMin > store.MaxPauseMin {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Süre 0 ile %d dakika arasında olmalı", store.MaxPauseMin))
		return 0, false
	}
	return body.ForMin, true
}

func (s *Server) pauseSweepLoop(ctx context.Context) {
	t := time.NewTicker(pauseSweepEvery)
	defer t.Stop()
	for {
		s.pauseSweep(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// pauseSweep süresi dolan monitörleri yeniden başlatır.
func (s *Server) pauseSweep(ctx context.Context, now time.Time) {
	list, err := s.store.ExpiredPauses(ctx, now.Unix())
	if err != nil {
		if ctx.Err() == nil {
			s.log.Error("süreli duraklatma taranamadı", "hata", err)
		}
		return
	}
	for _, m := range list {
		if err := s.store.SetMonitorActive(ctx, m.ID, true); err != nil {
			s.log.Error("süreli duraklatma bitirilemedi", "id", m.ID, "hata", err)
			continue
		}
		if err := s.engine.Reload(ctx, m.ID); err != nil {
			s.log.Error("monitör başlatılamadı", "id", m.ID, "hata", err)
		}
		if err := s.store.AddAudit(ctx, store.AuditEntry{
			Action: "monitor.resume", TargetType: "monitor", TargetID: m.ID, TargetName: m.Name,
			Detail: "süreli duraklatma bitti",
		}); err != nil {
			s.log.Error("işlem kaydı yazılamadı", "işlem", "monitor.resume", "hata", err)
		}
	}
	if len(list) > 0 {
		s.engine.JobsChanged()
	}
}
