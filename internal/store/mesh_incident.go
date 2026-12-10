package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"encoding/json"

	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/kadirsungurlu/bekci/internal/mesh"
)

// IncidentMesh kontrol noktaları arası bağlantı sorunu (Main kararı). monitor_id
// ve server_id boştur; data mesh.Report JSON'udur (son yorum). Yalnız yöneticiler
// görür (kısıtlı kullanıcı süzgecinde yer almaz).
const IncidentMesh = "mesh"

// EventMeshChange açık mesh olayında yorum değişti (message: yeni neden, data: rapor).
const EventMeshChange = "mesh_change"

// EventMeshFallback ajan Main'e ulaşamazken yedek kanaldan bildirdi (446;
// message: ajan adı, data: {"probe_id", "channels"}).
const EventMeshFallback = "mesh_fallback"

// MeshIncidentAt t anını kapsayan mesh olayı: açık olay ya da [başlangıç-g,
// çözülme+g] aralığı t'yi içeren kapanmış olay (en yenisi). Yoksa 0.
func (s *Store) MeshIncidentAt(ctx context.Context, t, g int64) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT id FROM incidents WHERE kind = ? AND
		(resolved_at IS NULL OR (started_at <= ? AND resolved_at >= ?)) ORDER BY id DESC LIMIT 1`,
		IncidentMesh, t+g, t-g).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// RecordMeshFallbackIncident Main'in görmediği (kapalıyken yaşanan) kesinti için
// kapanmış mesh olayı yazar: started anında açılış, yedek bildirim kayıtları,
// resolved anında çözülme. Bildirim gönderilmez (ajan zaten bildirdi).
func (s *Store) RecordMeshFallbackIncident(ctx context.Context, started, resolved int64, cause, data string, evs ...IncidentEvent) (int64, error) {
	resolved = max(resolved, started)
	var id int64
	err := s.tx(ctx, func(tx *Tx) error {
		var err error
		id, err = insertID(ctx, tx, "INSERT INTO incidents (kind, started_at, resolved_at, cause, data) VALUES (?, ?, ?, ?, ?)",
			IncidentMesh, started, resolved, cause, data)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO incident_events (incident_id, time, kind, location, message, data) VALUES (?, ?, ?, '', ?, ?)",
			id, started, EventDown, cause, data); err != nil {
			return err
		}
		for _, ev := range evs {
			if _, err := tx.ExecContext(ctx,
				"INSERT INTO incident_events (incident_id, time, kind, location, message, data) VALUES (?, ?, ?, '', ?, ?)",
				id, ev.Time, ev.Kind, ev.Message, string(ev.Data)); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx,
			"INSERT INTO incident_events (incident_id, time, kind, location, message, data) VALUES (?, ?, ?, '', '', ?)",
			id, resolved, EventUp, `{"downtime":`+strconv.FormatInt(resolved-started, 10)+`}`)
		return err
	})
	return id, err
}

// OpenMeshIncident açık mesh olayı yoksa açar, varsa yorumunu günceller
// (işlem geçmişine "mesh_change"). Olayın kimliğini ve yeni açılıp açılmadığını döner.
func (s *Store) OpenMeshIncident(ctx context.Context, now int64, cause, data string) (int64, bool, error) {
	var id int64
	opened := false
	err := s.tx(ctx, func(tx *Tx) error {
		err := tx.QueryRowContext(ctx, "SELECT id FROM incidents WHERE kind = ? AND resolved_at IS NULL ORDER BY id DESC LIMIT 1",
			IncidentMesh).Scan(&id)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if id > 0 {
			if _, err := tx.ExecContext(ctx, "UPDATE incidents SET cause = ?, data = ? WHERE id = ?", cause, data, id); err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx,
				"INSERT INTO incident_events (incident_id, time, kind, location, message, data) VALUES (?, ?, ?, '', ?, ?)",
				id, now, EventMeshChange, cause, data)
			return err
		}
		id, err = insertID(ctx, tx, "INSERT INTO incidents (kind, started_at, cause, data) VALUES (?, ?, ?, ?)",
			IncidentMesh, now, cause, data)
		if err != nil {
			return err
		}
		opened = true
		_, err = tx.ExecContext(ctx,
			"INSERT INTO incident_events (incident_id, time, kind, location, message, data) VALUES (?, ?, ?, '', ?, ?)",
			id, now, EventDown, cause, data)
		return err
	})
	return id, opened, err
}

// OpenMeshIncidentData açık mesh olayının kimliği ve verisi (yoksa 0, "").
func (s *Store) OpenMeshIncidentData(ctx context.Context) (int64, string, error) {
	var id int64
	var data string
	err := s.db.QueryRowContext(ctx, "SELECT id, data FROM incidents WHERE kind = ? AND resolved_at IS NULL ORDER BY id DESC LIMIT 1",
		IncidentMesh).Scan(&id, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", nil
	}
	return id, data, err
}

// ResolveMeshIncident açık mesh olayını kapatır; kimliğini ve başlangıcını döner (yoksa 0, 0).
func (s *Store) ResolveMeshIncident(ctx context.Context, now int64) (int64, int64, error) {
	var id, started int64
	err := s.tx(ctx, func(tx *Tx) error {
		err := tx.QueryRowContext(ctx, "SELECT id, started_at FROM incidents WHERE kind = ? AND resolved_at IS NULL ORDER BY id DESC LIMIT 1",
			IncidentMesh).Scan(&id, &started)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE incidents SET resolved_at = ? WHERE kind = ? AND resolved_at IS NULL", now, IncidentMesh); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx,
			"INSERT INTO incident_events (incident_id, time, kind, location, message, data) VALUES (?, ?, ?, '', '', ?)",
			id, now, EventUp, `{"downtime":`+strconv.FormatInt(max(0, now-started), 10)+`}`)
		return err
	})
	return id, started, err
}

// MeshIncidentCause mesh olayının nedeni dilde (data: mesh.Report JSON):
// "Kontrol noktası bağlantı sorunu: <ilk yorum>".
func MeshIncidentCause(lang, data string) string {
	var r mesh.Report
	if json.Unmarshal([]byte(data), &r) != nil || r.Verdict.Healthy() {
		return i18n.T(lang, "mesh.title")
	}
	return i18n.T(lang, "mesh.cause", mesh.FindingText(lang, r.Verdict.Findings[0], r.Names))
}
