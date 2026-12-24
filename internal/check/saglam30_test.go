package check

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const directusYasak = `{"errors":[{"message":"You don't have permission to access this.","extensions":{"code":"FORBIDDEN"}}]}`

// Directus 12 sağlık ucunu belirteçsiz 403 ile kapatır; /server/info yoklanır.
func TestSaglam30Directus(t *testing.T) {
	infoCode, infoBody, healthBody := 200, `{"data":{"project":{"project_name":"Directus"}}}`, directusYasak
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/server/health" && r.Header.Get("Authorization") != "":
			w.WriteHeader(500)
			_, _ = w.Write([]byte(`{"errors":[{"message":"x","extensions":{"code":"INTERNAL_SERVER_ERROR"}}]}`))
		case r.URL.Path == "/server/health":
			w.WriteHeader(403)
			_, _ = w.Write([]byte(healthBody))
		case r.URL.Path == "/server/info":
			w.WriteHeader(infoCode)
			_, _ = w.Write([]byte(infoBody))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	bak := func(ek map[string]any, up bool, parca string) {
		t.Helper()
		cfg := map[string]any{"url": srv.URL}
		for k, v := range ek {
			cfg[k] = v
		}
		if r := check29(t, "directus", cfg); r.Up != up || !strings.Contains(r.Message, parca) {
			t.Errorf("%v: up=%v %q, beklenen %v %q", ek, r.Up, r.Message, up, parca)
		}
	}
	bak(nil, true, "belirteç gerekli")
	bak(map[string]any{"warn_down": true}, false, "belirteç istiyor")
	bak(map[string]any{"token": "abc"}, false, "veritabanına ulaşamıyor")
	infoCode = 500
	bak(nil, false, "veritabanına ulaşamıyor")
	infoCode, infoBody = 200, `{"data":{}}`
	bak(nil, false, "Directus değil")
	infoBody, healthBody = `{"data":{"project":{}}}`, "<html>403</html>"
	bak(nil, false, "403")
}

// Güvensiz kümede giriş 401 verir ama düğüm listesi açıktır; güvenli kümede
// 401 yanlış parola demektir. Boşaltılan düğüm iletide görünür.
func TestSaglam30Cockroach(t *testing.T) {
	guvenli := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/health"):
			_, _ = w.Write([]byte(`{}`))
		case strings.HasPrefix(r.URL.Path, "/api/v2/login"):
			w.WriteHeader(401)
		case strings.HasPrefix(r.URL.Path, "/api/v2/nodes"):
			if guvenli {
				w.WriteHeader(401)
				return
			}
			_, _ = w.Write([]byte(`{"nodes":[{"node_id":1,"liveness_status":3},{"node_id":2,"liveness_status":6}]}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	cfg := map[string]any{"url": srv.URL, "check_nodes": true, "username": "bekci", "password": "x"}
	if r := check29(t, "cockroach", cfg); !r.Up || !strings.Contains(r.Message, "1 düğüm boşaltılıyor") {
		t.Errorf("güvensiz: %v %q", r.Up, r.Message)
	}
	guvenli = true
	if r := check29(t, "cockroach", cfg); r.Up || !strings.Contains(r.Message, "parola") {
		t.Errorf("güvenli: %v %q", r.Up, r.Message)
	}
}

// Traccar 6 biçimi bozuk belirtece 400 döner.
func TestSaglam30TraccarBelirtec(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(400)
	}))
	defer srv.Close()
	if r := check29(t, "traccar", map[string]any{"url": srv.URL, "token": "kisa"}); r.Up || !strings.Contains(r.Message, "kimliği reddetti (HTTP 400)") {
		t.Errorf("%v %q", r.Up, r.Message)
	}
}
