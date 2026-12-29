package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestSentryCheck(t *testing.T) {
	health := `{"problems":[],"healthy":{"CeleryAliveCheck":true,"WarningStatusCheck":true}}`
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Sentry-Version", "25.1.0")
		switch r.URL.Path {
		case "/_health/":
			if r.URL.Query().Get("full") == "" {
				w.Write([]byte("ok"))
				return
			}
			w.WriteHeader(status)
			w.Write([]byte(health))
		case "/api/0/":
			if r.Header.Get("Authorization") == "Bearer belirtec" {
				w.Write([]byte(`{"version":"0","auth":{"scopes":["org:read"]},"user":{"id":"1"}}`))
				return
			}
			w.Write([]byte(`{"version":"0","auth":null,"user":null}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := sentryChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return sentryChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/_health/"`
	want := "Sentry sağlıklı: 2 denetim; Sentry sürümü 25.1.0"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("yalın: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Sentry healthy: 2 checks; Sentry version 25.1.0" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"token":"belirtec"}`); !r.Up || !strings.Contains(r.Message, "API belirteci geçerli") {
		t.Fatalf("belirteç: %+v", r)
	}
	if r := run(base + `,"token":"yanlis"}`); r.Up || r.Message != "Sentry belirteci reddetti" || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("yanlış belirteç: %+v", r)
	}
	status = http.StatusInternalServerError
	health = `{"problems":["Background workers haven't checked in recently.","a","b","c","d","e"],"healthy":{"CeleryAliveCheck":false}}`
	r := run(base + `}`)
	if r.Up || !strings.HasPrefix(r.Message, "Sentry 6 sorun bildiriyor: Background workers") || !strings.HasSuffix(r.Message, "; d; ...") {
		t.Fatalf("sorun: %+v", r)
	}
	if en := i18n.Message("en", "Sentry 1 sorun bildiriyor: x"); en != "Sentry reports 1 problem(s): x" {
		t.Fatalf("çeviri: %q", en)
	}
	health = `{"problems":[{"id":"p1","message":"Queue backlog","severity":"critical"}],"healthy":{}}`
	if r := run(base + `}`); r.Up || r.Message != "Sentry 1 sorun bildiriyor: Queue backlog" {
		t.Fatalf("nesne sorun: %+v", r)
	}
	health = `{"problems":[],"healthy":{"CeleryAliveCheck":false}}`
	status = http.StatusOK
	if r := run(base + `}`); r.Up || r.Message != "Sentry 1 sorun bildiriyor: CeleryAliveCheck" {
		t.Fatalf("healthy false: %+v", r)
	}
	health = "ok"
	if r := run(base + `}`); !r.Up || !strings.HasPrefix(r.Message, "Sentry çalışıyor") {
		t.Fatalf("düz ok: %+v", r)
	}
	health = "<html>"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("html: %+v", r)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"https://u:p@x"}`, `{"url":"https://x","token":"a b"}`} {
		if _, err := (sentryChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçmeliydi değil: %s", bad)
		}
	}
	// SAĞLAM-91: tarayıcıdan kopyalanan pano adresleri köke iner.
	for in, want := range map[string]string{
		"https://s.ornek.com/organizations/sentry/issues/?project=1&statsPeriod=14d": "https://s.ornek.com",
		"https://s.ornek.com/sentry/settings/account/api/auth-tokens/":               "https://s.ornek.com/sentry",
		"https://s.ornek.com/auth/login/sentry/":                                     "https://s.ornek.com",
		"https://s.ornek.com/api/0/":                                                 "https://s.ornek.com",
		"https://s.ornek.com/_health/?full=1":                                        "https://s.ornek.com",
	} {
		raw, err := sentryChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `"}`))
		var c SentryConfig
		json.Unmarshal(raw, &c)
		if err != nil || c.URL != want {
			t.Fatalf("%s -> %q %v (beklenen %s)", in, c.URL, err, want)
		}
	}
	if ok, m := sentryHealth(404, nil); ok || i18n.Message("en", m) == m {
		t.Fatalf("404 çeviri: %q", m)
	}
}

// Elle: BEKCI_TEST_GERCEK=sentry SENTRY_CFG=<izleyici ayarı JSON> [BEKLE=up|down] [ILETI=...]
// (SAĞLAM-91: getsentry/sentry 25.7.0 + PostgreSQL + Redis, docs/TUR-DENEME.md).
func TestSentryGercek(t *testing.T) {
	if os.Getenv("BEKCI_TEST_GERCEK") != "sentry" {
		t.Skip("BEKCI_TEST_GERCEK=sentry değil")
	}
	cfg, err := sentryChecker{}.Normalize(json.RawMessage(os.Getenv("SENTRY_CFG")))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	r := sentryChecker{}.Check(ctx, cfg)
	t.Logf("up=%v %d ms %s | %s", r.Up, r.PingMs, r.Message, i18n.Message("en", r.Message))
	if b := os.Getenv("BEKLE"); b != "" && r.Up != (b == "up") {
		t.Fatalf("beklenen %s", b)
	}
	if m := os.Getenv("ILETI"); !strings.Contains(r.Message, m) {
		t.Fatalf("iletide %q yok", m)
	}
}
