package store_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Değiştir modunda üst kaydıyla birlikte silinen her tablo ya geri yazılmalı
// (import_links.go) ya da burada gerekçesiyle yer almalı.
var replaceHandled = map[string]string{
	// Yedek dosyasından yeniden oluşturulur
	"monitors": "dosyada (depends_on, server)", "monitor_notifications": "dosyada", "monitor_tags": "dosyada",
	"status_page_monitors": "dosyada", "page_subscribers": "dosyada", "notification_tags": "dosyada",
	"announcements": "dosyada",
	// import_replace.go ada göre geri yazar
	"user_monitors": "ada göre", "user_tags": "ada göre", "monitor_locations": "ada göre",
	"monitor_location_settings": "ada göre", "probe_notifications": "ada göre", "maintenance_monitors": "ada göre",
	"incidents": "monitör olayları geçmiştir, silinir; elle açılanın sayfası adrese göre",
	// Kontrol ve gönderim geçmişi: yedeğe girmez, değiştir modu geçmişi sıfırlar
	"heartbeats": "geçmiş", "stats_hourly": "geçmiş", "stats_daily": "geçmiş", "push_outputs": "geçmiş",
	"notification_deliveries": "geçmiş", "channel_last_send": "geçmiş", "channel_send_hourly": "geçmiş",
	"incoming_alerts":    "açık uyarılar olaylarıyla birlikte silinir, kaynak yeniden gönderir",
	"notification_queue": "silinen olayların bekleyen bildirimleri",
	// Karşılaştırma tabanı: dosyadaki hedef farklı olabilir, ilk kontrolde yeniden oluşur
	"monitor_content": "taban", "monitor_cert_seen": "taban",
}

func TestReplaceCoversForeignKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "k.db")
	s, err := store.Open(path, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.QueryContext(context.Background(), `SELECT m.name, f."table", f."from" FROM sqlite_master m, pragma_foreign_key_list(m.name) f
		WHERE m.type = 'table' AND f."table" IN ('monitors', 'status_pages', 'tags', 'notifications') ORDER BY 1, 2`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	linked := store.ReplaceLinkTables()
	n := 0
	for rows.Next() {
		var table, parent, col string
		if err := rows.Scan(&table, &parent, &col); err != nil {
			t.Fatal(err)
		}
		n++
		if !linked[table] && replaceHandled[table] == "" {
			t.Errorf("%s.%s -> %s: değiştir modunda kaybolur; import_links.go'ya ya da gerekçeyle bu listeye ekleyin", table, col, parent)
		}
	}
	if err := rows.Err(); err != nil || n < 20 {
		t.Fatalf("yabancı anahtarlar okunamadı: %d %v", n, err)
	}
}
