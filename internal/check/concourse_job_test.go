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

func TestConcourseJobCheck(t *testing.T) {
	builds, jobs := `[]`, `[]`
	var tokForm string
	h := func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sky/issuer/token":
			u, p, _ := r.BasicAuth()
			r.ParseForm()
			tokForm = r.PostForm.Get("grant_type") + ":" + u + ":" + p
			if r.PostForm.Get("username") != "ben" || r.PostForm.Get("password") != "gizli parola" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(`{"access_token":"tok","token_type":"bearer"}`))
		case "/api/v1/teams/main/pipelines/web/jobs/derle/builds":
			if r.URL.Query().Get("limit") != "20" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Write([]byte(builds))
		case "/api/v1/teams/main/pipelines/web/jobs":
			w.Write([]byte(jobs))
		case "/api/v1/teams/ekip/pipelines/ozel/jobs":
			if r.Header.Get("Authorization") != "Bearer tok" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(jobs))
		case "/api/v1/teams/main/pipelines/html404/jobs":
			w.Header().Set("Content-Type", "text/html;charset=utf-8")
			w.WriteHeader(404)
			w.Write([]byte(`<html>Not found</html>`))
		case "/api/v1/teams/main/pipelines/html/jobs":
			w.Write([]byte(`<html></html>`))
		case "/api/v1/teams/main/pipelines/yonlen/jobs":
			http.Redirect(w, r, "/sky/login", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := concourseJobChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return concourseJobChecker{}.Check(context.Background(), raw)
	}
	bd := func(n int, st string, age time.Duration) string {
		end := int64(0)
		if st != "started" && st != "pending" {
			end = time.Now().Add(-age).Unix()
		}
		return fmt.Sprintf(`{"id":%d,"name":"%d","status":%q,"end_time":%d}`, n+100, n, st, end)
	}
	arr := func(xs ...string) string { return `[` + strings.Join(xs, ",") + `]` }
	job := func(name, st string, age time.Duration) string {
		if st == "" {
			return fmt.Sprintf(`{"name":%q,"finished_build":null}`, name)
		}
		return fmt.Sprintf(`{"name":%q,"finished_build":%s}`, name, bd(1, st, age))
	}
	one := `{"url":"` + srv.URL + `/teams/main/pipelines/web/jobs/derle","pipeline":"web","job":"derle"`

	// Süren geçilir, önceki başarılı.
	builds = arr(bd(8, "started", 0), bd(7, "succeeded", 2*time.Hour))
	r := run(one + `}`)
	if !r.Up || !strings.Contains(r.Message, "web/derle #7 başarılı") {
		t.Fatalf("başarılı: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "#7 succeeded") {
		t.Fatalf("EN: %q", en)
	}
	builds = arr(bd(9, "failed", time.Hour), bd(8, "succeeded", 2*time.Hour))
	if r = run(one + `}`); r.Up || !strings.Contains(r.Message, "#9 başarısız") {
		t.Fatalf("başarısız: %+v", r)
	}
	builds = arr(bd(9, "errored", time.Hour))
	if r = run(one + `}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "#9 errored") {
		t.Fatalf("errored: %+v", r)
	}
	// Durdurma: kapalıyken geçilir, açıkken hata.
	builds = arr(bd(10, "aborted", time.Hour), bd(9, "succeeded", 3*time.Hour))
	if r = run(one + `}`); !r.Up || !strings.Contains(r.Message, "#9") {
		t.Fatalf("durdurma geçilir: %+v", r)
	}
	if r = run(one + `,"aborted_down":true}`); r.Up || !strings.Contains(r.Message, "#10 durduruldu") {
		t.Fatalf("durdurma hata: %+v", r)
	}
	// Bayat.
	builds = arr(bd(3, "succeeded", 30*time.Hour))
	if r = run(one + `,"max_age_h":26}`); r.Up || !strings.Contains(r.Message, "en fazla 26 sa") {
		t.Fatalf("bayat: %+v", r)
	}
	if r = run(one + `}`); !r.Up {
		t.Fatalf("yaş kapalı: %+v", r)
	}
	builds = arr(bd(1, "pending", 0))
	if r = run(one + `}`); r.Up || !strings.Contains(r.Message, "biten derleme yok") {
		t.Fatalf("boş: %+v", r)
	}

	// Tüm işler.
	all := `{"url":"` + srv.URL + `","pipeline":"web"`
	jobs = arr(job("derle", "succeeded", time.Hour), job("test", "failed", 2*time.Hour), job("yeni", "", 0), job("yayin", "aborted", time.Hour))
	if r = run(all + `}`); r.Up || !strings.Contains(r.Message, "1/2 iş başarısız: test (failed)") {
		t.Fatalf("işler başarısız: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "1/2 jobs failing: test (failed)") {
		t.Fatalf("EN: %q", en)
	}
	jobs = arr(job("derle", "succeeded", time.Hour), job("test", "succeeded", 30*time.Hour))
	if r = run(all + `}`); !r.Up || !strings.Contains(r.Message, "2 iş başarılı") {
		t.Fatalf("işler başarılı: %+v", r)
	}
	if r = run(all + `,"max_age_h":2}`); !r.Up {
		t.Fatalf("en yeni derleme 2 sa içinde: %+v", r)
	}
	jobs = arr(job("derle", "succeeded", 30*time.Hour))
	if r = run(all + `,"max_age_h":26}`); r.Up || !strings.Contains(r.Message, "en fazla 26 sa") {
		t.Fatalf("işler bayat: %+v", r)
	}

	// Kimlik.
	jobs = arr(job("derle", "succeeded", time.Hour))
	ozel := `{"url":"` + srv.URL + `","team":"ekip","pipeline":"ozel"`
	if r = run(ozel + `}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "not public") {
		t.Fatalf("kimliksiz: %+v", r)
	}
	if r = run(ozel + `,"token":"yanlis"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "team membership") {
		t.Fatalf("yanlış belirteç: %+v", r)
	}
	if r = run(ozel + `,"token":"tok"}`); !r.Up {
		t.Fatalf("Bearer: %+v", r)
	}
	if r = run(ozel + `,"username":"ben","token":"gizli parola"}`); !r.Up || tokForm != "password:fly:Zmx5" {
		t.Fatalf("parola akışı: %+v %q", r, tokForm)
	}
	if r = run(ozel + `,"username":"ben","token":"yanlis"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "login rejected (HTTP 401)") {
		t.Fatalf("yanlış parola: %+v", r)
	}
	srvURL := `{"url":"` + srv.URL + `","pipeline":`
	if r = run(srvURL + `"yok"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "in team main, yok was not found") {
		t.Fatalf("404: %+v", r)
	}
	if r = run(srvURL + `"html404"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "does not look like") {
		t.Fatalf("html 404: %+v", r)
	}
	if r = run(srvURL + `"html"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "does not look like") {
		t.Fatalf("html: %+v", r)
	}
	if r = run(srvURL + `"yonlen"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "redirect (HTTP 302)") {
		t.Fatalf("yönlendirme: %+v", r)
	}
}

