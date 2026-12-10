package api

// OpenAPI belgesi: internal/apidocs/openapi.yaml gömülüdür ve GET /api/openapi.json ile
// JSON olarak sunulur (kimlik gerekmez; belge gizli bilgi içermez). YAML → JSON
// dönüşümü ilk istekte bir kez yapılır.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"

	"github.com/kadirsungurlu/bekci/internal/apidocs"
	"gopkg.in/yaml.v3"
)

var openAPIJSON = sync.OnceValues(func() ([]byte, error) { return openAPIDoc(apidocs.OpenAPI, apidocs.Ekler()) })

// openAPIDoc ana belgeye ek parçaları (apidocs.Ekle) katar ve JSON üretir:
// tags sona eklenir, paths ve components.<tür> altındaki adlar ana belgede
// yoksa eklenir (çakışmada ana belge kazanır).
func openAPIDoc(ana []byte, ekler [][]byte) ([]byte, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(ana, &doc); err != nil {
		return nil, fmt.Errorf("openapi.yaml okunamadı: %w", err)
	}
	for i, e := range ekler {
		var ek map[string]any
		if err := yaml.Unmarshal(e, &ek); err != nil {
			return nil, fmt.Errorf("openapi eki %d okunamadı: %w", i, err)
		}
		if t, ok := ek["tags"].([]any); ok {
			old, _ := doc["tags"].([]any)
			doc["tags"] = append(old, t...)
		}
		mergeMissing(doc, "paths", ek["paths"])
		if c, ok := ek["components"].(map[string]any); ok {
			comps, _ := doc["components"].(map[string]any)
			if comps == nil {
				comps = map[string]any{}
				doc["components"] = comps
			}
			for kind, v := range c {
				mergeMissing(comps, kind, v)
			}
		}
	}
	return json.Marshal(normalizeYAML(any(doc)))
}

// mergeMissing dst[key] eşlemine src eşlemindeki, dst'de olmayan anahtarları ekler.
func mergeMissing(dst map[string]any, key string, src any) {
	m, ok := src.(map[string]any)
	if !ok {
		return
	}
	cur, _ := dst[key].(map[string]any)
	if cur == nil {
		cur = map[string]any{}
		dst[key] = cur
	}
	for k, v := range m {
		if _, exists := cur[k]; !exists {
			cur[k] = v
		}
	}
}

// yamlToJSON YAML belgesini JSON'a çevirir (anahtarlar dize olmalı).
func yamlToJSON(src []byte) ([]byte, error) {
	var doc any
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return nil, fmt.Errorf("openapi.yaml okunamadı: %w", err)
	}
	return json.Marshal(normalizeYAML(doc))
}

// normalizeYAML yaml.v3'ün map[string]any çıktısındaki iç içe map'leri JSON
// için güvenli hale getirir (anahtarı dize olmayan map varsa dizeye çevirir).
func normalizeYAML(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			x[k] = normalizeYAML(val)
		}
		return x
	case map[any]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[fmt.Sprint(k)] = normalizeYAML(val)
		}
		return out
	case []any:
		for i := range x {
			x[i] = normalizeYAML(x[i])
		}
		return x
	}
	return v
}

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.HandleFunc("GET /api/openapi.json", s.openAPI)
	})
}

func (s *Server) openAPI(w http.ResponseWriter, r *http.Request) {
	b, err := openAPIJSON()
	if err != nil {
		s.log.Error("OpenAPI belgesi üretilemedi", "hata", err)
		writeError(w, http.StatusInternalServerError, "Sunucu hatası")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Write(b)
}
