package store

import (
	"context"
	"encoding/json"
	"strconv"
)

// ListView izleyici listesinde kullanıcının kaydettiği süzgeç görünümü
// (ÜRÜN-108). Kullanıcı başına settings tablosunda tek JSON satırı tutulur;
// migration gerekmez, kullanıcı silinince satır da silinir (DeleteUser).
type ListView struct {
	Name   string `json:"name"`
	Filter string `json:"filter"`
	Sort   string `json:"sort"`
	Tag    string `json:"tag"`
	Search string `json:"search"`
}

func listViewsKey(userID int64) string { return "list_views:" + strconv.FormatInt(userID, 10) }

// ListViews kullanıcının kayıtlı görünümleri (yoksa boş dizi).
func (s *Store) ListViews(ctx context.Context, userID int64) ([]ListView, error) {
	raw, ok, err := s.GetSetting(ctx, listViewsKey(userID))
	if err != nil || !ok {
		return []ListView{}, err
	}
	out := []ListView{}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []ListView{}, nil // bozuk kayıt: boş say, sonraki kayıt üzerine yazar
	}
	return out, nil
}

// SaveListViews görünüm listesini bütünüyle değiştirir (doğrulama api'de).
func (s *Store) SaveListViews(ctx context.Context, userID int64, views []ListView) error {
	if views == nil {
		views = []ListView{}
	}
	b, err := json.Marshal(views)
	if err != nil {
		return err
	}
	return s.SetSettings(ctx, map[string]string{listViewsKey(userID): string(b)})
}
