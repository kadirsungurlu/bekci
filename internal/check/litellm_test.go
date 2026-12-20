package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLiteLLMNormalize(t *testing.T) {
	c := litellmChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","max_unhealthy":-1,"check_models":true}`, `{"url":"http://x","token":"a\nb"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://x:4000/ ","max_unhealthy":3}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://x:4000"`) || strings.Contains(string(out), "max_unhealthy") {
		t.Fatalf("%s %v", out, err)
	}
}

func TestLiteLLMCheck(t *testing.T) {
	readiness := `{"status":"connected","db":"connected","cache":null,"litellm_version":"1.74.3"}`
	rcode := 200
	health := `{"healthy_endpoints":[{"model":"gpt-4o"}],"unhealthy_endpoints":[{"model":"azure/gpt-35"}],"healthy_count":1,"unhealthy_count":1}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health/readiness":
			if r.Header.Get("Authorization") != "" {
				w.WriteHeader(500)
				return
			}
			w.WriteHeader(rcode)
			w.Write([]byte(readiness))
		case "/health":
			if r.Header.Get("Authorization") != "Bearer sk-1234" {
				w.WriteHeader(401)
				return
			}
			w.Write([]byte(health))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := litellmChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return litellmChecker{}.Check(context.Background(), raw)
	}
	u := srv.URL
	if r := run(`{"url":"` + u + `","require_db":true,"token":"sk-1234"}`); !r.Up || !strings.Contains(r.Message, "1.74.3") {
		t.Fatalf("up olmalı: %+v", r)
	}
	if r := run(`{"url":"` + u + `","check_models":true,"token":"sk-1234"}`); r.Up || !strings.Contains(r.Message, "azure/gpt-35") {
		t.Fatalf("sağlıksız model: %+v", r)
	}
	if r := run(`{"url":"` + u + `","check_models":true,"max_unhealthy":1,"token":"sk-1234"}`); !r.Up || !strings.Contains(r.Message, "1 model sağlıklı") {
		t.Fatalf("sınır içinde: %+v", r)
	}
	if r := run(`{"url":"` + u + `","check_models":true,"token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "401") {
		t.Fatalf("kimlik: %+v", r)
	}
	readiness = `{"status":"connected","db":"Not connected","litellm_version":"1.74.3"}`
	if r := run(`{"url":"` + u + `"}`); !r.Up {
		t.Fatalf("db istenmiyor: %+v", r)
	}
	if r := run(`{"url":"` + u + `","require_db":true}`); r.Up || !strings.Contains(r.Message, "veritabanı") {
		t.Fatalf("db istenir: %+v", r)
	}
	readiness = `{"status":"unhealthy"}`
	if r := run(`{"url":"` + u + `"}`); r.Up {
		t.Fatalf("durum: %+v", r)
	}
	rcode = 503
	if r := run(`{"url":"` + u + `"}`); r.Up || !strings.Contains(r.Message, "503") {
		t.Fatalf("503: %+v", r)
	}
	if r := run(`{"url":"` + u + `/yok"}`); r.Up || !strings.Contains(r.Message, "404") {
		t.Fatalf("404: %+v", r)
	}
}
