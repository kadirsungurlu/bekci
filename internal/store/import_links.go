package store

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// Değiştir modunda silinen kayıtlara bağlı olup yedek dosyasında yer almayan
// satırlar (SAĞLAM-DEP4). Satırlar silmeden önce bütün sütunlarıyla okunur,
// yeni kayıtlar oluşunca üst kimlik çevrilerek aynen geri yazılır. Karşılığı
// dosyada olmayan üst kayıtların satırları silinmiş kalır.
//
// monitors, status_pages, tags ya da notifications'a bağlı YENİ TABLO açan iş
// tabloyu buraya ya da import_links_test.go'daki gerekçeli listeye ekler; test
// ikisinde de olmayan tabloyu reddeder. Pro tabloları init'te
// registerReplaceLink ile eklenir.

type replaceLink struct {
	Table  string
	Column string // üst kaydın kimliğini tutan sütun
	Parent string // monitors | status_pages | tags | notifications
	Where  string // saklanacak satırlar (boş: hepsi)
	// Refs bu tabloya ON DELETE SET NULL ile bağlı sütunlar: satır silinince
	// boşalır, geri yazılınca yeniden bağlanır. İki tabloda da id sütunu olmalı.
	Refs []replaceRef
	// Remap satırın yabancı anahtar olmayan alanlarındaki (ör. kapsam sorgusu)
	// kimlikleri çevirir; geri yazmadan önce, üst kimliği çevrilmiş satırla çağrılır.
	Remap func(row map[string]any, newID replaceNewID) error
}

type replaceRef struct {
	Table, Column string
}

// replaceNewID silinen kaydın yeni kimliği; karşılığı dosyada yoksa false.
type replaceNewID func(parent string, old int64) (int64, bool)

var replaceParents = []string{"monitors", "status_pages", "tags", "notifications"}

// registerReplaceLink listeye tablo ekler (yalnız init'te).
func registerReplaceLink(l replaceLink) {
	replaceLinks = append(replaceLinks, l)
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

// replaceFix silinmeyen satırlarda yabancı anahtarsız tutulan kimlikleri (ör.
// JSON kanal listesi) geri yüklemenin sonunda çevirir.
type replaceFix func(ctx context.Context, tx *Tx, newID replaceNewID) error

var replaceFixes []replaceFix

// registerReplaceFix düzeltme ekler (yalnız init'te).
func registerReplaceFix(f replaceFix) { replaceFixes = append(replaceFixes, f) }

type linkRows struct {
	link replaceLink
	cols []string
	key  int // Column'un cols içindeki yeri
	rows [][]any
	refs []map[int64][]int64 // link.Refs sırasıyla: satır kimliği -> bağlı satırların kimlikleri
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
	case "notifications":
		query = "SELECT id, type, name FROM notifications ORDER BY id"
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
	for _, p := range replaceParents {
		keys, err := linkParentKeys(ctx, tx, p)
		if err != nil {
			return nil, err
		}
		ls.parents[p] = keys
	}
	for _, l := range replaceLinks {
		lr, err := readLinkRows(ctx, tx, l)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", l.Table, err)
		}
		for _, ref := range l.Refs {
			m, err := readLinkRefs(ctx, tx, ref)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", ref.Table, err)
			}
			lr.refs = append(lr.refs, m)
		}
		ls.links = append(ls.links, lr)
	}
	return ls, nil
}

func readLinkRefs(ctx context.Context, tx *Tx, ref replaceRef) (map[int64][]int64, error) {
	rows, err := tx.QueryContext(ctx, fmt.Sprintf("SELECT id, %s FROM %s WHERE %s IS NOT NULL", ref.Column, ref.Table, ref.Column))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]int64{}
	for rows.Next() {
		var id, target int64
		if err := rows.Scan(&id, &target); err != nil {
			return nil, err
		}
		out[target] = append(out[target], id)
	}
	return out, rows.Err()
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
	newID := func(parent string, old int64) (int64, bool) {
		key, ok := ls.parents[parent][old]
		if !ok {
			return 0, false
		}
		id, ok := newIDs[parent][key]
		return id, ok
	}
	for _, lr := range ls.links {
		stmt := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) ON CONFLICT DO NOTHING", lr.link.Table,
			strings.Join(lr.cols, ", "), strings.TrimSuffix(strings.Repeat("?, ", len(lr.cols)), ", "))
		for _, vals := range lr.rows {
			old, ok := vals[lr.key].(int64)
			if !ok {
				return fmt.Errorf("%s.%s: beklenmeyen kimlik türü %T", lr.link.Table, lr.link.Column, vals[lr.key])
			}
			id, ok := newID(lr.link.Parent, old)
			if !ok {
				continue
			}
			vals[lr.key] = id
			if err := lr.remap(vals, newID); err != nil {
				return fmt.Errorf("%s: %w", lr.link.Table, err)
			}
			if _, err := tx.ExecContext(ctx, stmt, vals...); err != nil {
				return fmt.Errorf("%s: %w", lr.link.Table, err)
			}
			if err := lr.relink(ctx, tx, vals); err != nil {
				return err
			}
		}
	}
	for _, fix := range replaceFixes {
		if err := fix(ctx, tx, newID); err != nil {
			return err
		}
	}
	return nil
}

func (lr *linkRows) remap(vals []any, newID replaceNewID) error {
	if lr.link.Remap == nil {
		return nil
	}
	row := make(map[string]any, len(lr.cols))
	for i, c := range lr.cols {
		row[c] = vals[i]
	}
	if err := lr.link.Remap(row, newID); err != nil {
		return err
	}
	for i, c := range lr.cols {
		vals[i] = row[c]
	}
	return nil
}

// relink silmeyle boşalan bağları (Refs) geri yazılan satıra yeniden kurar.
func (lr *linkRows) relink(ctx context.Context, tx *Tx, vals []any) error {
	if len(lr.refs) == 0 {
		return nil
	}
	i := slices.Index(lr.cols, "id")
	if i < 0 {
		return fmt.Errorf("%s: id sütunu yok", lr.link.Table)
	}
	rowID, ok := vals[i].(int64)
	if !ok {
		return fmt.Errorf("%s.id: beklenmeyen kimlik türü %T", lr.link.Table, vals[i])
	}
	for n, ref := range lr.link.Refs {
		stmt := fmt.Sprintf("UPDATE %s SET %s = ? WHERE id = ?", ref.Table, ref.Column)
		for _, id := range lr.refs[n][rowID] {
			if _, err := tx.ExecContext(ctx, stmt, rowID, id); err != nil {
				return fmt.Errorf("%s: %w", ref.Table, err)
			}
		}
	}
	return nil
}
