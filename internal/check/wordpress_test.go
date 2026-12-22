package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestWordPressCheck(t *testing.T) {
	status := map[string]string{"background-updates": "good", "loopback-requests": "good", "https-status": "good", "dotorg-communication": "good", "authorization-header": "good"}
	labels := map[string]string{"loopback-requests": "Your site could not complete a loopback request", "https-status": "Your website does not use HTTPS"}
	pretty := true
	h := func(w http.ResponseWriter, r *http.Request) {
		route := strings.TrimPrefix(r.URL.Path, "/wp-json")
		if !pretty {
			if r.URL.Path != "/" || r.URL.Query().Get("rest_route") == "" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			route = r.URL.Query().Get("rest_route")
		} else if !strings.HasPrefix(r.URL.Path, "/wp-json/") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if route == "/" {
			w.Write([]byte(`{"name":"Deneme Blog","url":"x","namespaces":["oembed/1.0","wp/v2","wp-site-health/v1"]}`))
			return
		}
		if t, ok := strings.CutPrefix(route, "/wp-site-health/v1/tests/"); ok {
			u, p, _ := r.BasicAuth()
			if u != "admin" || p != "abcd efgh" {
				w.WriteHeader(http.StatusUnauthorized)
				w.Write([]byte(`{"code":"rest_forbidden"}`))
				return
			}
			s, ok := status[t]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			l := labels[t]
			if l == "" {
				l = "ok " + t
			}
			json.NewEncoder(w).Encode(map[string]string{"test": t, "label": l, "status": s})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := wordPressChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return wordPressChecker{}.Check(context.Background(), raw)
	}
	auth := `{"url":"` + srv.URL + `/wp-json/","user":"admin","password":"abcd efgh"}`
	if r := run(`{"url":"` + srv.URL + `"}`); !r.Up || r.Message != "WordPress yanıt veriyor (Deneme Blog)" {
		t.Fatalf("kimliksiz: %+v", r)
	}
	ok := "WordPress site sağlığı: 5 test geçti (Deneme Blog)"
	if r := run(auth); !r.Up || r.Message != ok {
		t.Fatalf("temiz: %+v", r)
	}
	if en := i18n.Message("en", ok); en != "WordPress site health: 5 tests passed (Deneme Blog)" {
		t.Fatalf("çeviri: %q", en)
	}
	status["https-status"] = "recommended"
	rec := "WordPress site sağlığı: 4 test geçti, 1 öneri: Your website does not use HTTPS (Deneme Blog)"
	if r := run(auth); !r.Up || r.Message != rec {
		t.Fatalf("öneri: %+v", r)
	}
	if en := i18n.Message("en", rec); en != "WordPress site health: 4 tests passed, 1 recommendation: Your website does not use HTTPS (Deneme Blog)" {
		t.Fatalf("çeviri: %q", en)
	}
	status["loopback-requests"] = "critical"
	down := "WordPress site sağlığı: 1 kritik sorun: Your site could not complete a loopback request (Deneme Blog)"
	if r := run(auth); r.Up || r.Message != down {
		t.Fatalf("kritik: %+v", r)
	}
	if en := i18n.Message("en", down); en != "WordPress site health: 1 critical issue: Your site could not complete a loopback request (Deneme Blog)" {
		t.Fatalf("çeviri: %q", en)
	}
	pretty = false
	if r := run(auth); r.Up || r.Message != down {
		t.Fatalf("rest_route: %+v", r)
	}
	pretty = true
	if r := run(`{"url":"` + srv.URL + `","user":"admin","password":"yanlis"}`); r.Up || !strings.Contains(r.Message, "401") {
		t.Fatalf("401: %+v", r)
	}
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wp-json/" {
			w.Write([]byte(`{"hello":1}`))
			return
		}
		http.Redirect(w, r, "https://ornek.com/", http.StatusMovedPermanently)
	}))
	defer other.Close()
	if r := run(`{"url":"` + other.URL + `"}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("WordPress değil: %+v", r)
	}
}

func TestWordPressNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"https://ornek.com":              "https://ornek.com",
		"https://ornek.com/":             "https://ornek.com",
		"https://ornek.com/wp-json/":     "https://ornek.com",
		"https://ornek.com/blog/wp-json": "https://ornek.com/blog",
	} {
		raw, err := wordPressChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `"}`))
		var c WordPressConfig
		json.Unmarshal(raw, &c)
		if err != nil || c.URL != want {
			t.Fatalf("%s: %+v %v", in, c, err)
		}
	}
	for _, bad := range []string{
		`{}`,
		`{"url":"ftp://x"}`,
		`{"url":"http://u:p@x"}`,
		`{"url":"http://x?a=1"}`,
		`{"url":"http://x","user":"admin"}`,
		`{"url":"http://x","password":"p"}`,
	} {
		if _, err := (wordPressChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edildi: %s", bad)
		}
	}
	if _, err := (wordPressChecker{}).Normalize(json.RawMessage(`{"url":"http://x","user":"admin","password":"p"}`)); err != nil {
		t.Fatal(err)
	}
}
