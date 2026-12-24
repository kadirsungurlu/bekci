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

func TestGitHubWorkflowCheck(t *testing.T) {
	body := ""
	var lastQuery string
	h := func(w http.ResponseWriter, r *http.Request) {
		if a := r.Header.Get("Authorization"); a != "" && a != "Bearer ghp_ok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		lastQuery = r.URL.RawQuery
		switch r.URL.Path {
		case "/repos/acme/web/actions/workflows/ci.yml/runs", "/api/v3/repos/acme/web/actions/workflows/123/runs":
			w.Write([]byte(body))
		case "/repos/acme/sinir/actions/workflows/ci.yml/runs":
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"message":"API rate limit exceeded"}`))
		case "/repos/acme/html/actions/workflows/ci.yml/runs":
			w.Write([]byte(`<html></html>`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := githubWorkflowChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return githubWorkflowChecker{}.Check(context.Background(), raw)
	}
	ts := func(d time.Duration) string { return time.Now().Add(-d).UTC().Format(time.RFC3339) }
	runJSON := func(n int, conc string, age time.Duration) string {
		return `{"name":"CI","run_number":` + jsonInt(n) + `,"head_branch":"main","status":"completed","conclusion":"` + conc + `","updated_at":"` + ts(age) + `"}`
	}
	list := func(rs ...string) string {
		return `{"total_count":` + jsonInt(len(rs)) + `,"workflow_runs":[` + strings.Join(rs, ",") + `]}`
	}
	base := `"api_url":"` + srv.URL + `","owner":"acme","repo":"web","workflow":".github/workflows/ci.yml"`

	body = list(runJSON(42, "success", 2*time.Hour))
	r := run(`{` + base + `,"branch":"main","token":"ghp_ok"}`)
	if !r.Up || r.Message != "GitHub Actions: CI #42 (main) sonuç success, 2 sa önce" {
		t.Fatalf("başarılı: %+v", r)
	}
	if !strings.Contains(lastQuery, "branch=main") || !strings.Contains(lastQuery, "status=completed") {
		t.Fatalf("sorgu: %s", lastQuery)
	}
	if en := i18n.Message("en", r.Message); en != "GitHub Actions: CI #42 (main) result success, 2 h ago" {
		t.Fatalf("EN: %q", en)
	}

	body = list(runJSON(43, "failure", 5*time.Minute), runJSON(42, "success", time.Hour))
	r = run(`{` + base + `}`)
	if r.Up || r.Message != "GitHub Actions: CI #43 (main) başarısız: failure, 5 dk önce" {
		t.Fatalf("başarısız: %+v", r)
	}
	if strings.Contains(lastQuery, "branch=") {
		t.Fatalf("dal yokken sorgu: %s", lastQuery)
	}
	if en := i18n.Message("en", r.Message); en != "GitHub Actions: CI #43 (main) failed: failure, 5 min ago" {
		t.Fatalf("EN: %q", en)
	}

	// Atlanan ve iptal edilenler geçilir; cancelled_down açıkken iptal başarısız.
	body = list(runJSON(45, "skipped", time.Minute), runJSON(44, "cancelled", 2*time.Minute), runJSON(43, "timed_out", 3*time.Hour))
	if r = run(`{` + base + `}`); r.Up || !strings.Contains(r.Message, "#43 (main) başarısız: timed_out") {
		t.Fatalf("iptal geçilir: %+v", r)
	}
	if r = run(`{` + base + `,"cancelled_down":true}`); r.Up || !strings.Contains(r.Message, "#44 (main) başarısız: cancelled") {
		t.Fatalf("iptal başarısız: %+v", r)
	}

	// Onay bekleyen fork çalışması geçilir; dal verilince fork'un aynı adlı
	// dalından (ya da silinmiş fork'tan) gelen çalışma sayılmaz.
	forkRun := func(n int, head string) string {
		return strings.Replace(runJSON(n, "failure", time.Minute), "{", `{"repository":{"id":1},"head_repository":`+head+`,`, 1)
	}
	body = list(runJSON(48, "action_required", time.Minute), forkRun(47, "null"), forkRun(46, `{"id":2}`), runJSON(45, "success", time.Hour))
	if r = run(`{` + base + `,"branch":"main"}`); !r.Up || !strings.Contains(r.Message, "#45 (main) sonuç success") {
		t.Fatalf("fork: %+v", r)
	}
	if r = run(`{` + base + `}`); r.Up || !strings.Contains(r.Message, "#47") {
		t.Fatalf("dalsız fork: %+v", r)
	}
	body = list(forkRun(47, "null"))
	if r = run(`{` + base + `,"branch":"main"}`); r.Up || r.Message != "GitHub Actions: main dalında tamamlanmış çalışma yok" {
		t.Fatalf("yalnız fork: %+v", r)
	}

	// Bayat.
	body = list(runJSON(42, "success", 72*time.Hour))
	r = run(`{` + base + `,"max_age_h":26}`)
	if r.Up || r.Message != "GitHub Actions: CI #42 (main) son çalışma 3 gün önce, en fazla 26 sa olmalı" {
		t.Fatalf("bayat: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "GitHub Actions: CI #42 (main) last run 3 days ago, at most 26 h allowed" {
		t.Fatalf("EN: %q", en)
	}

	body = list()
	if r = run(`{` + base + `}`); r.Up || r.Message != "GitHub Actions: tamamlanmış çalışma yok" {
		t.Fatalf("boş: %+v", r)
	}

	// GHES + sayısal kimlik.
	body = list(runJSON(7, "success", time.Minute))
	if r = run(`{"api_url":"` + srv.URL + `/api/v3/","owner":"acme","repo":"web","workflow":"123"}`); !r.Up {
		t.Fatalf("GHES: %+v", r)
	}

	if r = run(`{` + base + `,"token":"ghp_kotu"}`); r.Up || r.Message != "GitHub belirteci reddedildi (HTTP 401)" {
		t.Fatalf("401: %+v", r)
	}
	if r = run(`{"api_url":"` + srv.URL + `","owner":"acme","repo":"yok","workflow":"ci.yml"}`); r.Up || !strings.Contains(r.Message, "iş akışı bulunamadı") {
		t.Fatalf("404: %+v", r)
	}
	if r = run(`{"api_url":"` + srv.URL + `","owner":"acme","repo":"sinir","workflow":"ci.yml"}`); r.Up || !strings.Contains(r.Message, "rate limit") {
		t.Fatalf("403: %+v", r)
	}
	if r = run(`{"api_url":"` + srv.URL + `","owner":"acme","repo":"html","workflow":"ci.yml"}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("html: %+v", r)
	}
}

func TestGitHubWorkflowNormalize(t *testing.T) {
	bad := []string{
		`{"repo":"web","workflow":"ci.yml"}`,
		`{"owner":"acme","workflow":"ci.yml"}`,
		`{"owner":"acme","repo":"web"}`,
		`{"owner":"acme","repo":"web","workflow":"ci.txt"}`,
		`{"owner":"acme","repo":"web","workflow":"ci.yml","branch":"a..b"}`,
		`{"owner":"acme","repo":"web","workflow":"ci.yml","max_age_h":-1}`,
		`{"owner":"acme","repo":"web","workflow":"ci.yml","api_url":"ftp://x"}`,
		`{"owner":"acme","repo":"web","workflow":"ci.yml","token":"a b"}`,
	}
	for _, b := range bad {
		if _, err := (githubWorkflowChecker{}).Normalize(json.RawMessage(b)); err == nil {
			t.Errorf("kabul edilmemeliydi: %s", b)
		}
	}
	raw, err := githubWorkflowChecker{}.Normalize(json.RawMessage(`{"owner":"acme","repo":"web","workflow":" .github/workflows/Deploy.yaml ","branch":"release/1.2"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := (githubWorkflowChecker{}).Target(raw); got != "acme/web Deploy.yaml@release/1.2" {
		t.Fatalf("hedef: %q", got)
	}
	if !strings.Contains(string(raw), `"api_url":"https://api.github.com"`) {
		t.Fatalf("varsayılan adres: %s", raw)
	}
}
func jsonInt(n int) string { b, _ := json.Marshal(n); return string(b) }
