package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPlausibleNormalize(t *testing.T) {
	c := plausibleChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" https://x/pa/ "}`))
	if err != nil || !strings.Contains(string(out), `"url":"https://x/pa"`) {
		t.Fatalf("%s %v", out, err)
	}
	if got := c.Target(out); got != "x" {
		t.Fatalf("target %q", got)
	}
}

func TestPlausibleCheck(t *testing.T) {
	mode := "ok"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pa/api/health" {
			http.NotFound(w, r)
			return
		}
		switch mode {
		case "ok":
			w.Write([]byte(`{"postgres":"ok","clickhouse":"ok","sites_cache":"ok"}`))
		case "db":
			w.WriteHeader(500)
			w.Write([]byte(`{"postgres":"ok","clickhouse":"error","sites_cache":"not ready"}`))
		case "v3":
			w.Write([]byte(`{"sessions":"ok","postgres":"ok","clickhouse":"ok","sites_cache":"ok"}`))
		case "pg":
			// Plausible 3.1.0 gerçek yanıtı: PostgreSQL düşünce sites_cache null.
			w.WriteHeader(500)
			w.Write([]byte(`{"sessions":"ok","postgres":"error","clickhouse":"ok","sites_cache":null}`))
		case "sess":
			w.WriteHeader(500)
			w.Write([]byte(`{"sessions":"error","postgres":"ok","clickhouse":"ok","sites_cache":"ok"}`))
		case "null":
			w.WriteHeader(500)
			w.Write([]byte(`{"postgres":"ok","clickhouse":"ok","sites_cache":null}`))
		case "500":
			w.WriteHeader(500)
			w.Write([]byte(`<html>err</html>`))
		case "html":
			w.Write([]byte(`<html>hi</html>`))
		case "other":
			w.Write([]byte(`{"status":"ok"}`))
		case "redirect":
			http.Redirect(w, r, "/login", http.StatusFound)
		}
	}))
	defer srv.Close()
	run := func(u string) Result {
		raw, err := plausibleChecker{}.Normalize(json.RawMessage(`{"url":"` + u + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		return plausibleChecker{}.Check(context.Background(), raw)
	}
	cases := []struct {
		mode string
		up   bool
		want string
	}{
		{"ok", true, "Plausible sağlıklı"},
		{"db", false, "Plausible sağlıksız (HTTP 500): clickhouse: error; sites_cache: not ready"},
		{"v3", true, "site önbelleği, oturumlar)"},
		{"pg", false, "Plausible sağlıksız (HTTP 500): postgres: error"},
		{"sess", false, "sessions: error"},
		{"null", false, "sites_cache: null"},
		{"500", false, "Plausible yanıtı HTTP 500"},
		{"html", false, "okunamadı"},
		{"other", false, "okunamadı"},
		{"redirect", false, "yönlendirdi (HTTP 302)"},
	}
	for _, tc := range cases {
		mode = tc.mode
		r := run(srv.URL + "/pa")
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) || (tc.mode == "pg" && strings.Contains(r.Message, "sites_cache")) {
			t.Errorf("%s: %+v", tc.mode, r)
		}
	}
	if r := run(srv.URL); r.Up || !strings.Contains(r.Message, "404") {
		t.Errorf("404: %+v", r)
	}
}

func TestPlausiblePano(t *testing.T) {
	for in, want := range map[string]string{
		"https://p.ornek.com/sites":                       "https://p.ornek.com",
		"https://p.ornek.com/ornek.com?period=day":        "https://p.ornek.com",
		"https://p.ornek.com/ornek.com/settings/general":  "https://p.ornek.com",
		"https://p.ornek.com/share/ornek.com?auth=abc":    "https://p.ornek.com",
		"https://ornek.com/plausible/ornek.com?period=7d": "https://ornek.com/plausible",
		"https://ornek.com/plausible/":                    "https://ornek.com/plausible",
		"http://127.0.0.1:8000/settings/api-keys":         "http://127.0.0.1:8000",
	} {
		raw, err := plausibleChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `"}`))
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		var c PlausibleConfig
		json.Unmarshal(raw, &c)
		if c.URL != want {
			t.Errorf("%s -> %s, beklenen %s", in, c.URL, want)
		}
	}
}
