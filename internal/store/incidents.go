package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

// Incident olay satırı. Monitör olaylarında (monitor, partial) MonitorID,
// sunucu olaylarında (server_offline, server_alert) ServerID doludur.
type Incident struct {
	ID          int64           `json:"id"`
	Kind        string          `json:"kind"`
	MonitorID   int64           `json:"monitor_id"`
	MonitorName string          `json:"monitor_name"`
	ServerID    int64           `json:"server_id,omitempty"`
	ServerName  string          `json:"server_name,omitempty"`
	StartedAt   int64           `json:"started_at"`
	ResolvedAt  int64           `json:"resolved_at"` // 0: devam ediyor
	Cause       string          `json:"cause"`
	Data        json.RawMessage `json:"data,omitempty"` // türe özgü (bkz. incident_kinds.go)

	// Manuel olay ve güncellemeler (migration 25; bkz. incident_manual.go).
	// PageID/PageTitle manuel olayın durum sayfası; Title başlık; Severity
	// önem; State son güncellemenin aşaması (otomatik olayda güncelleme
	// yazılmışsa); CreatedBy açan kullanıcı.
	PageID    int64  `json:"page_id,omitempty"`
	PageTitle string `json:"page_title,omitempty"`
	Title     string `json:"title,omitempty"`
	Severity  string `json:"severity,omitempty"`
	State     string `json:"state,omitempty"`
	CreatedBy string `json:"created_by,omitempty"`

	// Onay ve susturma (migration 29; bkz. incident_ack.go). AckedAt 0 =
	// onaysız; SnoozedUntil 0 = susturulmamış (geçmişse süresi dolmuş).
	AckedAt      int64  `json:"acked_at"`
	AckedBy      string `json:"acked_by,omitempty"`
	AckNote      string `json:"ack_note,omitempty"`
	SnoozedUntil int64  `json:"snoozed_until"`

	// ParentID olay elle başka bir olaya bağlıysa ebeveyn (migration 91,
	// incident_merge.go); 0 = bağlı değil.
	ParentID int64 `json:"parent_id,omitempty"`
	// ChildCount yalnız katlanmış listede (IncidentFilter.Fold): süzgece uyan
	// bağlı olay sayısı.
	ChildCount int `json:"child_count,omitempty"`
}

// incidentCols olay listesi sütunları (incidents i, monitors m, probes p, status_pages sp).
const incidentCols = `i.id, i.kind, COALESCE(i.monitor_id, 0), COALESCE(m.name, ''), COALESCE(i.server_id, 0),
	COALESCE(p.name, ''), i.started_at, i.resolved_at, i.cause, i.data,
	COALESCE(i.page_id, 0), COALESCE(sp.title, ''), i.title, i.severity, i.state, i.created_by,
	i.acked_at, i.acked_by, i.ack_note, i.snoozed_until, COALESCE(i.parent_id, 0)`

const incidentFrom = ` FROM incidents i LEFT JOIN monitors m ON m.id = i.monitor_id
	LEFT JOIN probes p ON p.id = i.server_id LEFT JOIN status_pages sp ON sp.id = i.page_id`

type rowScanner interface{ Scan(...any) error }

func scanIncident(r rowScanner) (Incident, error) {
	var in Incident
	var resolved, acked, snoozed sql.NullInt64
	var data string
	err := r.Scan(&in.ID, &in.Kind, &in.MonitorID, &in.MonitorName, &in.ServerID, &in.ServerName,
		&in.StartedAt, &resolved, &in.Cause, &data,
		&in.PageID, &in.PageTitle, &in.Title, &in.Severity, &in.State, &in.CreatedBy,
		&acked, &in.AckedBy, &in.AckNote, &snoozed, &in.ParentID)
	in.ResolvedAt, in.AckedAt, in.SnoozedUntil = resolved.Int64, acked.Int64, snoozed.Int64
	if data != "" {
		in.Data = json.RawMessage(data)
	}
	return in, err
}

func (s *Store) OpenIncident(ctx context.Context, monitorID, t int64, cause string) error {
	// Açık bir olay zaten varsa (ör. yeniden başlatma sonrası) yenisi açılmaz.
	_, err := s.startKindIncident(ctx, IncidentMonitor, monitorID, t, cause, nil)
	return err
}

// ResolveIncident monitörün açık olayını kapatır ve başlangıç zamanını döner
// (açık olay yoksa 0). Kısmi kesinti olayına dokunmaz.
func (s *Store) ResolveIncident(ctx context.Context, monitorID, t int64) (int64, error) {
	_, started, err := s.resolveKindIncident(ctx, IncidentMonitor, monitorID, t)
	return started, err
}

// OpenIncidentStart monitörün açık olayının başlangıcı (yoksa 0).
func (s *Store) OpenIncidentStart(ctx context.Context, monitorID int64) (int64, error) {
	var started sql.NullInt64
	err := s.db.QueryRowContext(ctx,
		"SELECT MIN(started_at) FROM incidents WHERE monitor_id = ? AND kind = ? AND resolved_at IS NULL",
		monitorID, IncidentMonitor).Scan(&started)
	return started.Int64, err
}

