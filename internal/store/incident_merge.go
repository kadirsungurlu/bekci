package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
)

// 91: olay birleştirme (ÜRÜN-72, docs/TASARIM-OLAY-BIRLESTIRME-72.md).
//
// incidents.parent_id doluysa olay başka bir olayın altına elle bağlanmıştır
// (ebeveyn). Tek düzey: ebeveynin ebeveyni olmaz, çocuk çocuk edinemez; elle
// olay (manual) ebeveyn olabilir ama çocuk olamaz. Olaylar kendi zamanını,
// nedenini ve geçmişini korur; birleştirme geri alınabilir (ayır).
//
// Onay ve susturma ebeveynden açık çocuklara yayılır (AckIncident ve
// diğerleri aynı işlemde çocukları da günceller); birleştirme anında
// ebeveyn onaylı/susturulmuşsa bu durum açık çocuklara kopyalanır. Böylece
// hatırlatma ve eskalasyon (Incident.Muted, IncidentMuted) ek kural
// gerektirmeden çocuklarda da durur. Birleştirme bildirim göndermez.
func init() {
	RegisterMigration(91, `
ALTER TABLE incidents ADD COLUMN parent_id BIGINT REFERENCES incidents(id) ON DELETE SET NULL;
CREATE INDEX incidents_parent_id ON incidents(parent_id);
`)
}

// İşlem geçmişi kayıtları (incident_events.kind).
const (
	EventMerged   = "merged"   // data: {user, parent} (çocukta) ya da {user, child} (ebeveynde)
	EventUnmerged = "unmerged" // data: aynı
)

// MaxMergeChildren tek istekte birleştirilebilecek en çok olay.
const MaxMergeChildren = 100

// MergeError birleştirme kuralı ihlali (API 400 döner).
type MergeError struct{ Msg string }

func (e *MergeError) Error() string { return e.Msg }

func mergeErr(msg string) error { return &MergeError{Msg: msg} }

type mergeRow struct {
	kind             string
	parent           sql.NullInt64
	resolved, acked  sql.NullInt64
	snoozed          sql.NullInt64
	ackedBy, ackNote string
}

