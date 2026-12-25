package api

import (
	"errors"
	"net/http"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// maxDependsDepth üst monitör zincirinin en çok derinliği (döngü denetimi sınırı).
const maxDependsDepth = 20

// validateDependsOn üst monitör seçimini doğrular: var olmalı, kendisi
// olmamalı ve zincir döngü kurmamalı (A -> B -> A). id: düzenlenen monitör
// (yenide 0). Hata yanıtını yazar.
func (s *Server) validateDependsOn(w http.ResponseWriter, r *http.Request, id, parent int64) bool {
	if parent == 0 {
		return true
	}
	if parent == id {
		writeError(w, http.StatusBadRequest, "Monitör kendisine bağlı olamaz")
		return false
	}
	cur := parent
	for depth := 0; cur != 0; depth++ {
		m, err := s.store.GetMonitor(r.Context(), cur)
		if errors.Is(err, store.ErrNotFound) {
			if cur == parent {
				writeError(w, http.StatusBadRequest, "Seçilen üst monitör bulunamadı")
				return false
			}
			return true
		}
		if err != nil {
			s.dbError(w, err)
			return false
		}
		if depth >= maxDependsDepth || (id != 0 && m.DependsOn == id) {
			writeError(w, http.StatusBadRequest, "Üst monitör seçimi döngü oluşturuyor")
			return false
		}
		cur = m.DependsOn
	}
	return true
}

// checkDependsOn içe aktarılacak dosyadaki üst monitör bağlarını denetler:
// dosyada karşılığı olmayan ya da döngü kuran bağ uyarıyla atılır (monitör
// yine aktarılır). known: içe aktarmadan sonra karşılığı olan dosya kimlikleri.
// Zaten var olan monitörlerin bağı değişmediği için döngü yalnız yeniler
// arasında kurulabilir.
func (pl *importPlan) checkDependsOn(known map[int64]bool) {
	parents := map[int64]int64{} // kabul edilen bağlar (döngüsüz)
	for i := range pl.data.Monitors {
		im := &pl.data.Monitors[i]
		if im.DependsOn == 0 {
			continue
		}
		msg := ""
		if !known[im.DependsOn] {
			msg = "Üst monitör dosyada bulunamadı; bağımlılık atıldı"
		} else if im.FileID != 0 {
			for cur := im.DependsOn; cur != 0; cur = parents[cur] {
				if cur == im.FileID {
					msg = "Üst monitör bağı döngü oluşturuyor; bağımlılık atıldı"
					break
				}
			}
		}
		if msg != "" {
			im.DependsOn = 0
			it := &pl.sum.Items[pl.monitorItems[i]]
			it.Messages = append(it.Messages, msg)
			continue
		}
		if im.FileID != 0 {
			parents[im.FileID] = im.DependsOn
		}
	}
}
