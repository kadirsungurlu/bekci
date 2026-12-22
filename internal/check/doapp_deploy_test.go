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

const doTestApp = "0e2a4c6e-1b3d-4f5a-8b7c-9d0e1f2a3b4c"

func TestDOAppDeployCheck(t *testing.T) {
	now := time.Now().UTC()
	ts := func(d time.Duration) string { return now.Add(-d).Format(time.RFC3339) }
	dep := func(phase, cause string, ago time.Duration) string {
		return fmt.Sprintf(`{"id":"d1","cause":%q,"phase":%q,"created_at":%q,"updated_at":%q,"phase_last_updated_at":%q}`,
			cause, phase, ts(ago+time.Minute), ts(ago), ts(ago))
	}
	var list, lastPath, lastQuery string
	h := func(w http.ResponseWriter, r *http.Request) {
		lastPath, lastQuery = r.URL.Path, r.URL.RawQuery
		if r.Header.Get("Authorization") != "Bearer dop_ok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v2/apps/"), "/deployments") {
		case "00000000-0000-0000-0000-000000000001":
			w.WriteHeader(http.StatusNotFound)
			return
		case "00000000-0000-0000-0000-000000000002":
			w.Write([]byte(`<html></html>`))
			return
		case "00000000-0000-0000-0000-000000000003":
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		case "00000000-0000-0000-0000-000000000004":
			w.WriteHeader(http.StatusTooManyRequests)
			return
		case "00000000-0000-0000-0000-000000000005":
			w.WriteHeader(http.StatusForbidden)
			return
		case "00000000-0000-0000-0000-000000000006":
			w.Write([]byte(`{"id":"x","message":"y"}`))
			return
		case "00000000-0000-0000-0000-000000000007":
			w.Write([]byte(`{"links":{},"meta":{"total":0}}`))
			return
		}
		w.Write([]byte(`{"deployments":[` + list + `],"links":{},"meta":{"total":1}}`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	old := doAPI
	doAPI = srv.URL
	defer func() { doAPI = old }()

	ch := doAppDeployChecker{}
	run := func(cfg string) Result {
		t.Helper()
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	base := `{"app":"` + doTestApp + `","token":"dop_ok"`

	// Süren geçilir, ACTIVE başarılı.
	list = dep("BUILDING", "yeni", time.Minute) + "," + dep("ACTIVE", "eski", time.Hour)
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "yayında") || lastPath != "/v2/apps/"+doTestApp+"/deployments" || lastQuery != "page=1&per_page=20" {
		t.Fatalf("active: %+v %s %s", r, lastPath, lastQuery)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "0e2a4c6e is live") {
		t.Fatalf("active EN: %s", en)
	}
	list = dep("SUPERSEDED", "x", time.Hour)
	if r = run(base + `}`); !r.Up {
		t.Fatalf("superseded: %+v", r)
	}
	// ERROR: en derin hata adımı + nedeni.
	list = `{"id":"d","cause":"commit abc pushed","phase":"ERROR","phase_last_updated_at":"` + ts(time.Minute) +
		`","progress":{"steps":[{"name":"build","status":"ERROR","reason":{"code":"BuildJobFailed","message":"üst"},"steps":[{"name":"initialize","status":"SUCCESS"},{"name":"components","status":"ERROR","steps":[{"name":"web","status":"ERROR","reason":{"code":"BuildJobFailed","message":"npm install hata\nayrıntı"}}]}]}]}}`
	r = run(base + `}`)
	if r.Up || !strings.Contains(r.Message, "web adımı") || !strings.Contains(r.Message, "npm install hata") || strings.Contains(r.Message, "ayrıntı") {
		t.Fatalf("error adım: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "deployment failed (step web)") {
		t.Fatalf("error EN: %s", en)
	}
	// Adımsız ERROR: tetik iletisi.
	list = dep("ERROR", "commit abc pushed to github/x", time.Minute)
	if r = run(base + `}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "deployment failed, ") || !strings.Contains(r.Message, "commit abc") {
		t.Fatalf("adımsız: %+v %s", r, i18n.Message("en", r.Message))
	}
	// Adım var, neden yok, tetik var -> tetik.
	list = `{"id":"d","phase":"ERROR","cause":"manual","progress":{"steps":[{"name":"deploy","status":"ERROR"}]}}`
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "deploy adımı") || !strings.Contains(r.Message, "manual") {
		t.Fatalf("nedensiz: %+v", r)
	}
	// Hiç bilgi yok.
	list = `{"id":"d","phase":"ERROR"}`
	if r = run(base + `}`); r.Up || i18n.Message("en", r.Message) == r.Message {
		t.Fatalf("bilgisiz: %+v", r)
	}
	// İptal: kapalıyken geçilir, açıkken çalışmıyor.
	list = dep("CANCELED", "x", time.Minute) + "," + dep("ACTIVE", "y", time.Hour)
	if r = run(base + `}`); !r.Up {
		t.Fatalf("iptal geçilir: %+v", r)
	}
	if r = run(base + `,"canceled_down":true}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "canceled") {
		t.Fatalf("iptal: %+v", r)
	}
	// Bayat.
	list = dep("ACTIVE", "x", 3*time.Hour)
	if r = run(base + `,"max_age_h":1}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "at most 1 h") {
		t.Fatalf("bayat: %+v", r)
	}
	// Biten yok / boş liste.
	for _, l := range []string{dep("PENDING_DEPLOY", "x", time.Minute), ""} {
		list = l
		if r = run(base + `}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "no finished deployment") {
			t.Fatalf("biten yok %q: %+v", l, r)
		}
	}
	// HTTP hataları.
	for n, want := range map[string]string{
		"1": "app not found",
		"2": "does not look like",
		"3": "redirect",
		"4": "rate limit",
		"5": "app:read",
		"6": "does not look like",
		"7": "no finished deployment",
	} {
		app := "00000000-0000-0000-0000-00000000000" + n
		if r = run(`{"app":"` + app + `","token":"dop_ok"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), want) {
			t.Fatalf("%s: %+v %s", app, r, i18n.Message("en", r.Message))
		}
	}
	if r = run(`{"app":"` + doTestApp + `","token":"yanlis"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "check the access token") {
		t.Fatalf("401: %+v", r)
	}
}

func TestDOAppDeployNormalize(t *testing.T) {
	ch := doAppDeployChecker{}
	ok := []string{
		`{"app":" ` + strings.ToUpper(doTestApp) + ` ","token":" k "}`,
		`{"app":"https://cloud.digitalocean.com/apps/` + doTestApp + `","token":"k"}`,
		`{"app":"https://cloud.digitalocean.com/apps/` + doTestApp + `/deployments/abc?i=1","token":"k"}`,
	}
	for _, in := range ok {
		n, err := ch.Normalize(json.RawMessage(in))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c DOAppDeployConfig
		json.Unmarshal(n, &c)
		if c.App != doTestApp || c.Token != "k" || ch.Target(n) != "doapp:"+doTestApp {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	for _, in := range []string{
		`{"app":"","token":"k"}`,
		`{"app":"benim-uygulama","token":"k"}`,
		`{"app":"https://example.com/apps/` + doTestApp + `","token":"k"}`,
		`{"app":"https://cloud.digitalocean.com/apps/","token":"k"}`,
		`{"app":"` + doTestApp + `","token":""}`,
		`{"app":"` + doTestApp + `","token":"a b"}`,
		`{"app":"` + doTestApp + `","token":"k","max_age_h":9000}`,
		`{"app":"` + doTestApp + `","token":"k","max_age_h":-1}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(in)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", in)
		}
	}
}