func TestConcourseJobNormalize(t *testing.T) {
	norm := func(s string) (ConcourseJobConfig, error) {
		var c ConcourseJobConfig
		raw, err := concourseJobChecker{}.Normalize(json.RawMessage(s))
		if err == nil {
			json.Unmarshal(raw, &c)
		}
		return c, err
	}
	for in, want := range map[string]string{
		"https://ci.ornek.com":                                 "https://ci.ornek.com",
		"https://ci.ornek.com/":                                "https://ci.ornek.com",
		"https://ci.ornek.com/teams/main/pipelines/web/jobs/d": "https://ci.ornek.com",
		"https://ornek.com/concourse/teams/main/pipelines/web": "https://ornek.com/concourse",
		"https://ornek.com/teamsx":                             "https://ornek.com/teamsx",
	} {
		c, err := norm(`{"url":"` + in + `","pipeline":"web"}`)
		if err != nil || c.URL != want || c.Team != "main" {
			t.Fatalf("%q: %+v %v", in, c, err)
		}
	}
	for _, bad := range []string{
		`{"url":"","pipeline":"a"}`, `{"url":"ftp://x","pipeline":"a"}`, `{"url":"https://u:p@x","pipeline":"a"}`,
		`{"url":"https://x?a=1","pipeline":"a"}`, `{"url":"https://x","pipeline":""}`, `{"url":"https://x","pipeline":"a/b"}`,
		`{"url":"https://x","pipeline":"a","job":"b c"}`, `{"url":"https://x","team":"a b","pipeline":"a"}`,
		`{"url":"https://x","pipeline":"a","username":"ben"}`, `{"url":"https://x","pipeline":"a","token":"a b"}`,
		`{"url":"https://x","pipeline":"a","max_age_h":9000}`,
	} {
		if _, err := norm(bad); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}
