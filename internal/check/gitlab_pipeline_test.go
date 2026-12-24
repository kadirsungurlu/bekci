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

// Dal boşken çekme isteği ve iş yükü boru hatları projenin durumu sayılmaz.
func TestGitLabPipelineRefs(t *testing.T) {
	var q string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q = r.URL.RawQuery
		if r.URL.Path == "/api/v4/projects/acme/eski/pipelines" {
			w.Header().Set("Location", "/api/v4/projects/7/pipelines")
			w.WriteHeader(http.StatusMovedPermanently)
			return
		}
		if r.URL.Query().Get("ref") == "yok" {
			w.Write([]byte(`[]`))
			return
		}
		at := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
		w.Write([]byte(`[{"id":3,"iid":3,"status":"failed","ref":"refs/merge-requests/9/head","updated_at":"` + at + `"},
			{"id":2,"iid":2,"status":"failed","ref":"refs/workloads/abc","updated_at":"` + at + `"},
			{"id":1,"iid":1,"status":"success","ref":"main","updated_at":"` + at + `"}]`))
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := gitlabPipelineChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return gitlabPipelineChecker{}.Check(context.Background(), raw)
	}
	// Yapıştırılan sayfa adresi sunucu ve proje yoluna ayrılır.
	r := run(`{"project":"` + srv.URL + `/acme/web/-/pipelines?page=2"}`)
	if !r.Up || !strings.Contains(r.Message, "#1 (main)") || !strings.Contains(q, "per_page=100") {
		t.Fatalf("refs/ geçilmedi: %+v %s", r, q)
	}
	r = run(`{"url":"` + srv.URL + `","project":"acme/web","ref":"yok"}`)
	if r.Up || r.Message != "GitLab: yok için biten boru hattı yok" {
		t.Fatalf("olmayan dal: %+v", r)
	}
	r = run(`{"url":"` + srv.URL + `","project":"acme/eski"}`)
	if r.Up || !strings.Contains(r.Message, "taşınmış") {
		t.Fatalf("taşınmış: %+v", r)
	}
	for _, m := range []string{"GitLab: yok için biten boru hattı yok", r.Message} {
		if en := i18n.Message("en", m); en == m {
			t.Fatalf("çevirisiz: %q", m)
		}
	}
}

func TestGitLabProjeYapistir(t *testing.T) {
	for _, c := range [][4]string{
		{"", "acme/web", "", "acme/web"},
		{"", "https://gitlab.com/a/b/c.git", "https://gitlab.com", "a/b/c"},
		{"https://ornek.com/gitlab", "https://ornek.com/gitlab/a/b/-/pipelines", "https://ornek.com/gitlab", "a/b"},
		{"https://baska.com", "https://gitlab.com/a/b", "https://baska.com", "https://gitlab.com/a/b"},
	} {
		if u, p := gitlabProjeYapistir(c[0], c[1]); u != c[2] || p != c[3] {
			t.Fatalf("%q %q -> %q %q", c[0], c[1], u, p)
		}
	}
}
