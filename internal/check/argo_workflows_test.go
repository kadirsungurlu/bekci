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

func TestArgoWorkflowsCheck(t *testing.T) {
	body := `{"metadata":{}}`
	var sel, fields string
	h := func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/workflows/argo":
			sel = r.URL.Query().Get("listOptions.labelSelector")
			fields = r.URL.Query().Get("fields")
			w.Write([]byte(body))
		case "/api/v1/workflows/ozel":
			if r.Header.Get("Authorization") != "Bearer tok" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(body))
		case "/api/v1/workflows/yasak":
			w.WriteHeader(http.StatusForbidden)
		case "/api/v1/workflows/html":
			w.Write([]byte(`<html></html>`))
		case "/api/v1/workflows/bos":
			w.Write([]byte(`{}`))
		case "/api/v1/workflows/secici":
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"code":3,"message":"unable to parse requirement: found '=', expected: identifier"}`))
		case "/api/v1/workflows/tls":
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte("Client sent an HTTP request to an HTTPS server.\n"))
		case "/api/v1/workflows/yonlen":
			http.Redirect(w, r, "/oauth2/redirect", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := argoWorkflowsChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return argoWorkflowsChecker{}.Check(context.Background(), raw)
	}
	wf := func(name, phase string, age time.Duration, msg string) string {
		ts := time.Now().Add(-age).UTC().Format(time.RFC3339)
		fin := ts
		if phase == "Running" || phase == "Pending" {
			fin = ""
		}
		return fmt.Sprintf(`{"metadata":{"name":%q},"status":{"phase":%q,"startedAt":%q,"finishedAt":%q,"message":%q}}`, name, phase, ts, fin, msg)
	}
	list := func(ws ...string) string { return `{"metadata":{},"items":[` + strings.Join(ws, ",") + `]}` }
	base := `{"url":"` + srv.URL + `/workflows/argo?limit=50","namespace":"argo"`

	// Sıra önemsiz: en yeni biten başarılı, süren geçilir.
	body = list(wf("eski-hata", "Failed", 5*time.Hour, "x"), wf("suren", "Running", 0, ""), wf("yeni", "Succeeded", time.Hour, ""))
	r := run(base + `,"template":"gece-yedek","labels":"ekip=veri"}`)
	if !r.Up || !strings.Contains(r.Message, "yeni başarılı") || sel != "workflows.argoproj.io/workflow-template=gece-yedek,ekip=veri" || !strings.HasPrefix(fields, "metadata,items.") {
		t.Fatalf("başarılı: %+v sel=%q fields=%q", r, sel, fields)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "yeni succeeded") {
		t.Fatalf("EN: %q", en)
	}
	run(base + `,"cron_workflow":"gece"}`)
	if sel != "workflows.argoproj.io/cron-workflow=gece" {
		t.Fatalf("cron seçici: %q", sel)
	}
	// Başarısız + ileti.
	body = list(wf("a1", "Succeeded", 3*time.Hour, ""), wf("a2", "Failed", time.Hour, "child 'a2-123' failed"))
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "a2 başarısız (Failed): child 'a2-123' failed") {
		t.Fatalf("başarısız: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "a2 failed (Failed)") {
		t.Fatalf("EN: %q", en)
	}
	body = list(wf("a3", "Error", time.Hour, ""))
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "a3 hatayla bitti (Error)") {
		t.Fatalf("hata: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "a3 ended with an error") {
		t.Fatalf("EN: %q", en)
	}
	// Uzun ileti harf ortasından kesilmez.
	body = list(wf("a4", "Failed", time.Hour, strings.Repeat("ş", 300)))
	if r = run(base + `}`); !strings.Contains(r.Message, strings.Repeat("ş", 200)+"…") || strings.Contains(r.Message, "\ufffd") {
		t.Fatalf("kesme: %+v", r)
	}
	// Bayat.
	body = list(wf("b1", "Succeeded", 30*time.Hour, ""))
	if r = run(base + `,"max_age_h":26}`); r.Up || !strings.Contains(r.Message, "en fazla 26 sa") {
		t.Fatalf("bayat: %+v", r)
	}
	if r = run(base + `}`); !r.Up {
		t.Fatalf("yaş kapalı: %+v", r)
	}
	// Boş liste (items yok) ve yalnız süren.
	body = `{"metadata":{"resourceVersion":"1"}}`
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "biten iş akışı yok") {
		t.Fatalf("boş: %+v", r)
	}
	body = list(wf("c", "Running", 0, ""))
	if r = run(base + `}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "no finished workflows") {
		t.Fatalf("süren: %+v", r)
	}
	// Kimlik.
	body = list(wf("d", "Succeeded", time.Hour, ""))
	ns := func(n string) string { return `{"url":"` + srv.URL + `","namespace":"` + n + `"` }
	if r = run(ns("ozel") + `}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "enter an access token") {
		t.Fatalf("kimliksiz: %+v", r)
	}
	if r = run(ns("ozel") + `,"token":"yanlis"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "check the token") {
		t.Fatalf("yanlış: %+v", r)
	}
	if r = run(ns("ozel") + `,"token":"Bearer tok"}`); !r.Up {
		t.Fatalf("Bearer önekli: %+v", r)
	}
	if r = run(ns("yasak") + `}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "no permission to list workflows in namespace yasak") {
		t.Fatalf("403: %+v", r)
	}
	if r = run(ns("yok") + `}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "not found (HTTP 404)") {
		t.Fatalf("404: %+v", r)
	}
	for n, want := range map[string]string{
		"bos": "does not look like", "html": "web page was returned", "tls": "with https://",
		"secici": "error (HTTP 400): unable to parse requirement",
	} {
		if r = run(ns(n) + `}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), want) {
			t.Fatalf("%s: %+v", n, r)
		}
	}
	if r = run(ns("yonlen") + `}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "redirect (HTTP 302)") {
		t.Fatalf("yönlendirme: %+v", r)
	}
}