// IncidentFilter: MonitorID 0 ise tüm monitörler; Before 0 ise en yeniden başlar.
//
// Görünürlük (müşteri kısıtı): MonitorIDs ve ServerIDs ikisi de nil ise tüm
// olaylar; biri nil değilse yalnızca listelenen monitörlerin ve sunucuların
// olayları (nil olan boş liste sayılır).
type IncidentFilter struct {
	MonitorID  int64
	ServerID   int64
	MonitorIDs []int64 // müşteri kısıtı: görebileceği monitörler
	ServerIDs  []int64 // müşteri kısıtı: görebileceği sunucular
	// ServerIncoming ServerID ile birlikte: sunucuya server_label ile
	// bağlanmış gelen uyarı olaylarını da getirir (görünürlüğü çağıran süzer).
	ServerIncoming bool
	NoMesh         bool // mesh (kontrol noktası ağı) olaylarını gizle: yönetici olmayanlar
	// ManualScoped: elle açılan olay yalnız etkilediği monitörlerden biri
	// MonitorIDs içindeyse görünür (kapsamlı kullanıcı; başka müşterinin
	// durum sayfası iletişimi sızmaz).
	ManualScoped bool
	Kind         string // süzgeç grubu: monitor | partial | server | degraded | manual ("" = hepsi)
	Before       int64  // sayfalama: bu id'den küçükler
	Since        int64
	Open         bool // yalnızca süren (çözülmemiş) olaylar
	Limit        int
	Offset       int // sayfa numaralı liste (Before ile birlikte kullanılmaz)
	// Süzgeçler (olay listesi): From/To başlangıç zamanı aralığı (unix; 0 = yok),
	// Query başlık, neden, monitör/sunucu adında (büyük/küçük harf duyarsız) arama.
	From, To int64
	Query    string
	// Fold: ana olayı da süzgece uyan bağlı olaylar listeye ve toplama girmez,
	// ana olayda ChildCount olarak sayılır (sayfa sınırında katlama, ÜRÜN-72d).
	Fold bool
}

// MaxIncidentOffset sayfalama ofsetinin üst sınırı (çok derin sayfa taraması olmasın).
const MaxIncidentOffset = 100000

func (s *Store) ListIncidents(ctx context.Context, f IncidentFilter) ([]Incident, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	where, args := incidentWhere(f)
	q := `SELECT ` + incidentCols + incidentFrom + where + " ORDER BY i.id DESC LIMIT ?"
	args = append(args, f.Limit)
	if f.Offset > 0 {
		q += " OFFSET ?"
		args = append(args, min(f.Offset, MaxIncidentOffset))
	}
	list, err := s.queryIncidents(ctx, q, args...)
	if err != nil || !f.Fold || len(list) == 0 {
		return list, err
	}
	return list, s.fillChildCounts(ctx, f, list)
}

// fillChildCounts katlanmış listedeki olayların süzgece uyan bağlı olay sayısı.
func (s *Store) fillChildCounts(ctx context.Context, f IncidentFilter, list []Incident) error {
	ids := make([]int64, len(list))
	at := make(map[int64]int, len(list))
	for k, in := range list {
		ids[k], at[in.ID] = in.ID, k
	}
	f.Fold, f.Before = false, 0
	where, args := incidentWhere(f)
	in, a := inClause(ids)
	rows, err := s.db.QueryContext(ctx, `SELECT i.parent_id, COUNT(*)`+incidentFrom+where+
		" AND i.parent_id IN ("+in+") GROUP BY i.parent_id", append(args, a...)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var pid int64
		var n int
		if err := rows.Scan(&pid, &n); err != nil {
			return err
		}
		if k, ok := at[pid]; ok {
			list[k].ChildCount = n
		}
	}
	return rows.Err()
}

