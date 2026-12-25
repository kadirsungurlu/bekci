package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// 62: monitör bağımlılığı. depends_on üst monitör; üst monitör silinirse bağ
// düşer (alt monitör kalır). Bildirim bastırma engine/depends.go'da.
func init() {
	RegisterMigration(62, `
ALTER TABLE monitors ADD COLUMN depends_on BIGINT REFERENCES monitors(id) ON DELETE SET NULL;
CREATE INDEX monitors_depends_on ON monitors(depends_on);
`)
}

// EventDependency işlem geçmişi: üst monitör çalışmadığı için bildirim
// bastırıldı / bekletildi / sonradan gönderildi (data: parent_id, parent, state).
const EventDependency = "dependency"

// LastDependency olayın son bağımlılık kaydının durumu ve üst monitörün adı
// (kayıt yoksa boş).
func (s *Store) LastDependency(ctx context.Context, incidentID int64) (state, parent string, err error) {
	var data string
	err = s.db.QueryRowContext(ctx, `
		SELECT data FROM incident_events WHERE incident_id = ? AND kind = ?
		ORDER BY time DESC, id DESC LIMIT 1`, incidentID, EventDependency).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	var d struct {
		Parent string `json:"parent"`
		State  string `json:"state"`
	}
	if json.Unmarshal([]byte(data), &d) != nil {
		return "", "", nil
	}
	return d.State, d.Parent, nil
}
