package store

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
)

// InventoryPorts sunucunun son envanterindeki dinleyen portlar (proto/port,
// yinelenenler tek) ve envanterin toplanma zamanı; envanter hiç gelmediyse
// collectedAt 0 döner (port_listen kuralı, ÜRÜN-145).
func (s *Store) InventoryPorts(ctx context.Context, serverID int64) (collectedAt int64, ports map[string]bool, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT collected_at FROM inv_state WHERE server_id = ?", serverID).Scan(&collectedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil, nil
	}
	if err != nil {
		return 0, nil, err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT DISTINCT proto, port FROM inv_ports WHERE server_id = ?", serverID)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	ports = map[string]bool{}
	for rows.Next() {
		var proto string
		var port int
		if err := rows.Scan(&proto, &port); err != nil {
			return 0, nil, err
		}
		ports[PortKey(proto, port)] = true
	}
	return collectedAt, ports, rows.Err()
}

// PortKey "443/tcp" biçiminde port anahtarı.
func PortKey(proto string, port int) string {
	return strconv.Itoa(port) + "/" + proto
}
