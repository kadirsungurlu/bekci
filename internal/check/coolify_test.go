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

func TestCoolifyCheck(t *testing.T) {
	body, ctype, version := "", "application/json", "4.0.0-beta.420"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok1" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"message":"Unauthenticated."}`))
			return
		}
		switch r.URL.Path {
		case "/api/v1/applications":
			w.Header().Set("Content-Type", ctype)
			w.Write([]byte(body))
		case "/api/v1/version":
			w.Header().Set("Content-Type", "text/html; charset=UTF-8")
			w.Write([]byte(version))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := coolifyChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return coolifyChecker{}.Check(context.Background(), raw)
	}
	app := func(name, st string) string { return `{"uuid":"x","name":"` + name + `","status":"` + st + `"}` }
	base := `{"url":"` + srv.URL + `/api/v1/","token":"Bearer tok1"`
	body = `[` + app("web", "running:healthy") + `,` + app("api", "running:unknown") + `]`
	if r := run(base + `}`); !r.Up || r.Message != "Coolify çalışıyor: 2 uygulama; Coolify sürümü 4.0.0-beta.420" {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if en := i18n.Message("en", "Coolify çalışıyor: 2 uygulama; Coolify sürümü 4.0.0-beta.420"); en != "Coolify running: 2 applications; Coolify version 4.0.0-beta.420" {
		t.Fatalf("çeviri: %q", en)
	}
	body = `[` + app("web", "exited:unhealthy") + `,` + app("api", "running:unhealthy") + `,` + app("db", "degraded:unhealthy") + `,` + app("job", "restarting") + `,` + app("ok", "running:healthy") + `]`
	r := run(base + `}`)
	if r.Up || !strings.HasPrefix(r.Message, "Coolify: 3/5 uygulama sağlıksız: web (exited:unhealthy), api (running:unhealthy), db (degraded:unhealthy)") {
		t.Fatalf("sağlıksız: %+v", r)
	}
	if r := run(base + `,"max_unhealthy":3}`); !r.Up || !strings.HasPrefix(r.Message, "Coolify çalışıyor: 5 uygulama, 3 sağlıksız, 0 durdurulmuş, 1 başlıyor") {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(base + `,"ignore_exited":true,"max_unhealthy":2}`); !r.Up || !strings.HasPrefix(r.Message, "Coolify çalışıyor: 5 uygulama, 2 sağlıksız, 1 durdurulmuş, 1 başlıyor") {
		t.Fatalf("durdurulmuş sayılmaz: %+v", r)
	}
	if r := run(base + `,"names":"ok, j*"}`); !r.Up || !strings.HasPrefix(r.Message, "Coolify çalışıyor: 2 uygulama, 0 sağlıksız, 0 durdurulmuş, 1 başlıyor") {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(base + `,"names":"yok"}`); r.Up || r.Message != "Coolify: süzgece uyan uygulama yok" {
		t.Fatalf("süzgeç boş: %+v", r)
	}
	body = `[]`
	if r := run(base + `}`); !r.Up || !strings.HasPrefix(r.Message, "Coolify çalışıyor: 0 uygulama") {
		t.Fatalf("boş: %+v", r)
	}
	version = "<html>"
	if r := run(base + `}`); !r.Up || r.Message != "Coolify çalışıyor: 0 uygulama" {
		t.Fatalf("sürüm atlanır: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "reddedildi (HTTP 401)") {
		t.Fatalf("belirteç: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/alt","token":"tok1"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("404: %+v", r)
	}
	ctype, body = "text/html", "<html></html>"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("html: %+v", r)
	}
}

func TestCoolifyNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"url":"ftp://x","token":"a"}`, `{"url":"https://x"}`, `{"url":"https://x","token":"a b"}`, `{"url":"https://u:p@x","token":"a"}`, `{"url":"https://x","token":"a","max_unhealthy":-1}`} {
		if _, err := (coolifyChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		}
	}
	raw, err := coolifyChecker{}.Normalize(json.RawMessage(`{"url":" https://c.ornek.com/api/ ","token":"Bearer 1|abc","names":" a , ,b* "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c CoolifyConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://c.ornek.com" || c.Token != "1|abc" || c.Names != "a,b*" {
		t.Fatalf("%+v", c)
	}
	if got := (coolifyChecker{}).Target(raw); got != "c.ornek.com" {
		t.Fatal(got)
	}
	if v := coolifyVersion([]byte(`"4.0.0"`)); v != "4.0.0" {
		t.Fatal(v)
	}
}
