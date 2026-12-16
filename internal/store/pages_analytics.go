package store

import "encoding/json"

// 79: durum sayfası ziyaretçi analitiği (ÜRÜN-44). Doğrulama ve CSP
// api/pages_analytics.go; boş metin = kapalı.
func init() {
	RegisterMigration(79, `ALTER TABLE status_pages ADD COLUMN analytics TEXT NOT NULL DEFAULT ''`)
}

// PageAnalytics herkese açık durum sayfasına eklenen analitik betiği.
// Provider: plausible | umami | ga4; Site: Plausible alan adı, Umami web
// sitesi kimliği ya da GA4 ölçüm kimliği; Host: Plausible/Umami için
// kendi kurulumunun kökü (https://, yolsuz; boş = sağlayıcının bulutu).
type PageAnalytics struct {
	Provider string `json:"provider"`
	Site     string `json:"site"`
	Host     string `json:"host,omitempty"`
}

func encodeAnalytics(a *PageAnalytics) string {
	if a == nil || a.Provider == "" {
		return ""
	}
	b, _ := json.Marshal(a)
	return string(b)
}

func decodeAnalytics(s string) *PageAnalytics {
	if s == "" {
		return nil
	}
	var a PageAnalytics
	if json.Unmarshal([]byte(s), &a) != nil || a.Provider == "" {
		return nil
	}
	return &a
}
