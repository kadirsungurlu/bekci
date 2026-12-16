package store

import (
	"context"
	"slices"
)

// 83: bakımı etiketle seçme (ÜRÜN-56). Pencere, seçili etiketlerden birini
// taşıyan izleyicileri de kapsar; üyelik bakım anında çözülür (sonradan
// etiketlenen izleyici de girer). Çözülen liste Maintenance.TagMonitorIDs'te
// salt okunurdur, elle seçilenler MonitorIDs'te kalır.
func init() {
	RegisterMigration(83, `
CREATE TABLE maintenance_tags (
	maintenance_id INTEGER NOT NULL REFERENCES maintenance(id) ON DELETE CASCADE,
	tag_id         INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
	PRIMARY KEY (maintenance_id, tag_id)
);
CREATE INDEX maintenance_tags_tag ON maintenance_tags(tag_id);
`)
}

// Targets pencerenin kapsadığı izleyiciler: elle seçilenler + etiketten
// gelenler (tekrarsız, sıralı). AllMonitors ayrıca bakılmalıdır.
func (m Maintenance) Targets() []int64 {
	if len(m.TagMonitorIDs) == 0 {
		return m.MonitorIDs
	}
	out := append(slices.Clone(m.MonitorIDs), m.TagMonitorIDs...)
	slices.Sort(out)
	return slices.Compact(out)
}

// fillMaintenanceTags pencerelerin etiketlerini ve etiketlerden çözülen
// izleyicileri doldurur.
func (s *Store) fillMaintenanceTags(ctx context.Context, ms []Maintenance) error {
	if len(ms) == 0 {
		return nil
	}
	idx := make(map[int64]int, len(ms))
	for i := range ms {
		idx[ms[i].ID] = i
	}
	rows, err := s.db.QueryContext(ctx, "SELECT maintenance_id, tag_id FROM maintenance_tags ORDER BY tag_id")
	if err != nil {
		return err
	}
	byTag := map[int64][]int{}
	for rows.Next() {
		var wid, tid int64
		if err := rows.Scan(&wid, &tid); err != nil {
			rows.Close()
			return err
		}
		if i, ok := idx[wid]; ok {
			ms[i].TagIDs = append(ms[i].TagIDs, tid)
			byTag[tid] = append(byTag[tid], i)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(byTag) == 0 {
		return err
	}
	links, err := s.db.QueryContext(ctx, `SELECT DISTINCT mt.tag_id, mt.monitor_id FROM monitor_tags mt
		JOIN maintenance_tags x ON x.tag_id = mt.tag_id ORDER BY mt.monitor_id`)
	if err != nil {
		return err
	}
	defer links.Close()
	for links.Next() {
		var tid, mid int64
		if err := links.Scan(&tid, &mid); err != nil {
			return err
		}
		for _, i := range byTag[tid] {
			if !slices.Contains(ms[i].TagMonitorIDs, mid) {
				ms[i].TagMonitorIDs = append(ms[i].TagMonitorIDs, mid)
			}
		}
	}
	if err := links.Err(); err != nil {
		return err
	}
	for i := range ms {
		slices.Sort(ms[i].TagMonitorIDs)
	}
	return nil
}

// HasTagMaintenance etiketle seçim yapan bir pencere var mı (motor, etiket
// üyeliği değişince dizini yenilemek için bakar).
func HasTagMaintenance(ms []Maintenance) bool {
	for _, m := range ms {
		if m.Active && len(m.TagIDs) > 0 {
			return true
		}
	}
	return false
}

func setMaintenanceTags(ctx context.Context, tx *Tx, id int64, ids []int64) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM maintenance_tags WHERE maintenance_id = ?", id); err != nil {
		return err
	}
	for _, tid := range ids {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO maintenance_tags (maintenance_id, tag_id) VALUES (?, ?) ON CONFLICT (maintenance_id, tag_id) DO NOTHING", id, tid); err != nil {
			return err
		}
	}
	return nil
}
