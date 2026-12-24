package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestWoodpeckerPipelineCheck(t *testing.T) {
	body := "[]"
	var lastQuery string
	h := func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/repos/lookup/ozel/"):
			if auth != "Bearer tok" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(`{"id":9,"full_name":"ozel/x"}`))
		case r.URL.Path == "/api/repos/lookup/ekip/web":
			w.Write([]byte(`{"id":7,"full_name":"ekip/web"}`))
		case r.URL.Path == "/api/repos/lookup/ekip/html":
			w.Write([]byte(`<html></html>`))
		case r.URL.Path == "/api/repos/lookup/ekip/yonlen":
			http.Redirect(w, r, "/login", http.StatusFound)
		case r.URL.Path == "/api/repos/7/pipelines" || r.URL.Path == "/api/repos/9/pipelines":
			lastQuery = r.URL.RawQuery
			w.Write([]byte(body))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := woodpeckerPipelineChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return woodpeckerPipelineChecker{}.Check(context.Background(), raw)
	}
	pl := func(n int, st, ev, br string, age time.Duration, msg string) string {
		return fmt.Sprintf(`{"number":%d,"status":%q,"event":%q,"branch":%q,"finished":%d,"message":%q}`,
			n, st, ev, br, time.Now().Add(-age).Unix(), msg)
	}
	list := func(ps ...string) string { return "[" + strings.Join(ps, ",") + "]" }
	base := `{"url":"` + srv.URL + `","repo":"ekip/web"`

	body = list(pl(12, "running", "push", "main", 0, ""), pl(11, "success", "push", "main", 2*time.Hour, "ok"))
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "#11 sonuç success") {
		t.Fatalf("başarılı: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Woodpecker: ekip/web #11 result success, 2 h ago" {
		t.Fatalf("EN: %q", en)
	}
	if !strings.Contains(lastQuery, "page=1") || strings.Contains(lastQuery, "branch=") {
		t.Fatalf("sorgu: %s", lastQuery)
	}

	// Çekme isteği ve başka dal geçilir; dal süzgeci sorguya da eklenir.
	body = list(pl(15, "failure", "pull_request", "main", time.Minute, "pr"), pl(14, "failure", "push", "dev", time.Minute, "dev"),
		pl(13, "failure", "push", "main", 5*time.Minute, "Derleme kırıldı\nayrıntı"))
	r = run(base + `,"branch":"main"}`)
	if r.Up || !strings.Contains(r.Message, "#13 başarısız: failure") || strings.Contains(r.Message, "ayrıntı") {
		t.Fatalf("başarısız: %+v", r)
	}
	if !strings.Contains(lastQuery, "branch=main") {
		t.Fatalf("dal sorgusu: %s", lastQuery)
	}
	if en := i18n.Message("en", r.Message); en != "Woodpecker: ekip/web (main) #13 failed: failure, 5 min ago: Derleme kırıldı" {
		t.Fatalf("EN: %q", en)
	}

	body = list(pl(5, "error", "cron", "main", time.Minute, ""))
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "#5 başarısız: error") {
		t.Fatalf("error: %+v", r)
	}

	// killed: kapalıyken geçilir, açıkken hata.
	body = list(pl(8, "killed", "push", "main", time.Minute, ""), pl(7, "success", "push", "main", time.Hour, ""))
	if r = run(base + `}`); !r.Up || !strings.Contains(r.Message, "#7") {
		t.Fatalf("killed geçilmeli: %+v", r)
	}
	if r = run(base + `,"killed_down":true}`); r.Up || !strings.Contains(r.Message, "#8 başarısız: killed") {
		t.Fatalf("killed hata: %+v", r)
	}

	body = list(pl(3, "success", "push", "main", 72*time.Hour, ""))
	r = run(base + `,"max_age_h":26}`)
	if r.Up || !strings.Contains(r.Message, "26 sa") {
		t.Fatalf("bayat: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Woodpecker: ekip/web #3 last pipeline 3 days ago, at most 26 h allowed" {
		t.Fatalf("EN: %q", en)
	}

	body = "[]"
	if r = run(base + `}`); r.Up || i18n.Message("en", r.Message) != "Woodpecker: no finished pipelines for ekip/web" {
		t.Fatalf("boş: %+v", r)
	}

	body = list(pl(2, "success", "push", "main", time.Minute, ""))
	if r = run(`{"url":"` + srv.URL + `","repo":"ozel/x"}`); r.Up || !strings.Contains(r.Message, "depo özel, adı yanlış") {
		t.Fatalf("belirteçsiz: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","repo":"ozel/x","token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "belirtecini") {
		t.Fatalf("yanlış belirteç: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "access denied (HTTP 401)") {
		t.Fatalf("EN: %q", en)
	}
	if r = run(`{"url":"` + srv.URL + `","repo":"ozel/x","token":"tok"}`); !r.Up {
		t.Fatalf("belirteçli: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","repo":"ekip/yok"}`); r.Up || i18n.Message("en", r.Message) == r.Message {
		t.Fatalf("404: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","repo":"ekip/html"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "does not look like") {
		t.Fatalf("html: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","repo":"ekip/yonlen"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "redirect (HTTP 302)") {
		t.Fatalf("yönlendirme: %+v", r)
	}
	for _, m := range []string{
		"Woodpecker: depo bulunamadı ya da Woodpecker'da etkin değil",
		"Depo adı gerekli (sahip/ad)",
		"Depo adı sahip/ad biçiminde olmalı",
		"Woodpecker erişim belirteci geçersiz",
	} {
		if i18n.Message("en", m) == m {
			t.Fatalf("EN yok: %s", m)
		}
	}
}

func TestWoodpeckerPipelineNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"ekip/web":                                      "ekip/web",
		" /ekip/web.git/ ":                              "ekip/web",
		"https://gitea.example.com/a/b":                 "a/b",
		"https://gitlab.example.com/g/s/r":              "g/s/r",
		"https://gitlab.example.com/g/s/r/-/tree/main":  "g/s/r",
		"https://gitea.example.com/a/b/src/branch/main": "a/b",
		"https://github.com/a/b/pull/12":                "a/b",
		"https://gitlab.example.com/g/s/src":            "g/s/src",
	} {
		raw, err := woodpeckerPipelineChecker{}.Normalize(json.RawMessage(`{"url":"https://ci.example.com/","repo":"` + in + `"}`))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c WoodpeckerPipelineConfig
		json.Unmarshal(raw, &c)
		if c.Repo != want || c.URL != "https://ci.example.com" {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	for _, bad := range []string{`"repo":""`, `"repo":"tek"`, `"repo":"https://ci.example.com/repos/1/pipeline/3"`, `"repo":"https://ci.example.com/repos/1"`, `"repo":"a/../b"`, `"repo":"a b/c"`, `"repo":"a/b","branch":"x y"`, `"repo":"a/b","max_age_h":-1`} {
		if _, err := (woodpeckerPipelineChecker{}).Normalize(json.RawMessage(`{"url":"https://ci.example.com",` + bad + `}`)); err == nil {
			t.Fatalf("hata bekleniyordu: %s", bad)
		}
	}
}

// Yeni gönderimle sunucunun kendisi durdurduğu kayıt killed_down'da da hata sayılmaz.
func TestWoodpeckerPipelineSuperseded(t *testing.T) {
	var ps []wpPipeline
	json.Unmarshal([]byte(`[{"number":3,"status":"killed","event":"push","cancel_info":{"superseded_by":4}},{"number":2,"status":"success","event":"push","cancel_info":null}]`), &ps)
	if up, m := woodpeckerPipelineVerdict(ps, WoodpeckerPipelineConfig{Repo: "a/b", KilledDown: true}, time.Now()); !up || !strings.Contains(m, "#2") {
		t.Fatalf("%v %s", up, m)
	}
	ps[0].Cancel.SupersededBy = 0
	if up, m := woodpeckerPipelineVerdict(ps, WoodpeckerPipelineConfig{Repo: "a/b", KilledDown: true}, time.Now()); up || !strings.Contains(m, "#3") {
		t.Fatalf("elle durdurma: %v %s", up, m)
	}
}

// İlk sayfa çekme istekleriyle doluysa sonraki sayfaya geçilir; en çok ciMaxPages.
func TestCIPipelinePaging(t *testing.T) {
	var pages, okPage int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/lookup/") {
			w.Write([]byte(`{"id":1}`))
			return
		}
		pages++
		if r.URL.Query().Get("page") == strconv.Itoa(okPage) {
			w.Write([]byte(`[{"number":1,"status":"success","event":"push"}]`))
			return
		}
		w.Write([]byte("[" + strings.TrimSuffix(strings.Repeat(`{"number":9,"status":"failure","event":"pull_request"},`, ciPageSize), ",") + "]"))
	}))
	defer srv.Close()
	for _, ch := range []Checker{droneBuildChecker{}, woodpeckerPipelineChecker{}} {
		cfg := json.RawMessage(`{"url":"` + srv.URL + `","repo":"a/b"}`)
		pages, okPage = 0, 2
		if r := ch.Check(context.Background(), cfg); !r.Up || pages != 2 {
			t.Fatalf("%T: %+v, %d sayfa", ch, r, pages)
		}
		pages, okPage = 0, 99
		if r := ch.Check(context.Background(), cfg); r.Up || pages != ciMaxPages {
			t.Fatalf("%T sınır: %+v, %d sayfa", ch, r, pages)
		}
	}
}
