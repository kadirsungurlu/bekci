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

func TestBambooBuildCheck(t *testing.T) {
	body := `{"results":{"result":[]}}`
	var lastPath, lastQuery string
	h := func(w http.ResponseWriter, r *http.Request) {
		user, pass, basic := r.BasicAuth()
		if !(r.Header.Get("Authorization") == "Bearer tok" || (basic && user == "ci" && pass == "gizli parola")) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case strings.HasPrefix(r.URL.Path, "/bamboo/rest/api/latest/result/PROJ-PLAN"):
			lastPath, lastQuery = r.URL.EscapedPath(), r.URL.RawQuery
			w.Write([]byte(body))
		case strings.HasSuffix(r.URL.Path, "/YASAK-PLAN"):
			w.WriteHeader(http.StatusForbidden)
		case strings.HasSuffix(r.URL.Path, "/HTML-PLAN"):
			w.Write([]byte(`<html></html>`))
		case strings.HasSuffix(r.URL.Path, "/YON-PLAN"):
			http.Redirect(w, r, "/userlogin.action", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := bambooBuildChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return bambooBuildChecker{}.Check(context.Background(), raw)
	}
	b := func(n int, life, state, tests string, age time.Duration) string {
		fin := ""
		if age >= 0 {
			fin = time.Now().Add(-age).Format("2006-01-02T15:04:05.000-07:00")
		}
		return fmt.Sprintf(`{"key":"PROJ-PLAN-%d","buildNumber":%d,"lifeCycleState":%q,"buildState":%q,"buildTestSummary":%q,"buildCompletedTime":%q}`, n, n, life, state, tests, fin)
	}
	list := func(xs ...string) string { return `{"results":{"size":1,"result":[` + strings.Join(xs, ",") + `]}}` }
	base := `{"url":"` + srv.URL + `/bamboo/","plan":"PROJ-PLAN","token":"tok"`

	// Süren ve durdurulan geçilir; biten ilk derleme başarılı.
	body = list(b(9, "InProgress", "Unknown", "", -1), b(8, "Finished", "Unknown", "", time.Minute), b(7, "Finished", "Successful", "30 passed", 2*time.Hour))
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "PROJ-PLAN #7 başarılı, 2 sa önce") {
		t.Fatalf("başarılı: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Bamboo: PROJ-PLAN #7 successful, 2 h ago" {
		t.Fatalf("EN: %q", en)
	}
	if lastPath != "/bamboo/rest/api/latest/result/PROJ-PLAN" || lastQuery != "expand=results.result&max-results=25" {
		t.Fatalf("istek: %s ? %s", lastPath, lastQuery)
	}

	// Başarısız + test özeti; dal yolu.
	body = list(b(10, "Finished", "Failed", "2 of 30 failed\nx", 30*time.Minute), b(9, "Finished", "Successful", "", time.Hour))
	r = run(base + `,"branch":"release-2"}`)
	if r.Up || !strings.Contains(r.Message, "PROJ-PLAN (release-2) #10 başarısız, 30 dk önce: 2 of 30 failed") {
		t.Fatalf("başarısız: %+v", r)
	}
	if lastPath != "/bamboo/rest/api/latest/result/PROJ-PLAN/branch/release-2" {
		t.Fatalf("dal yolu: %s", lastPath)
	}
	if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "Bamboo: PROJ-PLAN (release-2) #10 failed, 30 min ago: 2 of 30 failed") {
		t.Fatalf("EN: %q", en)
	}
	// Test özeti yoksa yalın ileti; Basic kimlik.
	body = list(b(5, "Finished", "Failed", "No tests found", time.Minute))
	if r = run(`{"url":"` + srv.URL + `/bamboo","plan":"PROJ-PLAN","username":"ci","token":"gizli parola"}`); r.Up || !strings.HasSuffix(r.Message, "#5 başarısız, 1 dk önce") {
		t.Fatalf("yalın: %+v", r)
	}

	// Bayat.
	body = list(b(3, "Finished", "Successful", "", 30*time.Hour))
	if r = run(base + `,"max_age_h":26}`); r.Up || !strings.Contains(r.Message, "en fazla 26 sa") {
		t.Fatalf("bayat: %+v", r)
	}

	// Boş.
	body = `{"results":{"result":[]}}`
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "biten derleme yok") {
		t.Fatalf("boş: %+v", r)
	}

	// Hatalar.
	cases := map[string]string{
		`{"url":"` + srv.URL + `/bamboo","plan":"PROJ-PLAN","token":"yanlis"}`:                     "HTTP 401",
		`{"url":"` + srv.URL + `/bamboo","plan":"YASAK-PLAN","token":"tok"}`:                       "HTTP 403",
		`{"url":"` + srv.URL + `/bamboo","plan":"YOK-PLAN","token":"tok"}`:                         "bulunamadı",
		`{"url":"` + srv.URL + `/bamboo","plan":"HTML-PLAN","token":"tok"}`:                        "gibi görünmüyor",
		`{"url":"` + srv.URL + `/bamboo","plan":"YON-PLAN","token":"tok"}`:                         "yönlendirme",
		`{"url":"` + srv.URL + `/bamboo/rest/api/latest","plan":"PROJ-PLAN","token":"Bearer tok"}`: "biten derleme yok",
	}
	for cfg, want := range cases {
		if r = run(cfg); !strings.Contains(r.Message, want) {
			t.Fatalf("%s: %+v", cfg, r)
		}
	}
	body = `{"size":0}`
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "gibi görünmüyor") {
		t.Fatalf("results yok: %+v", r)
	}
}

func TestBambooBuildNormalize(t *testing.T) {
	raw, err := bambooBuildChecker{}.Normalize(json.RawMessage(`{"url":"https://bamboo.example.com/","plan":"https://bamboo.example.com/browse/proj-plan-123","token":"t","branch":"dev"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c BambooBuildConfig
	json.Unmarshal(raw, &c)
	if c.Plan != "PROJ-PLAN" || c.URL != "https://bamboo.example.com" {
		t.Fatalf("adres: %+v", c)
	}
	if got := (bambooBuildChecker{}).Target(raw); got != "PROJ-PLAN (dev)" {
		t.Fatalf("hedef: %q", got)
	}
	bad := []string{
		`{"url":"https://b","plan":"PROJ-PLAN"}`,
		`{"url":"","plan":"PROJ-PLAN","token":"t"}`,
		`{"url":"https://b","plan":"","token":"t"}`,
		`{"url":"https://b","plan":"PROJ","token":"t"}`,
		`{"url":"https://b","plan":"PROJ/PLAN","token":"t"}`,
		`{"url":"https://b","plan":"PROJ-PLAN","token":"a b"}`,
		`{"url":"https://b","plan":"PROJ-PLAN","token":"t","branch":"a b"}`,
		`{"url":"https://b","plan":"PROJ-PLAN","token":"t","username":"a:b"}`,
		`{"url":"https://b","plan":"PROJ-PLAN","token":"t","max_age_h":9000}`,
		`{"url":"ftp://b","plan":"PROJ-PLAN","token":"t"}`,
		`{"url":"https://u:p@b","plan":"PROJ-PLAN","token":"t"}`,
	}
	for _, s := range bad {
		if _, err := (bambooBuildChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", s)
		}
	}
}
