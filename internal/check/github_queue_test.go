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

func TestGitHubQueueCheck(t *testing.T) {
	body := ""
	var lastPath, lastQuery string
	h := func(w http.ResponseWriter, r *http.Request) {
		if a := r.Header.Get("Authorization"); a != "" && a != "Bearer ghp_ok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Query().Get("status") == "pending" {
			w.Write([]byte(`{"total_count":0,"workflow_runs":[]}`))
			return
		}
		lastPath, lastQuery = r.URL.Path, r.URL.RawQuery
		switch r.URL.Path {
		case "/repos/acme/web/actions/runs", "/repos/acme/web/actions/workflows/ci.yml/runs", "/api/v3/repos/acme/web/actions/runs":
			w.Write([]byte(body))
		case "/repos/acme/html/actions/runs":
			w.Write([]byte(`<html></html>`))
		case "/repos/acme/yon/actions/runs":
			w.Header().Set("Location", "https://example.com/x")
			w.WriteHeader(http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := githubQueueChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return githubQueueChecker{}.Check(context.Background(), raw)
	}
	ts := func(d time.Duration) string { return time.Now().Add(-d).UTC().Format(time.RFC3339) }
	runJSON := func(n int, age time.Duration) string {
		return `{"name":"CI","run_number":` + jsonInt(n) + `,"head_branch":"main","status":"queued","created_at":"` + ts(age) + `"}`
	}
	list := func(total int, rs ...string) string {
		return `{"total_count":` + jsonInt(total) + `,"workflow_runs":[` + strings.Join(rs, ",") + `]}`
	}
	base := `"api_url":"` + srv.URL + `","owner":"acme","repo":"web"`

	body = list(0)
	r := run(`{` + base + `}`)
	if !r.Up || r.Message != "GitHub Actions: kuyrukta bekleyen çalışma yok" {
		t.Fatalf("boş: %+v", r)
	}
	if lastPath != "/repos/acme/web/actions/runs" || !strings.Contains(lastQuery, "status=queued") {
		t.Fatalf("yol: %s ? %s", lastPath, lastQuery)
	}
	if en := i18n.Message("en", r.Message); en != "GitHub Actions: no queued runs" {
		t.Fatalf("EN: %q", en)
	}

	body = list(2, runJSON(8, 3*time.Minute), runJSON(7, 5*time.Minute))
	r = run(`{` + base + `,"workflow":".github/workflows/ci.yml","branch":"main","token":"ghp_ok"}`)
	if !r.Up || r.Message != "GitHub Actions: 2 çalışma kuyrukta, en eskisi 5 dk" {
		t.Fatalf("kısa bekleme: %+v", r)
	}
	if lastPath != "/repos/acme/web/actions/workflows/ci.yml/runs" || !strings.Contains(lastQuery, "branch=main") {
		t.Fatalf("iş akışı yolu: %s ? %s", lastPath, lastQuery)
	}
	if en := i18n.Message("en", r.Message); en != "GitHub Actions: 2 runs queued, oldest 5 min" {
		t.Fatalf("EN: %q", en)
	}

	body = list(2, runJSON(9, 2*time.Minute), runJSON(7, 40*time.Minute))
	r = run(`{` + base + `}`)
	if r.Up || r.Message != "GitHub Actions: CI #7 (main): 40 dk kuyrukta bekliyor, en fazla 15 dk olmalı (2 çalışma kuyrukta)" {
		t.Fatalf("uzun bekleme: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "GitHub Actions: CI #7 (main): queued for 40 min, at most 15 min allowed (2 runs queued)" {
		t.Fatalf("EN: %q", en)
	}
	r = run(`{` + base + `,"max_wait_min":60}`)
	if !r.Up {
		t.Fatalf("60 dk sınırı: %+v", r)
	}

	body = list(150, runJSON(9, 2*time.Minute))
	r = run(`{` + base + `,"max_queued":100}`)
	if r.Up || r.Message != "GitHub Actions: 150 çalışma kuyrukta, en fazla 100 olmalı" {
		t.Fatalf("sayı sınırı: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "GitHub Actions: 150 runs queued, at most 100 allowed" {
		t.Fatalf("EN: %q", en)
	}

	body = list(0)
	if r = run(`{"api_url":"` + srv.URL + `/api/v3","owner":"acme","repo":"web"}`); !r.Up {
		t.Fatalf("GHES: %+v", r)
	}
	if r = run(`{` + base + `,"token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "401") {
		t.Fatalf("yanlış belirteç: %+v", r)
	}
	if r = run(`{"api_url":"` + srv.URL + `","owner":"acme","repo":"yok"}`); r.Up || !strings.Contains(r.Message, "bulunamadı") {
		t.Fatalf("404: %+v", r)
	}
	if r = run(`{"api_url":"` + srv.URL + `","owner":"acme","repo":"html"}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("HTML: %+v", r)
	}
	if r = run(`{"api_url":"` + srv.URL + `","owner":"acme","repo":"yon"}`); r.Up || !strings.Contains(r.Message, "yönlendirdi") {
		t.Fatalf("yönlendirme: %+v", r)
	}
}

func TestGitHubQueueNormalize(t *testing.T) {
	ok := func(cfg string) GitHubQueueConfig {
		raw, err := githubQueueChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("%s: %v", cfg, err)
		}
		var c GitHubQueueConfig
		json.Unmarshal(raw, &c)
		return c
	}
	c := ok(`{"owner":"acme","repo":"web"}`)
	if c.APIURL != githubAPIDefault || c.MaxWaitMin != 15 || c.Workflow != "" {
		t.Fatalf("varsayılan: %+v", c)
	}
	if got := (githubQueueChecker{}).Target(encode(ok(`{"owner":"acme","repo":"web","workflow":"123","branch":"main"}`))); got != "acme/web 123@main" {
		t.Fatalf("hedef: %q", got)
	}
	for _, bad := range []string{
		`{"owner":"","repo":"web"}`,
		`{"owner":"acme","repo":"a b"}`,
		`{"owner":"acme","repo":"web","workflow":"ci.txt"}`,
		`{"owner":"acme","repo":"web","branch":"a..b"}`,
		`{"owner":"acme","repo":"web","max_wait_min":0}`,
		`{"owner":"acme","repo":"web","max_queued":-1}`,
		`{"owner":"acme","repo":"web","api_url":"ftp://x"}`,
		`{"owner":"acme","repo":"web","token":"a b"}`,
	} {
		if _, err := (githubQueueChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçmeliydi değil: %s", bad)
		}
	}
}

// Gerçek GitHub'da ölçülen durumlar: artık çalışma, eşzamanlılık sırası, işleri
// çalışan "queued" çalışma, 100'den uzun kuyruk, taşınmış depo.
func TestGitHubQueueGercekDurumlar(t *testing.T) {
	ts := func(d time.Duration) string { return time.Now().Add(-d).UTC().Format(time.RFC3339) }
	rj := func(id int, created, started time.Duration) string {
		return `{"id":` + jsonInt(id) + `,"name":"CI","run_number":` + jsonInt(id) + `,"head_branch":"main","created_at":"` + ts(created) + `","run_started_at":"` + ts(started) + `"}`
	}
	list := func(total int, rs ...string) string {
		return `{"total_count":` + jsonInt(total) + `,"workflow_runs":[` + strings.Join(rs, ",") + `]}`
	}
	var queued, pending, window, last string
	jobs := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case strings.HasPrefix(r.URL.Path, "/repos/eski/"):
			w.Header().Set("Location", "https://api.github.com/repositories/7691631/actions/runs")
			w.WriteHeader(http.StatusMovedPermanently)
		case strings.HasSuffix(r.URL.Path, "/jobs"):
			w.Write([]byte(jobs[strings.Split(r.URL.Path, "/")[6]]))
		case q.Get("status") == "pending":
			w.Write([]byte(pending))
		case q.Get("page") != "":
			w.Write([]byte(last))
		case q.Get("created") != "":
			w.Write([]byte(window))
		default:
			w.Write([]byte(queued))
		}
	}))
	defer srv.Close()
	run := func(extra string) Result {
		raw, err := githubQueueChecker{}.Normalize(json.RawMessage(`{"api_url":"` + srv.URL + `","owner":"acme","repo":"web"` + extra + `}`))
		if err != nil {
			t.Fatal(err)
		}
		return githubQueueChecker{}.Check(context.Background(), raw)
	}
	bekle := func(ad string, r Result, up bool, msg string) {
		t.Helper()
		if r.Up != up || r.Message != msg {
			t.Fatalf("%s: %+v", ad, r)
		}
	}
	bos := list(0)

	queued, pending = list(1, rj(1, 90*24*time.Hour, 90*24*time.Hour)), bos
	bekle("artık", run(""), true, "GitHub Actions: kuyrukta bekleyen çalışma yok")

	queued, pending = bos, list(1, rj(2, 40*time.Minute, 40*time.Minute))
	bekle("eşzamanlılık", run(""), false, "GitHub Actions: CI #2 (main): 40 dk kuyrukta bekliyor, en fazla 15 dk olmalı (1 çalışma kuyrukta)")

	queued, pending = list(1, rj(3, 72*time.Hour, 3*time.Minute)), bos
	bekle("yeniden çalıştırma", run(""), true, "GitHub Actions: 1 çalışma kuyrukta, en eskisi 3 dk")

	queued = list(2, rj(5, 2*time.Minute, 2*time.Minute), rj(4, time.Hour, time.Hour))
	jobs["4"] = `{"jobs":[{"status":"completed","created_at":"` + ts(time.Hour) + `"},{"status":"in_progress","created_at":"` + ts(time.Hour) + `"}]}`
	bekle("işleri çalışıyor", run(""), true, "GitHub Actions: 1 çalışma kuyrukta, en eskisi 2 dk")
	jobs["4"] = `{"jobs":[{"status":"completed","created_at":"` + ts(time.Hour) + `"},{"status":"queued","created_at":"` + ts(30*time.Minute) + `"}]}`
	bekle("iş bekliyor", run(""), false, "GitHub Actions: CI #4 (main): 30 dk kuyrukta bekliyor, en fazla 15 dk olmalı (2 çalışma kuyrukta)")

	queued = list(400, rj(9, time.Minute, time.Minute))
	window = list(150, rj(9, time.Minute, time.Minute))
	last = list(150, rj(6, 50*time.Minute, 50*time.Minute))
	jobs["6"] = `{"jobs":[{"status":"queued","created_at":"` + ts(50*time.Minute) + `"}]}`
	bekle("uzun kuyruk", run(""), false, "GitHub Actions: CI #6 (main): 50 dk kuyrukta bekliyor, en fazla 15 dk olmalı (150 çalışma kuyrukta)")
	bekle("sayı", run(`,"max_queued":100`), false, "GitHub Actions: 150 çalışma kuyrukta, en fazla 100 olmalı")

	r := run(`,"owner":"eski"`)
	bekle("taşınmış", r, false, "GitHub: deponun adı değişmiş ya da depo taşınmış (HTTP 301): yeni kuruluş ve depo adını yazın")
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "renamed or moved") {
		t.Fatalf("EN: %q", en)
	}
}

func TestGitHubYapistir(t *testing.T) {
	for _, v := range [][4]string{
		{"acme", "web", "acme", "web"},
		{"https://github.com/acme/web/actions?query=x", "", "acme", "web"},
		{"acme", "https://github.com/acme/web.git", "acme", "web"},
		{"acme/web", "", "acme", "web"},
		{"https://github.com/acme", "web", "acme", "web"},
		{"https://github.com/orgs/acme/repositories", "web", "acme", "web"},
		{"https://github.com/organizations/acme/settings/actions/runners", "", "acme", ""},
		{"x", "acme/web", "acme", "web"},
		{"acme", "", "acme", ""},
	} {
		if o, r := githubAdlar(v[0], v[1]); o != v[2] || r != v[3] {
			t.Errorf("%q %q -> %q %q", v[0], v[1], o, r)
		}
	}
	if a, _ := githubAPIAdresi("https://github.com/acme/web"); a != githubAPIDefault {
		t.Errorf("api: %q", a)
	}
	if f := githubIsAkisi("https://github.com/acme/web/actions/workflows/ci.yml?query=branch%3Amain"); f != "ci.yml" {
		t.Errorf("iş akışı: %q", f)
	}
}
