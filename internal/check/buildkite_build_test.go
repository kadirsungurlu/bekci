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

func TestBuildkiteBuildCheck(t *testing.T) {
	body := `[]`
	var lastQuery string
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/v2/organizations/acme/pipelines/web/builds":
			lastQuery = r.URL.RawQuery
			w.Write([]byte(body))
		case "/v2/organizations/acme/pipelines/yasak/builds":
			w.WriteHeader(http.StatusForbidden)
		case "/v2/organizations/acme/pipelines/html/builds":
			w.Write([]byte(`<html></html>`))
		case "/v2/organizations/acme/pipelines/yonlen/builds":
			http.Redirect(w, r, "/login", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := buildkiteBuildChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return buildkiteBuildChecker{}.Check(context.Background(), raw)
	}
	b := func(n int, state, br, msg string, pr bool, age time.Duration) string {
		fin := "null"
		if age >= 0 {
			fin = `"` + time.Now().Add(-age).UTC().Format(time.RFC3339) + `"`
		}
		prs := "null"
		if pr {
			prs = `{"id":"7","base":"main"}`
		}
		return fmt.Sprintf(`{"number":%d,"state":%q,"branch":%q,"message":%q,"finished_at":%s,"pull_request":%s}`, n, state, br, msg, fin, prs)
	}
	list := func(xs ...string) string { return "[" + strings.Join(xs, ",") + "]" }
	base := `{"api_url":"` + srv.URL + `","org":"acme","pipeline":"web","token":"tok"`

	// Süren, onay bekleyen ve failing geçilir; biten ilk derleme passed.
	body = list(b(9, "running", "main", "", false, -1), b(8, "failing", "main", "", false, -1),
		b(7, "blocked", "main", "", false, time.Hour), b(6, "passed", "main", "ok", false, 2*time.Hour))
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "acme/web #6 sonuç passed") {
		t.Fatalf("başarılı: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Buildkite: acme/web #6 result passed, 2 h ago" {
		t.Fatalf("EN: %q", en)
	}
	if !strings.Contains(lastQuery, "per_page=30") || strings.Contains(lastQuery, "branch=") {
		t.Fatalf("sorgu: %s", lastQuery)
	}

	// Başarısız + ileti ilk satırı; çekme isteği ve başka dal geçilir.
	body = list(b(12, "failed", "main", "pr", true, time.Minute), b(11, "failed", "dev", "dev", false, time.Minute),
		b(10, "failed", "main", "Testler kırıldı\nayrıntı", false, 30*time.Minute), b(9, "passed", "main", "", false, time.Hour))
	r = run(base + `,"branch":"main"}`)
	if r.Up || !strings.Contains(r.Message, "acme/web (main) #10 başarısız: failed, 30 dk önce: Testler kırıldı") {
		t.Fatalf("başarısız: %+v", r)
	}
	if !strings.Contains(lastQuery, "branch=main") {
		t.Fatalf("dal sorgusu: %s", lastQuery)
	}
	if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "Buildkite: acme/web (main) #10 failed: failed, 30 min ago") {
		t.Fatalf("EN: %q", en)
	}

	// İptal: kapalıyken geçilir, açıkken hata.
	body = list(b(5, "canceled", "main", "", false, time.Minute), b(4, "passed", "main", "", false, time.Hour))
	if r = run(base + `}`); !r.Up || !strings.Contains(r.Message, "#4") {
		t.Fatalf("iptal geçilir: %+v", r)
	}
	if r = run(base + `,"canceled_down":true}`); r.Up || !strings.Contains(r.Message, "#5 başarısız: canceled") {
		t.Fatalf("canceled_down: %+v", r)
	}

	// Bayat.
	body = list(b(3, "passed", "main", "", false, 30*time.Hour))
	if r = run(base + `,"max_age_h":26}`); r.Up || !strings.Contains(r.Message, "en fazla 26 sa") {
		t.Fatalf("bayat: %+v", r)
	}

	// Boş.
	body = `[]`
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "biten derleme yok") {
		t.Fatalf("boş: %+v", r)
	}

	// Hatalar.
	cases := map[string]string{
		`{"api_url":"` + srv.URL + `","org":"acme","pipeline":"web","token":"yanlis"}`:         "HTTP 401",
		`{"api_url":"` + srv.URL + `","org":"acme","pipeline":"yasak","token":"tok"}`:          "read_builds",
		`{"api_url":"` + srv.URL + `","org":"acme","pipeline":"yok","token":"tok"}`:            "bulunamadı",
		`{"api_url":"` + srv.URL + `","org":"acme","pipeline":"html","token":"tok"}`:           "gibi görünmüyor",
		`{"api_url":"` + srv.URL + `","org":"acme","pipeline":"yonlen","token":"tok"}`:         "yönlendirme",
		`{"api_url":"` + srv.URL + `/v2/","org":"acme","pipeline":"web","token":"Bearer tok"}`: "biten derleme yok",
	}
	for cfg, want := range cases {
		if r = run(cfg); !strings.Contains(r.Message, want) {
			t.Fatalf("%s: %+v", cfg, r)
		}
	}
}

func TestBuildkiteBuildNormalize(t *testing.T) {
	raw, err := buildkiteBuildChecker{}.Normalize(json.RawMessage(`{"pipeline":"https://buildkite.com/acme/web-app/builds/12","token":"t"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c BuildkiteBuildConfig
	json.Unmarshal(raw, &c)
	if c.Org != "acme" || c.Pipeline != "web-app" || c.APIURL != buildkiteAPIDefault {
		t.Fatalf("adres: %+v", c)
	}
	if got := (buildkiteBuildChecker{}).Target(raw); got != "acme/web-app" {
		t.Fatalf("hedef: %q", got)
	}
	bad := []string{
		`{"org":"acme","pipeline":"web"}`,
		`{"org":"acme","pipeline":"","token":"t"}`,
		`{"org":"ac me","pipeline":"web","token":"t"}`,
		`{"org":"acme","pipeline":"w/b","token":"t"}`,
		`{"org":"acme","pipeline":"web","token":"t","branch":"a b"}`,
		`{"org":"acme","pipeline":"web","token":"t","max_age_h":9000}`,
		`{"api_url":"ftp://x","org":"acme","pipeline":"web","token":"t"}`,
	}
	for _, s := range bad {
		if _, err := (buildkiteBuildChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", s)
		}
	}
}
