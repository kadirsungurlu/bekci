package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestHerokuReleaseCheck(t *testing.T) {
	now := time.Now().UTC()
	ts := func(d time.Duration) string { return now.Add(-d).Format(time.RFC3339) }
	rel := func(v int, status, desc string, ago time.Duration) string {
		return fmt.Sprintf(`{"id":"r","version":%d,"status":%q,"description":%q,"current":false,"created_at":%q,"updated_at":%q}`,
			v, status, desc, ts(ago+time.Minute), ts(ago))
	}
	var list, lastPath, lastRange, lastAccept string
	code := http.StatusPartialContent
	h := func(w http.ResponseWriter, r *http.Request) {
		lastPath, lastRange, lastAccept = r.URL.Path, r.Header.Get("Range"), r.Header.Get("Accept")
		if r.Header.Get("Authorization") != "Bearer hrku_ok" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"id":"unauthorized","message":"Invalid credentials provided."}`))
			return
		}
		switch r.URL.Path {
		case "/apps/yok-app/releases":
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"id":"not_found","message":"Couldn't find that app."}`))
			return
		case "/apps/html-app/releases":
			w.Write([]byte(`<html></html>`))
			return
		case "/apps/yonlen-app/releases":
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		case "/apps/sinir-app/releases":
			w.WriteHeader(http.StatusTooManyRequests)
			return
		case "/apps/yasak-app/releases":
			w.WriteHeader(http.StatusForbidden)
			return
		case "/apps/nesne-app/releases":
			w.Write([]byte(`{"id":"x"}`))
			return
		}
		w.WriteHeader(code)
		w.Write([]byte(`[` + list + `]`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	old := herokuAPI
	herokuAPI = srv.URL
	defer func() { herokuAPI = old }()

	ch := herokuReleaseChecker{}
	run := func(cfg string) Result {
		t.Helper()
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	base := `{"app":"benim-app","token":"hrku_ok"`

	// pending geçilir, succeeded başarılı (206 Partial Content kabul).
	list = rel(12, "pending", "Deploy 9f9f9f9", time.Minute) + "," + rel(11, "succeeded", "Deploy 1a2b3c4", time.Hour)
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "v11 yayında") || lastPath != "/apps/benim-app/releases" ||
		lastRange != "version ..; order=desc, max=20" || !strings.Contains(lastAccept, "version=3") {
		t.Fatalf("succeeded: %+v %s %q %q", r, lastPath, lastRange, lastAccept)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "v11 is live") {
		t.Fatalf("succeeded EN: %s", en)
	}
	code = http.StatusOK
	// failed + açıklamanın ilk satırı.
	list = rel(13, "failed", "Deploy 5e5e5e5\nayrıntı", time.Minute) + "," + rel(12, "succeeded", "x", time.Hour)
	r = run(base + `}`)
	if r.Up || !strings.Contains(r.Message, "v13") || !strings.Contains(r.Message, "Deploy 5e5e5e5") || strings.Contains(r.Message, "ayrıntı") {
		t.Fatalf("failed: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "release v13 failed (release phase)") {
		t.Fatalf("failed EN: %s", en)
	}
	// Açıklamasız başarısız.
	list = rel(14, "failed", "", time.Minute)
	if r = run(base + `}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "failed (release phase), ") {
		t.Fatalf("açıklamasız: %+v %s", r, i18n.Message("en", r.Message))
	}
	// Başarısızdan sonra yeni başarılı sürüm düzeltir.
	list = rel(15, "succeeded", "Set FOO config vars", time.Minute) + "," + rel(14, "failed", "Deploy x", time.Hour)
	if r = run(base + `}`); !r.Up {
		t.Fatalf("düzelme: %+v", r)
	}
	// Bayat.
	list = rel(15, "succeeded", "x", 3*time.Hour)
	if r = run(base + `,"max_age_h":1}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "at most 1 h") {
		t.Fatalf("bayat: %+v", r)
	}
	// Biten yok / boş liste.
	for _, l := range []string{rel(1, "pending", "x", time.Minute), ""} {
		list = l
		if r = run(base + `}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "no finished release") {
			t.Fatalf("biten yok %q: %+v", l, r)
		}
	}
	// HTTP hataları.
	for app, want := range map[string]string{
		"yok-app":    "app not found",
		"html-app":   "does not look like",
		"yonlen-app": "redirect",
		"sinir-app":  "rate limit",
		"yasak-app":  "no access to this app",
		"nesne-app":  "does not look like",
	} {
		if r = run(`{"app":"` + app + `","token":"hrku_ok"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), want) {
			t.Fatalf("%s: %+v %s", app, r, i18n.Message("en", r.Message))
		}
	}
	if r = run(`{"app":"benim-app","token":"yanlis"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "check the API token") {
		t.Fatalf("401: %+v", r)
	}
}

func TestHerokuReleaseNormalize(t *testing.T) {
	ch := herokuReleaseChecker{}
	ok := map[string]string{
		`{"app":" Benim-App ","token":" k "}`:                                                 "benim-app",
		`{"app":"01234567-89ab-cdef-0123-456789abcdef","token":"k"}`:                          "01234567-89ab-cdef-0123-456789abcdef",
		`{"app":"https://dashboard.heroku.com/apps/benim-app","token":"k"}`:                   "benim-app",
		`{"app":"https://dashboard.heroku.com/apps/benim-app/activity/builds/x","token":"k"}`: "benim-app",
	}
	for in, want := range ok {
		n, err := ch.Normalize(json.RawMessage(in))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c HerokuReleaseConfig
		json.Unmarshal(n, &c)
		if c.App != want || c.Token != "k" || ch.Target(n) != "heroku:"+want {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	for _, in := range []string{
		`{"app":"","token":"k"}`,
		`{"app":"1abc","token":"k"}`,
		`{"app":"ab","token":"k"}`,
		`{"app":"benim_app","token":"k"}`,
		`{"app":"benim-app-","token":"k"}`,
		`{"app":"https://example.com/apps/benim-app","token":"k"}`,
		`{"app":"https://dashboard.heroku.com/account","token":"k"}`,
		`{"app":"benim-app","token":""}`,
		`{"app":"benim-app","token":"a b"}`,
		`{"app":"benim-app","token":"k","max_age_h":9000}`,
		`{"app":"benim-app","token":"k","max_age_h":-1}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(in)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", in)
		}
	}
}
