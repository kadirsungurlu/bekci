package store

import "encoding/json"

// 81: duyuruların diğer dil karşılığı (ÜRÜN-49c). Duyurunun kendi metni
// title/body alanlarındadır; burada yalnız diğer dillerin metinleri durur.
func init() {
	RegisterMigration(81, `ALTER TABLE announcements ADD COLUMN translations TEXT NOT NULL DEFAULT ''`)
}

// AnnouncementText bir dildeki duyuru metni; boş alan = duyurunun kendi
// metni kullanılır.
type AnnouncementText struct {
	Title string `json:"title,omitempty"`
	Body  string `json:"body,omitempty"`
}

// Empty metinlerin hepsi boş mu.
func (t AnnouncementText) Empty() bool { return t.Title == "" && t.Body == "" }

func encodeAnnTranslations(m map[string]AnnouncementText) string {
	out := map[string]AnnouncementText{}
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

func decodeAnnTranslations(s string) map[string]AnnouncementText {
	m := map[string]AnnouncementText{}
	if s != "" {
		_ = json.Unmarshal([]byte(s), &m)
	}
	return m
}
