package api

// CSV ile toplu monitör: GET /api/export/monitors.csv (yönetici) ve
// POST /api/import/csv[?dry_run=1] (yönetici; gövde ya da multipart "file").
// İçe aktarma ortak hattan geçer (planImport): doğrulama, yinelenen atlama,
// önizleme ve işlem kaydı JSON/Kuma/UptimeRobot ile aynıdır.

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"

	"github.com/kadirsungurlu/bekci/internal/backup"
	"github.com/kadirsungurlu/bekci/internal/store"
)

const maxCSVUploadBytes = 2 << 20

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("GET /api/export/monitors.csv", s.admin(s.exportMonitorsCSV))
		mux.Handle("POST /api/import/csv", s.admin(s.importCSV))
	})
}

func (s *Server) exportMonitorsCSV(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	monitors, err := s.store.ListMonitors(ctx)
	if err != nil {
		s.dbError(w, err)
		return
	}
	mtags, err := s.store.MonitorTags(ctx)
	if err != nil {
		s.dbError(w, err)
		return
	}
	rows := make([]backup.CSVRow, 0, len(monitors))
	for _, m := range monitors {
		row := backup.CSVRow{Name: m.Name, Type: m.Type, Description: m.Description, Config: m.Config,
			Interval: m.Interval, Timeout: m.Timeout, Active: m.Active}
		for _, t := range mtags[m.ID] {
			row.Tags = append(row.Tags, backup.MonitorTag{Name: t.Name, Value: t.Value})
		}
		rows = append(rows, row)
	}
	var buf bytes.Buffer
	if err := backup.WriteCSV(&buf, rows); err != nil {
		s.dbError(w, err)
		return
	}
	name := "bekci-monitorler-" + s.now().Format("20060102") + ".csv"
	s.audit(r, store.User{}, "backup.export", "backup", 0, name, fmt.Sprintf("CSV: %d monitör", len(rows)))
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="`+name+`"`)
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	w.Write(buf.Bytes())
}

func (s *Server) importCSV(w http.ResponseWriter, r *http.Request) {
	var buf bytes.Buffer
	if err := readUpload(r, maxCSVUploadBytes, &buf); err != nil {
		s.writeImportError(w, err, maxCSVUploadBytes>>20)
		return
	}
	res, err := backup.FromCSV(buf.Bytes())
	var ce *backup.ErrCSV
	if errors.As(err, &ce) {
		writeError(w, http.StatusBadRequest, ce.Error())
		return
	} else if err != nil {
		s.dbError(w, err)
		return
	}
	s.runImport(w, r, "csv", res, false)
}