func TestArgoWorkflowsNormalize(t *testing.T) {
	norm := func(s string) (ArgoWorkflowsConfig, error) {
		var c ArgoWorkflowsConfig
		raw, err := argoWorkflowsChecker{}.Normalize(json.RawMessage(s))
		if err == nil {
			json.Unmarshal(raw, &c)
		}
		return c, err
	}
	for in, want := range map[string]string{
		"https://argo.ornek.com":                                "https://argo.ornek.com",
		"https://argo.ornek.com/":                               "https://argo.ornek.com",
		"https://argo.ornek.com/workflows/argo?phase=Failed":    "https://argo.ornek.com",
		"https://ornek.com/argo/cron-workflows/argo/gece":       "https://ornek.com/argo",
		"https://ornek.com/argo/workflow-templates/argo/yedek/": "https://ornek.com/argo",
		"https://argo.ornek.com/login?redirect=x":               "https://argo.ornek.com",
		"https://ornek.com/argo/reports/isler":                  "https://ornek.com/argo",
		"https://ornek.com/argo/event-flow/isler":               "https://ornek.com/argo",
		"https://ornek.com/workflowsx":                          "https://ornek.com/workflowsx",
	} {
		c, err := norm(`{"url":"` + in + `","namespace":"argo"}`)
		if err != nil || c.URL != want {
			t.Fatalf("%q: %+v %v", in, c, err)
		}
	}
	if c, err := norm(`{"url":"https://x","namespace":"argo","token":"Bearer abc.def"}`); err != nil || c.Token != "abc.def" {
		t.Fatalf("Bearer öneki: %+v %v", c, err)
	}
	for _, bad := range []string{
		`{"url":"","namespace":"argo"}`, `{"url":"ftp://x","namespace":"argo"}`, `{"url":"https://u:p@x","namespace":"argo"}`,
		`{"url":"https://x","namespace":""}`, `{"url":"https://x","namespace":"Argo"}`, `{"url":"https://x","namespace":"a.b"}`,
		`{"url":"https://x","namespace":"argo","template":"A_b"}`, `{"url":"https://x","namespace":"argo","labels":"a=b;c"}`,
		`{"url":"https://x","namespace":"argo","token":"a b"}`, `{"url":"https://x","namespace":"argo","max_age_h":9000}`,
	} {
		if _, err := norm(bad); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}