func loadMergeRow(ctx context.Context, tx *Tx, id int64) (mergeRow, error) {
	var r mergeRow
	err := tx.QueryRowContext(ctx,
		"SELECT kind, parent_id, resolved_at, acked_at, acked_by, ack_note, snoozed_until FROM incidents WHERE id = ?", id).
		Scan(&r.kind, &r.parent, &r.resolved, &r.acked, &r.ackedBy, &r.ackNote, &r.snoozed)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

func hasChildrenTx(ctx context.Context, tx *Tx, id int64) (bool, error) {
	var n int
	err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM incidents WHERE parent_id = ?", id).Scan(&n)
	return n > 0, err
}

// MergeIncidents ids olaylarını parentID altına bağlar. Zaten bu ebeveyne
// bağlı olanlar atlanır; kural ihlalinde *MergeError, olay yoksa ErrNotFound
// döner ve hiçbir değişiklik yazılmaz. Dönen dizi gerçekten bağlananlardır.
func (s *Store) MergeIncidents(ctx context.Context, parentID int64, ids []int64, by string, now int64) ([]int64, error) {
	if len(ids) == 0 {
		return nil, mergeErr("Birleştirilecek olay seçilmedi")
	}
	if len(ids) > MaxMergeChildren {
		return nil, mergeErr("Tek seferde en çok " + strconv.Itoa(MaxMergeChildren) + " olay birleştirilebilir")
	}
	var done []int64
	err := s.tx(ctx, func(tx *Tx) error {
		done = done[:0]
		p, err := loadMergeRow(ctx, tx, parentID)
		if err != nil {
			return err
		}
		if p.parent.Valid {
			return mergeErr("Ebeveyn olay başka bir olaya bağlı; önce ayırın")
		}
		seen := map[int64]bool{}
		for _, id := range ids {
			if seen[id] {
				continue
			}
			seen[id] = true
			if id == parentID {
				return mergeErr("Olay kendisiyle birleştirilemez")
			}
			c, err := loadMergeRow(ctx, tx, id)
			if err != nil {
				return err
			}
			if c.kind == IncidentManual {
				return mergeErr("Elle açılan olay başka bir olaya bağlanamaz")
			}
			if c.parent.Valid {
				if c.parent.Int64 == parentID {
					continue
				}
				return mergeErr("Olay #" + strconv.FormatInt(id, 10) + " başka bir olaya bağlı; önce ayırın")
			}
			if kids, err := hasChildrenTx(ctx, tx, id); err != nil {
				return err
			} else if kids {
				return mergeErr("Olay #" + strconv.FormatInt(id, 10) + " başka olayların ebeveyni; önce onları ayırın")
			}
			if _, err := tx.ExecContext(ctx, "UPDATE incidents SET parent_id = ? WHERE id = ?", parentID, id); err != nil {
				return err
			}
			// Ebeveyn onaylı/susturulmuşsa açık çocuk da öyle olur (bildirim sessizliği).
			if !c.resolved.Valid && !p.resolved.Valid {
				if p.acked.Valid && !c.acked.Valid {
					if _, err := tx.ExecContext(ctx, "UPDATE incidents SET acked_at = ?, acked_by = ?, ack_note = ? WHERE id = ?",
						now, p.ackedBy, p.ackNote, id); err != nil {
						return err
					}
				}
				if p.snoozed.Valid && p.snoozed.Int64 > now && (!c.snoozed.Valid || c.snoozed.Int64 < p.snoozed.Int64) {
					if _, err := tx.ExecContext(ctx, "UPDATE incidents SET snoozed_until = ? WHERE id = ?", p.snoozed.Int64, id); err != nil {
						return err
					}
				}
			}
			if err := addEventTx(ctx, tx, id, IncidentEvent{Time: now, Kind: EventMerged, Message: "Olay başka bir olaya bağlandı",
				Data: EventData(map[string]any{"user": by, "parent": parentID})}); err != nil {
				return err
			}
			if err := addEventTx(ctx, tx, parentID, IncidentEvent{Time: now, Kind: EventMerged, Message: "Olay bu olaya bağlandı",
				Data: EventData(map[string]any{"user": by, "child": id})}); err != nil {
				return err
			}
			done = append(done, id)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return done, nil
}

// UnmergeIncident çocuk olayı ebeveyninden ayırır; onay/susturma olduğu gibi
// kalır. Bağlı değilse *MergeError döner. Dönen değer eski ebeveyndir.
func (s *Store) UnmergeIncident(ctx context.Context, id int64, by string, now int64) (int64, error) {
	var parent int64
	err := s.tx(ctx, func(tx *Tx) error {
		c, err := loadMergeRow(ctx, tx, id)
		if err != nil {
			return err
		}
		if !c.parent.Valid {
			return mergeErr("Olay başka bir olaya bağlı değil")
		}
		parent = c.parent.Int64
		if _, err := tx.ExecContext(ctx, "UPDATE incidents SET parent_id = NULL WHERE id = ?", id); err != nil {
			return err
		}
		if err := addEventTx(ctx, tx, id, IncidentEvent{Time: now, Kind: EventUnmerged, Message: "Olay bağlı olduğu olaydan ayrıldı",
			Data: EventData(map[string]any{"user": by, "parent": parent})}); err != nil {
			return err
		}
		return addEventTx(ctx, tx, parent, IncidentEvent{Time: now, Kind: EventUnmerged, Message: "Bağlı olay ayrıldı",
			Data: EventData(map[string]any{"user": by, "child": id})})
	})
	return parent, err
}

// IncidentChildren ebeveyne bağlı olaylar (yeniden eskiye).
func (s *Store) IncidentChildren(ctx context.Context, parentID int64) ([]Incident, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+incidentCols+incidentFrom+` WHERE i.parent_id = ? ORDER BY i.id DESC`, parentID)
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

// openChildrenTx ebeveynin açık çocukları (onay/susturma yayılımı için).
func openChildrenTx(ctx context.Context, tx *Tx, parentID int64) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id FROM incidents WHERE parent_id = ? AND resolved_at IS NULL ORDER BY id", parentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
