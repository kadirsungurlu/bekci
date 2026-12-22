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

func TestCodemagicBuildCheck(t *testing.T) {
	body := `{"builds":[]}`
	var lastQuery string
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-auth-token") != "tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/builds" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.URL.Query().Get("appId") {
		case "abc123":
			lastQuery = r.URL.RawQuery
			w.Write([]byte(body))
		case "yasak":
			w.WriteHeader(http.StatusForbidden)
		case "html":
			w.Write([]byte(`<html></html>`))
		case "yonlen":
			http.Redirect(w, r, "/login", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := codemagicBuildChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return codemagicBuildChecker{}.Check(context.Background(), raw)
	}
	// Codemagic zamanı "+0000" biçiminde.
	b := func(n int, status, br, wf, msg, commit string, pr bool, age time.Duration) string {
		fin := ""
		if age >= 0 {
			fin = time.Now().Add(-age).UTC().Format("2006-01-02T15:04:05.000-0700")
		}
		prv := "null"
		if pr {
			prv = `{"number":7}`
		}
		return fmt.Sprintf(`{"index":%d,"status":%q,"branch":%q,"fileWorkflowId":%q,"workflowId":"5f00","message":%q,"commit":{"commitMessage":%q},"finishedAt":%q,"pullRequest":%s}`, n, status, br, wf, msg, commit, fin, prv)
	}
	list := func(xs ...string) string { return `{"applications":[],"builds":[` + strings.Join(xs, ",") + `]}` }
	base := `{"api_url":"` + srv.URL + `","app":"abc123","token":"tok"`

	// Süren geçilir; biten ilk derleme başarılı.
	body = list(b(9, "building", "main", "ios", "", "", false, -1), b(8, "finished", "main", "ios", "", "ok", false, 2*time.Hour))
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "abc123 #8 sonuç success") {
		t.Fatalf("başarılı: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Codemagic: abc123 #8 result success, 2 h ago" {
		t.Fatalf("EN: %q", en)
	}
	if lastQuery != "appId=abc123" {
		t.Fatalf("sorgu: %s", lastQuery)
	}

	// Başarısız + hata iletisi; çekme isteği, başka dal ve iş akışı geçilir.
	body = list(b(13, "failed", "main", "ios", "", "pr", true, time.Minute), b(12, "failed", "dev", "ios", "", "dev", false, time.Minute),
		b(11, "failed", "main", "android", "", "a", false, time.Minute),
		b(10, "failed", "main", "ios", "Build failed :|\nStep 3", "commit", false, 30*time.Minute), b(9, "finished", "main", "ios", "", "", false, time.Hour))
	r = run(base + `,"branch":"main","workflow":"ios"}`)
	if r.Up || !strings.Contains(r.Message, "abc123/ios (main) #10 başarısız: failed, 30 dk önce: Build failed :|") {
		t.Fatalf("başarısız: %+v", r)
	}
	if !strings.Contains(lastQuery, "branch=main") || !strings.Contains(lastQuery, "workflowId=ios") {
		t.Fatalf("süzgeç sorgusu: %s", lastQuery)
	}
	if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "Codemagic: abc123/ios (main) #10 failed: failed, 30 min ago") {
		t.Fatalf("EN: %q", en)
	}
	// timeout da hata; ileti yoksa commit iletisi.
	body = list(b(5, "timeout", "main", "ios", "", "Sürüm 2\nx", false, time.Minute))
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "#5 başarısız: timeout") || !strings.Contains(r.Message, "Sürüm 2") {
		t.Fatalf("timeout: %+v", r)
	}

	// İptal: kapalıyken geçilir, açıkken hata; skipped hep geçilir.
	body = list(b(6, "canceled", "main", "ios", "", "", false, time.Minute), b(5, "skipped", "main", "ios", "", "", false, time.Minute), b(4, "finished", "main", "ios", "", "", false, time.Hour))
	if r = run(base + `}`); !r.Up || !strings.Contains(r.Message, "#4") {
		t.Fatalf("iptal geçilir: %+v", r)
	}
	if r = run(base + `,"canceled_down":true}`); r.Up || !strings.Contains(r.Message, "#6 başarısız: canceled") {
		t.Fatalf("canceled_down: %+v", r)
	}

	// Bayat.
	body = list(b(3, "finished", "main", "ios", "", "", false, 30*time.Hour))
	if r = run(base + `,"max_age_h":26}`); r.Up || !strings.Contains(r.Message, "en fazla 26 sa") {
		t.Fatalf("bayat: %+v", r)
	}

	// Boş.
	body = `{"builds":[]}`
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "biten derleme yok") {
		t.Fatalf("boş: %+v", r)
	}

	// Hatalar.
	cases := map[string]string{
		`{"api_url":"` + srv.URL + `","app":"abc123","token":"yanlis"}`:             "HTTP 401",
		`{"api_url":"` + srv.URL + `","app":"yasak","token":"tok"}`:                 "HTTP 403",
		`{"api_url":"` + srv.URL + `","app":"yok","token":"tok"}`:                   "bulunamadı",
		`{"api_url":"` + srv.URL + `","app":"html","token":"tok"}`:                  "gibi görünmüyor",
		`{"api_url":"` + srv.URL + `","app":"yonlen","token":"tok"}`:                "yönlendirme",
		`{"api_url":"` + srv.URL + `/builds/","app":"abc123","token":"Bearer tok"}`: "biten derleme yok",
	}
	for cfg, want := range cases {
		if r = run(cfg); !strings.Contains(r.Message, want) {
			t.Fatalf("%s: %+v", cfg, r)
		}
	}
	body = `{"applications":[]}`
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "gibi görünmüyor") {
		t.Fatalf("builds yok: %+v", r)
	}
}

func TestCodemagicBuildNormalize(t *testing.T) {
	raw, err := codemagicBuildChecker{}.Normalize(json.RawMessage(`{"app":"https://codemagic.io/app/5f1a2b3c4d5e6f7a8b9c0d1e/settings","token":"t","workflow":"ios-release"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c CodemagicBuildConfig
	json.Unmarshal(raw, &c)
	if c.App != "5f1a2b3c4d5e6f7a8b9c0d1e" || c.APIURL != codemagicAPIDefault {
		t.Fatalf("adres: %+v", c)
	}
	if got := (codemagicBuildChecker{}).Target(raw); got != "5f1a2b3c4d5e6f7a8b9c0d1e/ios-release" {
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
		if _, err := (codemagicBuildChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", s)
		}
	}
}
