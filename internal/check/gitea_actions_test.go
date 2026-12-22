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

func TestGiteaActionsCheck(t *testing.T) {
	body := ""
	var lastQuery, lastAuth string
	h := func(w http.ResponseWriter, r *http.Request) {
		lastAuth = r.Header.Get("Authorization")
		if lastAuth != "" && lastAuth != "token gt_ok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		lastQuery = r.URL.RawQuery
		switch r.URL.Path {
		case "/api/v1/repos/acme/web/actions/runs", "/git/api/v1/repos/acme/web/actions/runs":
			w.Write([]byte(body))
		case "/api/v1/repos/acme/yasak/actions/runs":
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"message":"token does not have at least one of required scope(s)"}`))
		case "/api/v1/repos/acme/html/actions/runs":
			w.Write([]byte(`<html></html>`))
		case "/api/v1/repos/acme/yon/actions/runs":
			http.Redirect(w, r, "/user/login", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := giteaActionsChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return giteaActionsChecker{}.Check(context.Background(), raw)
	}
	ts := func(d time.Duration) string { return time.Now().Add(-d).UTC().Format(time.RFC3339) }
	// Gitea biçimi
	gr := func(id int, wf, br, st, conc string, age time.Duration) string {
		return `{"id":` + jsonInt(id) + `,"run_number":` + jsonInt(id) + `,"display_title":"t","path":"` + wf + `@refs/heads/` + br + `","head_branch":"` + br + `","status":"` + st + `","conclusion":"` + conc + `","completed_at":"` + ts(age) + `"}`
	}
	// Forgejo biçimi
	fr := func(id int, wf, br, st string, age time.Duration) string {
		return `{"id":` + jsonInt(id) + `,"index_in_repo":` + jsonInt(id) + `,"title":"t","workflow_id":"` + wf + `","prettyref":"` + br + `","ref":"refs/heads/` + br + `","status":"` + st + `","stopped":"` + ts(age) + `","updated":"` + ts(age) + `"}`
	}
	list := func(rs ...string) string {
		return `{"total_count":` + jsonInt(len(rs)) + `,"workflow_runs":[` + strings.Join(rs, ",") + `]}`
	}
	base := `"url":"` + srv.URL + `/","owner":"acme","repo":"web"`

	body = list(gr(41, "ci.yml", "main", "completed", "success", 2*time.Hour))
	r := run(`{` + base + `,"workflow":".gitea/workflows/ci.yml","branch":"main","token":"gt_ok"}`)
	if !r.Up || r.Message != "Gitea Actions: ci.yml #41 (main) sonuç success, 2 sa önce" {
		t.Fatalf("başarılı: %+v", r)
	}
	if !strings.Contains(lastQuery, "branch=main") || lastAuth != "token gt_ok" {
		t.Fatalf("sorgu/kimlik: %s %s", lastQuery, lastAuth)
	}

	// süren yok sayılır, başka iş akışı ve dal süzülür, en yeni kimlik önce
	body = list(
		gr(40, "ci.yml", "main", "completed", "success", 5*time.Hour),
		gr(44, "ci.yml", "main", "in_progress", "", time.Minute),
		gr(43, "deploy.yml", "main", "completed", "failure", time.Hour),
		gr(42, "ci.yml", "dev", "completed", "failure", time.Hour),
		gr(41, "ci.yml", "main", "completed", "failure", 3*time.Hour),
	)
	r = run(`{` + base + `,"workflow":"ci.yml","branch":"main"}`)
	if r.Up || r.Message != "Gitea Actions: ci.yml #41 (main) başarısız: failure, 3 sa önce" {
		t.Fatalf("başarısız: %+v", r)
	}
	// süzgeçsiz: en yeni biten #43 deploy.yml
	r = run(`{` + base + `}`)
	if r.Up || !strings.Contains(r.Message, "deploy.yml #43 (main) başarısız") {
		t.Fatalf("süzgeçsiz: %+v", r)
	}

	// iptal: kapalıyken geçilir, açıkken hata
	body = list(gr(51, "ci.yml", "main", "completed", "cancelled", time.Hour), gr(50, "ci.yml", "main", "completed", "success", 2*time.Hour))
	if r = run(`{` + base + `}`); !r.Up || !strings.Contains(r.Message, "#50") {
		t.Fatalf("iptal geçilmeli: %+v", r)
	}
	if r = run(`{` + base + `,"cancelled_down":true}`); r.Up || !strings.Contains(r.Message, "#51 (main) başarısız: cancelled") {
		t.Fatalf("iptal hata: %+v", r)
	}

	// bayat
	body = list(gr(60, "ci.yml", "main", "completed", "success", 30*time.Hour))
	if r = run(`{` + base + `,"max_age_h":26}`); r.Up || r.Message != "Gitea Actions: ci.yml #60 (main) son çalışma 30 sa önce, en fazla 26 sa olmalı" {
		t.Fatalf("bayat: %+v", r)
	}

	// Forgejo biçimi + alt yol + /api/v1 sonekli adres
	body = list(fr(7, "ci.yml", "main", "running", time.Minute), fr(6, "ci.yml", "main", "failure", 90*time.Minute), fr(5, "ci.yml", "main", "success", 3*time.Hour))
	r = run(`{"url":"` + srv.URL + `/git/api/v1","owner":"acme","repo":"web.git","workflow":"ci.yml"}`)
	if r.Up || r.Message != "Gitea Actions: ci.yml #6 (main) başarısız: failure, 1 sa önce" {
		t.Fatalf("forgejo: %+v", r)
	}

	// boş liste, null
	body = `{"total_count":0,"workflow_runs":null}`
	if r = run(`{` + base + `}`); r.Up || r.Message != "Gitea Actions: tamamlanmış çalışma yok" {
		t.Fatalf("boş: %+v", r)
	}

	for cfg, want := range map[string]string{
		`"url":"` + srv.URL + `","owner":"acme","repo":"yok"`:                   "Actions çalışma API'sini desteklemiyor",
		`"url":"` + srv.URL + `","owner":"acme","repo":"yasak"`:                 "Gitea erişimi reddetti (HTTP 403): token does not have",
		`"url":"` + srv.URL + `","owner":"acme","repo":"html"`:                  "Gitea API yanıtı okunamadı",
		`"url":"` + srv.URL + `","owner":"acme","repo":"yon"`:                   "Gitea API yönlendirdi (HTTP 302 -> /user/login)",
		`"url":"` + srv.URL + `","owner":"acme","repo":"web","token":"gt_kotu"`: "Gitea belirteci reddedildi (HTTP 401)",
	} {
		if r = run(`{` + cfg + `}`); r.Up || !strings.Contains(r.Message, want) {
			t.Fatalf("%s: %+v", want, r)
		}
	}

	for _, bad := range []string{
		`{"owner":"a","repo":"b"}`,
		`{"url":"ftp://x","owner":"a","repo":"b"}`,
		`{"url":"https://u:p@x","owner":"a","repo":"b"}`,
		`{"url":"https://x","owner":"a/b","repo":"b"}`,
		`{"url":"https://x","owner":"a","repo":".."}`,
		`{"url":"https://x","owner":"a","repo":"b","workflow":"ci.txt"}`,
		`{"url":"https://x","owner":"a","repo":"b","branch":"a b"}`,
		`{"url":"https://x","owner":"a","repo":"b","token":"a b"}`,
		`{"url":"https://x","owner":"a","repo":"b","max_age_h":-1}`,
	} {
		if _, err := (giteaActionsChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
	raw, _ := giteaActionsChecker{}.Normalize(json.RawMessage(`{"url":"https://git.ornek.com/","owner":"acme","repo":"web","workflow":"ci.yml","branch":"refs/heads/main"}`))
	if got := (giteaActionsChecker{}).Target(raw); got != "git.ornek.com acme/web ci.yml@main" {
		t.Fatalf("hedef: %s", got)
	}

	en := i18n.Message("en", "Gitea Actions: ci.yml #6 (main) başarısız: failure, 1 sa önce")
	if en != "Gitea Actions: ci.yml #6 (main) failed: failure, 1 h ago" {
		t.Fatalf("EN: %s", en)
	}
}
