package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestGitLabPipelineCheck(t *testing.T) {
	body := ""
	var lastQuery, lastPath string
	h := func(w http.ResponseWriter, r *http.Request) {
		if a := r.Header.Get("PRIVATE-TOKEN"); a != "" && a != "glpat-ok" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"message":"401 Unauthorized"}`))
			return
		}
		lastQuery, lastPath = r.URL.RawQuery, r.URL.EscapedPath()
		switch r.URL.Path {
		case "/api/v4/projects/acme/web/pipelines", "/gitlab/api/v4/projects/42/pipelines":
			w.Write([]byte(body))
		case "/api/v4/projects/acme/sinir/pipelines":
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"message":"403 Forbidden"}`))
		case "/api/v4/projects/acme/html/pipelines":
			w.Write([]byte(`<html></html>`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := gitlabPipelineChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return gitlabPipelineChecker{}.Check(context.Background(), raw)
	}
	ts := func(d time.Duration) string { return time.Now().Add(-d).UTC().Format(time.RFC3339) }
	pj := func(n int, st string, age time.Duration) string {
		return `{"id":` + jsonInt(1000+n) + `,"iid":` + jsonInt(n) + `,"status":"` + st + `","ref":"main","updated_at":"` + ts(age) + `"}`
	}
	list := func(ps ...string) string { return `[` + strings.Join(ps, ",") + `]` }
	base := `"url":"` + srv.URL + `/api/v4/","project":"acme/web"`

	body = list(pj(42, "success", 2*time.Hour))
	r := run(`{` + base + `,"ref":"main","token":"glpat-ok"}`)
	if !r.Up || r.Message != "GitLab boru hattı #42 (main) sonuç success, 2 sa önce" {
		t.Fatalf("başarılı: %+v", r)
	}
	if !strings.Contains(lastQuery, "ref=main") || !strings.Contains(lastQuery, "scope=finished") || lastPath != "/api/v4/projects/acme%2Fweb/pipelines" {
		t.Fatalf("istek: %s %s", lastPath, lastQuery)
	}
	if en := i18n.Message("en", r.Message); en != "GitLab pipeline #42 (main) result success, 2 h ago" {
		t.Fatalf("EN: %q", en)
	}

	body = list(pj(43, "failed", 5*time.Minute), pj(42, "success", time.Hour))
	r = run(`{` + base + `}`)
	if r.Up || r.Message != "GitLab boru hattı #43 (main) başarısız: failed, 5 dk önce" {
		t.Fatalf("başarısız: %+v", r)
	}
	if strings.Contains(lastQuery, "ref=") {
		t.Fatalf("ref yokken sorgu: %s", lastQuery)
	}
	if en := i18n.Message("en", r.Message); en != "GitLab pipeline #43 (main) failed: failed, 5 min ago" {
		t.Fatalf("EN: %q", en)
	}

	// Atlanan ve iptal edilenler geçilir; canceled_down açıkken iptal başarısız.
	body = list(pj(45, "skipped", time.Minute), pj(44, "canceled", 2*time.Minute), pj(43, "success", 3*time.Hour))
	if r = run(`{` + base + `}`); !r.Up || !strings.Contains(r.Message, "#43 (main) sonuç success") {
		t.Fatalf("iptal geçilir: %+v", r)
	}
	if r = run(`{` + base + `,"canceled_down":true}`); r.Up || !strings.Contains(r.Message, "#44 (main) başarısız: canceled") {
		t.Fatalf("iptal başarısız: %+v", r)
	}

	body = list(pj(42, "success", 72*time.Hour))
	r = run(`{` + base + `,"max_age_h":26}`)
	if r.Up || r.Message != "GitLab boru hattı #42 (main) son çalışma 3 gün önce, en fazla 26 sa olmalı" {
		t.Fatalf("bayat: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "GitLab pipeline #42 (main) last run 3 days ago, at most 26 h allowed" {
		t.Fatalf("EN: %q", en)
	}

	body = list()
	if r = run(`{` + base + `}`); r.Up || r.Message != "GitLab: biten boru hattı yok" {
		t.Fatalf("boş: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "GitLab: no finished pipelines" {
		t.Fatalf("EN: %q", en)
	}

	// Yol öneki + sayısal kimlik.
	body = list(pj(7, "success", time.Minute))
	if r = run(`{"url":"` + srv.URL + `/gitlab","project":"42"}`); !r.Up {
		t.Fatalf("önek: %+v", r)
	}

	if r = run(`{` + base + `,"token":"glpat-kotu"}`); r.Up || r.Message != "GitLab belirteci reddedildi (HTTP 401)" {
		t.Fatalf("401: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","project":"acme/yok"}`); r.Up || r.Message != "GitLab: proje bulunamadı veya belirtecin erişimi yok" {
		t.Fatalf("404: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "GitLab: project not found, or the token has no access" {
		t.Fatalf("EN: %q", en)
	}
	if r = run(`{"url":"` + srv.URL + `","project":"acme/sinir"}`); r.Up || !strings.Contains(r.Message, "403 Forbidden") {
		t.Fatalf("403: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","project":"acme/html"}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("html: %+v", r)
	}
}

func TestGitLabPipelineNormalize(t *testing.T) {
	bad := []string{
		`{}`,
		`{"project":"../x"}`,
		`{"project":"a b"}`,
		`{"project":"acme/web","ref":"a..b"}`,
		`{"project":"acme/web","max_age_h":-1}`,
		`{"project":"acme/web","url":"ftp://x"}`,
		`{"project":"acme/web","token":"a b"}`,
	}
	for _, b := range bad {
		if _, err := (gitlabPipelineChecker{}).Normalize(json.RawMessage(b)); err == nil {
			t.Errorf("kabul edilmemeliydi: %s", b)
		}
	}
	raw, err := gitlabPipelineChecker{}.Normalize(json.RawMessage(`{"project":" /acme/web/ ","ref":"release/1.2"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := (gitlabPipelineChecker{}).Target(raw); got != "gitlab.com/acme/web@release/1.2" {
		t.Fatalf("hedef: %q", got)
	}
}
