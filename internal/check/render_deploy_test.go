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

func TestRenderDeployCheck(t *testing.T) {
	now := time.Now().UTC()
	ts := func(d time.Duration) string { return now.Add(-d).Format(time.RFC3339) }
	dep := func(status, msg string, ago time.Duration) string {
		return fmt.Sprintf(`{"cursor":"c","deploy":{"id":"dep-1","status":%q,"commit":{"id":"abc","message":%q},"createdAt":%q,"updatedAt":%q,"finishedAt":%q}}`,
			status, msg, ts(ago+time.Minute), ts(ago), ts(ago))
	}
	var list, lastPath, lastQuery string
	h := func(w http.ResponseWriter, r *http.Request) {
		lastPath, lastQuery = r.URL.Path, r.URL.RawQuery
		if r.Header.Get("Authorization") != "Bearer rnd_ok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v1/services/srv-yok00000/deploys":
			w.WriteHeader(http.StatusNotFound)
			return
		case "/v1/services/srv-html0000/deploys":
			w.Write([]byte(`<html></html>`))
			return
		case "/v1/services/srv-yonlen00/deploys":
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		case "/v1/services/srv-sinir000/deploys":
			w.WriteHeader(http.StatusTooManyRequests)
			return
		case "/v1/services/srv-yasak000/deploys":
			w.WriteHeader(http.StatusForbidden)
			return
		case "/v1/services/srv-nesne000/deploys":
			w.Write([]byte(`{"message":"x"}`))
			return
		}
		w.Write([]byte(`[` + list + `]`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	old := renderAPI
	renderAPI = srv.URL
	defer func() { renderAPI = old }()

	ch := renderDeployChecker{}
	run := func(cfg string) Result {
		t.Helper()
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	base := `{"service":"srv-abcdef123456","token":"rnd_ok"`

	// Süren geçilir, live başarılı.
	list = dep("build_in_progress", "yeni", time.Minute) + "," + dep("live", "eski", time.Hour)
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "yayında") || lastPath != "/v1/services/srv-abcdef123456/deploys" || lastQuery != "limit=20" {
		t.Fatalf("live: %+v %s %s", r, lastPath, lastQuery)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "is live") {
		t.Fatalf("live EN: %s", en)
	}
	// deactivated = önceden yayında olmuş, başarılı.
	if r = run(base + `}`); !r.Up {
		t.Fatalf("deactivated: %+v", r)
	}
	list = dep("deactivated", "x", time.Hour)
	if r = run(base + `}`); !r.Up {
		t.Fatalf("deactivated: %+v", r)
	}
	// Başarısız aşamalar + commit iletisinin ilk satırı.
	for st, stage := range map[string]string{"build_failed": "derleme", "update_failed": "güncelleme", "pre_deploy_failed": "ön dağıtım"} {
		list = dep(st, "Düzeltme\nayrıntı", time.Minute)
		r = run(base + `}`)
		if r.Up || !strings.Contains(r.Message, stage) || !strings.Contains(r.Message, "Düzeltme") || strings.Contains(r.Message, "ayrıntı") {
			t.Fatalf("%s: %+v", st, r)
		}
		if en := i18n.Message("en", r.Message); !strings.Contains(en, "deployment failed") {
			t.Fatalf("%s EN: %s", st, en)
		}
	}
	// İletisiz başarısız.
	list = `{"deploy":{"id":"d","status":"build_failed","finishedAt":"` + ts(time.Minute) + `"}}`
	if r = run(base + `}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "deployment failed (build)") {
		t.Fatalf("iletisiz: %+v %s", r, i18n.Message("en", r.Message))
	}
	// İptal: kapalıyken geçilir, açıkken çalışmıyor.
	list = dep("canceled", "x", time.Minute) + "," + dep("live", "y", time.Hour)
	if r = run(base + `}`); !r.Up {
		t.Fatalf("iptal geçilir: %+v", r)
	}
	if r = run(base + `,"canceled_down":true}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "canceled") {
		t.Fatalf("iptal: %+v", r)
	}
	// Bayat.
	list = dep("live", "x", 3*time.Hour)
	if r = run(base + `,"max_age_h":1}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "at most 1 h") {
		t.Fatalf("bayat: %+v", r)
	}
	// Biten yok / boş liste.
	for _, l := range []string{dep("queued", "x", time.Minute), ""} {
		list = l
		if r = run(base + `}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "no finished deployment") {
			t.Fatalf("biten yok %q: %+v", l, r)
		}
	}
	// HTTP hataları.
	for svc, want := range map[string]string{
		"srv-yok00000": "service not found",
		"srv-html0000": "does not look like",
		"srv-yonlen00": "redirect",
		"srv-sinir000": "rate limit",
		"srv-yasak000": "no access to this service",
		"srv-nesne000": "does not look like",
	} {
		if r = run(`{"service":"` + svc + `","token":"rnd_ok"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), want) {
			t.Fatalf("%s: %+v %s", svc, r, i18n.Message("en", r.Message))
		}
	}
	if r = run(`{"service":"srv-abcdef123456","token":"yanlis"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "check the API key") {
		t.Fatalf("401: %+v", r)
	}
}

func TestRenderDeployNormalize(t *testing.T) {
	ch := renderDeployChecker{}
	ok := map[string]string{
		`{"service":" SRV-ABCDEF123456 ","token":" k "}`:                                               "srv-abcdef123456",
		`{"service":"crn-abcdef123456","token":"k"}`:                                                   "crn-abcdef123456",
		`{"service":"https://dashboard.render.com/web/srv-abcdef123456","token":"k"}`:                  "srv-abcdef123456",
		`{"service":"https://dashboard.render.com/static/srv-abcdef123456/deploys/dep-x","token":"k"}`: "srv-abcdef123456",
	}
	for in, want := range ok {
		n, err := ch.Normalize(json.RawMessage(in))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c RenderDeployConfig
		json.Unmarshal(n, &c)
		if c.Service != want || c.Token != "k" || ch.Target(n) != "render:"+want {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	for _, in := range []string{
		`{"service":"","token":"k"}`,
		`{"service":"benim-servis","token":"k"}`,
		`{"service":"srv-ab","token":"k"}`,
		`{"service":"https://example.com/web/srv-abcdef123456","token":"k"}`,
		`{"service":"https://dashboard.render.com/web/","token":"k"}`,
		`{"service":"srv-abcdef123456","token":""}`,
		`{"service":"srv-abcdef123456","token":"a b"}`,
		`{"service":"srv-abcdef123456","token":"k","max_age_h":9000}`,
		`{"service":"srv-abcdef123456","token":"k","max_age_h":-1}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(in)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", in)
		}
	}
}