// CountIncidents süzgece uyan olay sayısı (Before, Limit ve Offset yok sayılır).
func (s *Store) CountIncidents(ctx context.Context, f IncidentFilter) (int, error) {
	f.Before = 0
	where, args := incidentWhere(f)
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*)`+incidentFrom+where, args...).Scan(&n)
	return n, err
}

// incidentWhere süzgecin WHERE bölümü (incidentFrom'daki takma adlarla).
func incidentWhere(f IncidentFilter) (string, []any) {
	q := ` WHERE 1 = 1`
	var args []any
	if f.MonitorID > 0 {
		q += " AND i.monitor_id = ?"
		args = append(args, f.MonitorID)
	}
	if f.ServerID > 0 {
		if f.ServerIncoming {
			q += " AND (i.server_id = ? OR i.id IN (SELECT incident_id FROM incoming_alerts WHERE server_id = ? AND incident_id IS NOT NULL))"
			args = append(args, f.ServerID, f.ServerID)
		} else {
			q += " AND i.server_id = ?"
			args = append(args, f.ServerID)
		}
	}
	if f.NoMesh {
		q += " AND i.kind <> '" + IncidentMesh + "'"
	}
	if f.MonitorIDs != nil || f.ServerIDs != nil {
		// Manuel olaylar (durum sayfası iletişimi) herkese görünür.
		or := []string{}
		if !f.ManualScoped {
			or = append(or, "i.kind = '"+IncidentManual+"'")
		} else if len(f.MonitorIDs) > 0 {
			in, a := inClause(f.MonitorIDs)
			or = append(or, "(i.kind = '"+IncidentManual+"' AND EXISTS (SELECT 1 FROM incident_monitors im WHERE im.incident_id = i.id AND im.monitor_id IN ("+in+")))")
			args = append(args, a...)
		}
		if len(f.MonitorIDs) > 0 {
			in, a := inClause(f.MonitorIDs)
			or = append(or, "i.monitor_id IN ("+in+")")
			args = append(args, a...)
		}
		if len(f.ServerIDs) > 0 {
			in, a := inClause(f.ServerIDs)
			or = append(or, "i.server_id IN ("+in+")")
			args = append(args, a...)
		}
		if len(or) == 0 {
			or = append(or, "1 = 0")
		}
		q += " AND (" + strings.Join(or, " OR ") + ")"
	}
	if f.From > 0 {
		q += " AND i.started_at >= ?"
		args = append(args, f.From)
	}
	if f.To > 0 {
		q += " AND i.started_at <= ?"
		args = append(args, f.To)
	}
	if s := strings.TrimSpace(f.Query); s != "" {
		like := "%" + strings.ToLower(s) + "%"
		q += " AND (LOWER(i.cause) LIKE ? OR LOWER(i.title) LIKE ? OR LOWER(COALESCE(m.name, '')) LIKE ? OR LOWER(COALESCE(p.name, '')) LIKE ?)"
		args = append(args, like, like, like, like)
	}
	if kinds := kindsOf(f.Kind); kinds != nil {
		q += " AND i.kind IN (" + placeholders(len(kinds)) + ")"
		for _, k := range kinds {
			args = append(args, k)
		}
	}
	if f.Before > 0 {
		q += " AND i.id < ?"
		args = append(args, f.Before)
	}
	if f.Open {
		q += " AND i.resolved_at IS NULL"
	}
	if f.Since > 0 {
		q += " AND (i.started_at >= ? OR i.resolved_at IS NULL OR i.resolved_at >= ?)"
		args = append(args, f.Since, f.Since)
	}
	if f.Fold {
		// Ana olayı da süzgece uyan bağlı olay gizlenir; ana olay başka
		// süzgece takılıyorsa (ör. başka monitör, kapanmış) çocuk tek başına görünür.
		inner := f
		inner.Fold, inner.Before = false, 0
		w, a := incidentWhere(inner)
		q += " AND (i.parent_id IS NULL OR i.parent_id NOT IN (SELECT i.id" + incidentFrom + w + "))"
		args = append(args, a...)
	}
	return q, args
}

func (s *Store) queryIncidents(ctx context.Context, q string, args ...any) ([]Incident, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Incident{}
	for rows.Next() {
		in, err := scanIncident(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, in)
	}
	return out, rows.Err()
}

func placeholders(n int) string {
	b := make([]byte, 0, 2*n)
	for i := range n {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, '?')
	}
	return string(b)
}

// OpenIncidentCounts süren (çözülmemiş) olayların türe göre sayısı. monitorIDs
// ve serverIDs ikisi de nil ise tüm olaylar; biri nil değilse yalnızca listelenen
// monitörlerin ve sunucuların olayları (müşteri kısıtı; nil olan boş sayılır).
func (s *Store) OpenIncidentCounts(ctx context.Context, monitorIDs, serverIDs []int64) (map[string]int, error) {
	q := "SELECT kind, COUNT(*) FROM incidents WHERE resolved_at IS NULL"
	var args []any
	if monitorIDs != nil || serverIDs != nil {
		var or []string
		if len(monitorIDs) > 0 {
			in, a := inClause(monitorIDs)
			or = append(or, "monitor_id IN ("+in+")")
			args = append(args, a...)
		}
		if len(serverIDs) > 0 {
			in, a := inClause(serverIDs)
			or = append(or, "server_id IN ("+in+")")
			args = append(args, a...)
		}
		if len(or) == 0 {
			return map[string]int{}, nil
		}
		q += " AND (" + strings.Join(or, " OR ") + ")"
	}
	rows, err := s.db.QueryContext(ctx, q+" GROUP BY kind", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var kind string
		var n int
		if err := rows.Scan(&kind, &n); err != nil {
			return nil, err
		}
		out[kind] = n
	}
	return out, rows.Err()
}

// CountIncidentsSince since'den sonra başlayan monitör olayı (kesinti) sayısı;
// kısmi kesintiler ve sunucu olayları sayılmaz.
func (s *Store) CountIncidentsSince(ctx context.Context, since int64) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM incidents WHERE started_at >= ? AND kind = ?",
		since, IncidentMonitor).Scan(&n)
	return n, err
}
