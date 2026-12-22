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

func TestBitriseBuildCheck(t *testing.T) {
	body := `{"data":[]}`
	var lastQuery string
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v0.1/apps/abc123/builds":
			lastQuery = r.URL.RawQuery
			w.Write([]byte(body))
		case "/v0.1/apps/yasak/builds":
			w.WriteHeader(http.StatusForbidden)
		case "/v0.1/apps/html/builds":
			w.Write([]byte(`<html></html>`))
		case "/v0.1/apps/yonlen/builds":
			http.Redirect(w, r, "/login", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := bitriseBuildChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return bitriseBuildChecker{}.Check(context.Background(), raw)
	}
	b := func(n, status int, br, wf, msg string, pr int, age time.Duration) string {
		fin := "null"
		if age >= 0 {
			fin = `"` + time.Now().Add(-age).UTC().Format(time.RFC3339) + `"`
		}
		return fmt.Sprintf(`{"build_number":%d,"status":%d,"branch":%q,"triggered_workflow":%q,"commit_message":%q,"abort_reason":"elle","finished_at":%s,"pull_request_id":%d}`, n, status, br, wf, msg, fin, pr)
	}
	list := func(xs ...string) string { return `{"data":[` + strings.Join(xs, ",") + `],"paging":{}}` }
	base := `{"api_url":"` + srv.URL + `","app":"abc123","token":"tok"`

	// Süren geçilir; biten ilk derleme başarılı.
	body = list(b(9, 0, "main", "primary", "", 0, -1), b(8, 1, "main", "primary", "ok", 0, 2*time.Hour))
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "abc123 #8 sonuç success") {
		t.Fatalf("başarılı: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Bitrise: abc123 #8 result success, 2 h ago" {
		t.Fatalf("EN: %q", en)
	}
	if !strings.Contains(lastQuery, "limit=30") || strings.Contains(lastQuery, "branch=") || strings.Contains(lastQuery, "workflow=") {
		t.Fatalf("sorgu: %s", lastQuery)
	}

	// Başarısız + ileti ilk satırı; çekme isteği, başka dal ve iş akışı geçilir.
	body = list(b(13, 2, "main", "primary", "pr", 7, time.Minute), b(12, 2, "dev", "primary", "dev", 0, time.Minute),
		b(11, 2, "main", "deploy", "deploy", 0, time.Minute),
		b(10, 2, "main", "primary", "Testler kırıldı\nayrıntı", 0, 30*time.Minute), b(9, 1, "main", "primary", "", 0, time.Hour))
	r = run(base + `,"branch":"main","workflow":"primary"}`)
	if r.Up || !strings.Contains(r.Message, "abc123/primary (main) #10 başarısız: failed, 30 dk önce: Testler kırıldı") {
		t.Fatalf("başarısız: %+v", r)
	}
	if !strings.Contains(lastQuery, "branch=main") || !strings.Contains(lastQuery, "workflow=primary") {
		t.Fatalf("süzgeç sorgusu: %s", lastQuery)
	}
	if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "Bitrise: abc123/primary (main) #10 failed: failed, 30 min ago") {
		t.Fatalf("EN: %q", en)
	}

	// Durdurulan (3 ve 4): kapalıyken geçilir, açıkken hata.
	body = list(b(6, 4, "main", "primary", "", 0, time.Minute), b(5, 3, "main", "primary", "", 0, time.Minute), b(4, 1, "main", "primary", "", 0, time.Hour))
	if r = run(base + `}`); !r.Up || !strings.Contains(r.Message, "#4") {
		t.Fatalf("durdurulan geçilir: %+v", r)
	}
	if r = run(base + `,"aborted_down":true}`); r.Up || !strings.Contains(r.Message, "#6 başarısız: aborted") || !strings.Contains(r.Message, "elle") {
		t.Fatalf("aborted_down: %+v", r)
	}

	// Bayat.
	body = list(b(3, 1, "main", "primary", "", 0, 30*time.Hour))
	if r = run(base + `,"max_age_h":26}`); r.Up || !strings.Contains(r.Message, "en fazla 26 sa") {
		t.Fatalf("bayat: %+v", r)
	}

	// Boş.
	body = `{"data":[]}`
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "biten derleme yok") {
		t.Fatalf("boş: %+v", r)
	}

	// Hatalar.
	cases := map[string]string{
		`{"api_url":"` + srv.URL + `","app":"abc123","token":"yanlis"}`:           "HTTP 401",
		`{"api_url":"` + srv.URL + `","app":"yasak","token":"tok"}`:               "HTTP 403",
		`{"api_url":"` + srv.URL + `","app":"yok","token":"tok"}`:                 "bulunamadı",
		`{"api_url":"` + srv.URL + `","app":"html","token":"tok"}`:                "gibi görünmüyor",
		`{"api_url":"` + srv.URL + `","app":"yonlen","token":"tok"}`:              "yönlendirme",
		`{"api_url":"` + srv.URL + `/v0.1/","app":"abc123","token":"Bearer tok"}`: "biten derleme yok",
	}
	for cfg, want := range cases {
		if r = run(cfg); !strings.Contains(r.Message, want) {
			t.Fatalf("%s: %+v", cfg, r)
		}
	}
	body = `[]`
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "gibi görünmüyor") {
		t.Fatalf("dizi yanıt: %+v", r)
	}
}

func TestBitriseBuildNormalize(t *testing.T) {
	raw, err := bitriseBuildChecker{}.Normalize(json.RawMessage(`{"app":"https://app.bitrise.io/app/9a1b2c3d/workflow_editor","token":"t","workflow":"primary"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c BitriseBuildConfig
	json.Unmarshal(raw, &c)
	if c.App != "9a1b2c3d" || c.APIURL != bitriseAPIDefault {
		t.Fatalf("adres: %+v", c)
	}
	if got := (bitriseBuildChecker{}).Target(raw); got != "9a1b2c3d/primary" {
		t.Fatalf("hedef: %q", got)
	}
	bad := []string{
		`{"app":"abc"}`,
		`{"app":"","token":"t"}`,
		`{"app":"a b","token":"t"}`,
		`{"app":"a/b","token":"t"}`,
		`{"app":"abc","token":"t","branch":"a b"}`,
		`{"app":"abc","token":"t","workflow":"a b"}`,
		`{"app":"abc","token":"t","max_age_h":9000}`,
		`{"api_url":"ftp://x","app":"abc","token":"t"}`,
	}
	for _, s := range bad {
		if _, err := (bitriseBuildChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", s)
		}
	}
}
