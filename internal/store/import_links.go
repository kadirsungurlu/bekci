package store

import (
	"context"
	"fmt"
	"strings"
)

// Değiştir modunda silinen kayıtlara bağlı olup yedek dosyasında yer almayan
// satırlar (SAĞLAM-DEP4). Satırlar silmeden önce bütün sütunlarıyla okunur,
// yeni kayıtlar oluşunca üst kimlik çevrilerek aynen geri yazılır. Karşılığı
// dosyada olmayan üst kayıtların satırları silinmiş kalır.
//
// monitors, status_pages, tags ya da notifications'a bağlı YENİ TABLO açan iş
// tabloyu buraya ya da import_links_test.go'daki gerekçeli listeye ekler; test
// ikisinde de olmayan tabloyu reddeder.

type replaceLink struct {
	Table  string
	Column string // üst kaydın kimliğini tutan sütun
	Parent string // monitors | status_pages | tags
	Where  string // saklanacak satırlar (boş: hepsi)
}

var replaceLinks = []replaceLink{
	{Table: "page_webhooks", Column: "page_id", Parent: "status_pages"},
	// Gönderilmiş bakım hatırlatmaları: silinirse aynı hatırlatma ikinci kez gider.
	{Table: "maint_notices", Column: "page_id", Parent: "status_pages"},
	{Table: "maintenance_tags", Column: "tag_id", Parent: "tags"},
	{Table: "incoming_tokens", Column: "monitor_id", Parent: "monitors"},
	{Table: "monitor_sla", Column: "monitor_id", Parent: "monitors"},
	// Bitiş tarihi başına gönderilmiş uyarılar: silinirse aynı uyarı yinelenir.
	{Table: "cert_notices", Column: "monitor_id", Parent: "monitors"},
	{Table: "domain_notices", Column: "monitor_id", Parent: "monitors"},
	// Monitöre ait olaylar monitörle birlikte silinir; elle açılanlar kalır.
	{Table: "incident_monitors", Column: "monitor_id", Parent: "monitors",
		Where: "incident_id IN (SELECT id FROM incidents WHERE monitor_id IS NULL)"},
}

type linkRows struct {
	link replaceLink
	cols []string
	key  int // Column'un cols içindeki yeri
	rows [][]any
}

type linkSnapshot struct {
	parents map[string]map[int64]string // üst tablo -> eski kimlik -> anahtar
	links   []linkRows
}

// linkParentKeys üst kayıtların kimlikten bağımsız anahtarları. Monitör adı
// benzersiz değildir: aynı tür ve addakiler kimlik sırasıyla numaralanır (dışa
// aktarma da aynı adlıları kimlik sırasıyla yazar).
func linkParentKeys(ctx context.Context, tx *Tx, parent string) (map[int64]string, error) {
	var query string
	switch parent {
	case "monitors":
		query = "SELECT id, type, name FROM monitors ORDER BY id"
	case "status_pages":
		query = "SELECT id, '', slug FROM status_pages ORDER BY id"
	case "tags":
		query = "SELECT id, '', name FROM tags ORDER BY id"
	default:
		return nil, fmt.Errorf("bilinmeyen üst tablo: %s", parent)
	}
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out, seen := map[int64]string{}, map[string]int{}
	for rows.Next() {
		var id int64
		var typ, name string
		if err := rows.Scan(&id, &typ, &name); err != nil {
			return nil, err
		}
		k := typ + "\x00" + name
		out[id] = fmt.Sprintf("%s\x00%d", k, seen[k])
		seen[k]++
	}
	return out, rows.Err()
}

func snapshotLinks(ctx context.Context, tx *Tx) (*linkSnapshot, error) {
	ls := &linkSnapshot{parents: map[string]map[int64]string{}}
	for _, l := range replaceLinks {
		if ls.parents[l.Parent] == nil {
			keys, err := linkParentKeys(ctx, tx, l.Parent)
			if err != nil {
				return nil, err
			}
			ls.parents[l.Parent] = keys
		}
		lr, err := readLinkRows(ctx, tx, l)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", l.Table, err)
		}
		ls.links = append(ls.links, lr)
	}
	return ls, nil
}

func readLinkRows(ctx context.Context, tx *Tx, l replaceLink) (linkRows, error) {
	lr := linkRows{link: l, key: -1}
	query := "SELECT * FROM " + l.Table
	if l.Where != "" {
		query += " WHERE " + l.Where
	}
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return lr, err
	}
	defer rows.Close()
	if lr.cols, err = rows.Columns(); err != nil {
		return lr, err
	}
	for i, c := range lr.cols {
		if c == l.Column {
			lr.key = i
		}
	}
	if lr.key < 0 {
		return lr, fmt.Errorf("%s sütunu yok", l.Column)
	}
	for rows.Next() {
		vals, dest := make([]any, len(lr.cols)), make([]any, len(lr.cols))
		for i := range vals {
			dest[i] = &vals[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return lr, err
		}
		lr.rows = append(lr.rows, vals)
	}
	return lr, rows.Err()
}

// restore satırları yeni üst kimliklerle geri yazar. Dosyadan gelmiş satıra
// (ör. SLA hedefi) dokunulmaz.
func (ls *linkSnapshot) restore(ctx context.Context, tx *Tx) error {
	newIDs := map[string]map[string]int64{}
	for parent := range ls.parents {
		keys, err := linkParentKeys(ctx, tx, parent)
		if err != nil {
			return err
		}
		newIDs[parent] = make(map[string]int64, len(keys))
		for id, k := range keys {
			newIDs[parent][k] = id
		}
	}
	for _, lr := range ls.links {
		stmt := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) ON CONFLICT DO NOTHING", lr.link.Table,
			strings.Join(lr.cols, ", "), strings.TrimSuffix(strings.Repeat("?, ", len(lr.cols)), ", "))
		for _, vals := range lr.rows {
			old, ok := vals[lr.key].(int64)
			if !ok {
				return fmt.Errorf("%s.%s: beklenmeyen kimlik türü %T", lr.link.Table, lr.link.Column, vals[lr.key])
			}
			id, ok := newIDs[lr.link.Parent][ls.parents[lr.link.Parent][old]]
			if !ok {
				continue
			}
			vals[lr.key] = id
			if _, err := tx.ExecContext(ctx, stmt, vals...); err != nil {
				return fmt.Errorf("%s: %w", lr.link.Table, err)
			}
		}
	}
	return nil
}
