package check

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Glances 5: /api/4 ve /api/3 yok, uyarılar /api/5/alert/incidents zarfında.
func TestGlancesV5(t *testing.T) {
	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/5/alert/incidents":
			io.WriteString(w, body)
		case "/api/5/system":
			io.WriteString(w, `{"hostname":"ana"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			io.WriteString(w, `{"detail":"Not Found"}`)
		}
	}))
	defer srv.Close()
	const list = `{"is_initializing":false,"incidents":[
		{"plugin":"mem","key":null,"field":"percent","level":"critical","end":null,"ongoing":true},
		{"plugin":"fs","key":"/","field":"percent","level":"warning","end":null,"ongoing":true},
		{"plugin":"load","key":null,"field":"min15","level":"critical","end":"2026-12-24T01:00:00Z","ongoing":false}]}`
	for _, c := range []struct {
		body, types string
		warnDown    bool
		up          bool
		want        string
	}{
		{list, "", false, false, "Glances 1 kritik uyarı: mem (percent)"},
		{list, "MEM", false, false, "mem (percent)"},
		{list, "FS*", false, true, "Glances (ana): kritik uyarı yok, 1 uyarı: fs (/ percent)"},
		{list, "fs", true, false, "Glances 1 uyarı: fs (/ percent)"},
		{list, "load", true, true, "Glances (ana): süren uyarı yok"},
		{`{"is_initializing":false,"incidents":[]}`, "", false, true, "Glances (ana): süren uyarı yok"},
		{`{"is_initializing":true,"incidents":[]}`, "", false, true, "yeni başladı"},
		{`{"detail":"x"}`, "", false, false, "okunamadı"},
	} {
		body = c.body
		gercekDene(t, "glances", map[string]any{"url": srv.URL, "types": c.types, "warn_down": c.warnDown}, c.up, c.want)
	}
}

// Genel duraklatma izleme listesinde görünmez; title boşken sayfa başlığı kullanılır.
func TestChangedetectionGenelDuraklatma(t *testing.T) {
	info, code := `{"all_paused":true}`, http.StatusOK
	watches := `{"a":{"title":null,"page_title":"Baslik","url":"http://x","last_error":"404","paused":false}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "k" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.URL.Path == "/api/v1/systeminfo" {
			w.WriteHeader(code)
			io.WriteString(w, info)
			return
		}
		io.WriteString(w, watches)
	}))
	defer srv.Close()
	cfg := map[string]any{"url": srv.URL, "api_key": "k", "max_errors": 1}
	gercekDene(t, "changedetection", cfg, false, "genel ayardan duraklatılmış")
	info = `{"all_paused":false}`
	gercekDene(t, "changedetection", cfg, true, "Baslik (404)")
	info, code = `{"message":"yok"}`, http.StatusNotFound
	gercekDene(t, "changedetection", cfg, true, "Baslik (404)")
}
