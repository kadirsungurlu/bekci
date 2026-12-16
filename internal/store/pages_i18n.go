package store

import "encoding/json"

// 80: durum sayfası çok dilli içerik (ÜRÜN-49). Sayfanın kendi dili (Lang)
// title/description/footer alanlarındadır; burada yalnız DİĞER dillerin
// metinleri durur. Ziyaretçi diline göre seçim istemcide (PublicStatus).
func init() {
	RegisterMigration(80, `ALTER TABLE status_pages ADD COLUMN translations TEXT NOT NULL DEFAULT ''`)
}

// PageText bir dildeki sayfa metinleri; boş alan = sayfanın kendi dilindeki
// metin kullanılır.
type PageText struct {
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	Footer      string `json:"footer,omitempty"`
}

// Empty metinlerin hepsi boş mu.
func (t PageText) Empty() bool { return t.Title == "" && t.Description == "" && t.Footer == "" }

func encodeTranslations(m map[string]PageText) string {
	out := map[string]PageText{}
	for k, v := range m {
		if !v.Empty() {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return ""
	}
	b, _ := json.Marshal(out)
	return string(b)
}

func decodeTranslations(s string) map[string]PageText {
	m := map[string]PageText{}
	if s != "" {
		_ = json.Unmarshal([]byte(s), &m)
	}
	return m
}
