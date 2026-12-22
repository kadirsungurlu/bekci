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

func TestBuddyPipelineCheck(t *testing.T) {
	body := `{"executions":[]}`
	var lastQuery string
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/workspaces/acme/projects/web-app/pipelines/42/executions":
			lastQuery = r.URL.RawQuery
			w.Write([]byte(body))
		case "/workspaces/acme/projects/yasak/pipelines/42/executions":
			w.WriteHeader(http.StatusForbidden)
		case "/workspaces/acme/projects/html/pipelines/42/executions":
			w.Write([]byte(`<html></html>`))
		case "/workspaces/acme/projects/yon/pipelines/42/executions":
			http.Redirect(w, r, "/login", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := buddyPipelineChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return buddyPipelineChecker{}.Check(context.Background(), raw)
	}
	e := func(id int, st, branch, msg string, age time.Duration) string {
		fin := ""
		if age >= 0 {
			fin = time.Now().Add(-age).UTC().Format(time.RFC3339)
		}
		return fmt.Sprintf(`{"id":%d,"status":%q,"finish_date":%q,"branch":{"name":%q},"to_revision":{"message":%q}}`, id, st, fin, branch, msg)
	}
	list := func(xs ...string) string { return `{"executions":[` + strings.Join(xs, ",") + `]}` }
	base := `{"api_url":"` + srv.URL + `/","workspace":"acme","project":"web-app","pipeline":"42","token":"Bearer tok"`

	// Süren, durdurulan ve çalıştırılmayan geçilir; biten ilk başarılı.
	body = list(e(9, "INPROGRESS", "main", "", -1), e(8, "TERMINATED", "main", "", time.Minute), e(7, "NOT_EXECUTED", "main", "", time.Minute), e(6, "SUCCESSFUL", "main", "x", 2*time.Hour))
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "çalıştırma 6 başarılı") {
		t.Fatalf("başarılı: %+v", r)
	}
	if !strings.Contains(lastQuery, "per_page=30") {
		t.Fatalf("sorgu: %s", lastQuery)
	}
	if en := i18n.Message("en", r.Message); en != "Buddy: web-app #42 run 6 successful, 2 h ago" {
		t.Fatalf("en: %q", en)
	}
	// Durdurulan seçimli hata.
	if r := run(base + `,"terminated_down":true}`); r.Up || !strings.Contains(r.Message, "çalıştırma 8 durduruldu") {
		t.Fatalf("terminated_down: %+v", r)
	}
	// Başarısız + commit iletisinin ilk satırı; dal süzgeci.
	body = list(e(5, "FAILED", "dev", "dev hatası", time.Minute), e(4, "FAILED", "main", "Test kırıldı\nayrıntı", 30*time.Minute), e(3, "SUCCESSFUL", "main", "", time.Hour))
	r = run(base + `,"branch":"main"}`)
	if r.Up || !strings.Contains(r.Message, "(main) çalıştırma 4 başarısız") || !strings.HasSuffix(r.Message, ": Test kırıldı") {
		t.Fatalf("başarısız: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Buddy: web-app #42 (main) run 4 failed, 30 min ago: Test kırıldı" {
		t.Fatalf("en: %q", en)
	}
	// İletisiz başarısız.
	body = list(e(5, "FAILED", "dev", "", time.Minute))
	if r := run(base + `}`); r.Up || !strings.HasSuffix(r.Message, "önce") {
		t.Fatalf("iletisiz: %+v", r)
	}
	// Bayat.
	body = list(e(3, "SUCCESSFUL", "main", "", 30*time.Hour))
	if r := run(base + `,"max_age_h":26}`); r.Up || !strings.Contains(r.Message, "en fazla 26 sa") {
		t.Fatalf("bayat: %+v", r)
	}
	// Biten yok / boş.
	body = list(e(9, "ENQUEUED", "main", "", -1))
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "biten çalıştırma yok") {
		t.Fatalf("boş: %+v", r)
	}
	// Hatalar.
	cases := map[string]string{
		`,"token":"yanlis"}`:   "HTTP 401",
		`,"project":"yasak"}`: "HTTP 403",
		`,"project":"yok"}`:   "bulunamadı",
		`,"project":"html"}`:  "gibi görünmüyor",
		`,"project":"yon"}`:   "yönlendirme",
	}
	for k, want := range cases {
		cfg := strings.Replace(base, `"project":"web-app",`, "", 1)
		if strings.Contains(k, "token") {
			cfg = strings.Replace(base, `,"token":"Bearer tok"`, "", 1)
		}
		r := run(cfg + k)
		if r.Up || !strings.Contains(r.Message, want) {
			t.Fatalf("%s: %+v", k, r)
		}
		if en := i18n.Message("en", r.Message); en == r.Message {
			t.Fatalf("çeviri yok: %q", r.Message)
		}
	}
}

func TestBuddyPipelineNormalize(t *testing.T) {
	raw, err := buddyPipelineChecker{}.Normalize(json.RawMessage(`{"pipeline":"https://app.buddy.works/acme/web-app/pipelines/pipeline/123","token":"t"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c BuddyPipelineConfig
	json.Unmarshal(raw, &c)
	if c.APIURL != buddyAPIDefault || c.Workspace != "acme" || c.Project != "web-app" || c.Pipeline != "123" {
		t.Fatalf("%+v", c)
	}
	if got := (buddyPipelineChecker{}).Target(raw); got != "acme/web-app #123" {
		t.Fatalf("target %q", got)
	}
	raw, _ = buddyPipelineChecker{}.Normalize(json.RawMessage(`{"api_url":"https://buddy.example.com/api/workspaces/acme","workspace":"acme","project":"p","pipeline":"1","token":"t"}`))
	json.Unmarshal(raw, &c)
	if c.APIURL != "https://buddy.example.com/api" {
		t.Fatalf("api %q", c.APIURL)
	}
	for _, s := range []string{
		`{"workspace":"acme","project":"p","pipeline":"1"}`,
		`{"workspace":"acme","project":"p","pipeline":"abc","token":"t"}`,
		`{"workspace":"","project":"p","pipeline":"1","token":"t"}`,
		`{"workspace":"a/b","project":"p","pipeline":"1","token":"t"}`,
		`{"workspace":"acme","project":"p","pipeline":"1","token":"a b"}`,
		`{"api_url":"ftp://x","workspace":"acme","project":"p","pipeline":"1","token":"t"}`,
		`{"workspace":"acme","project":"p","pipeline":"1","token":"t","max_age_h":-1}`,
		`{"workspace":"acme","project":"p","pipeline":"1","token":"t","branch":"a b"}`,
	} {
		if _, err := (buddyPipelineChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", s)
		}
	}
}
