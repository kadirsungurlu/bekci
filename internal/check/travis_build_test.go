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

func TestTravisBuildCheck(t *testing.T) {
	body := `{"@type":"builds","builds":[]}`
	var lastQuery string
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Travis-API-Version") != "3" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		auth := r.Header.Get("Authorization")
		switch r.URL.EscapedPath() {
		case "/repo/ozel%2Fx/builds":
			if auth != "token tok" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.Write([]byte(body))
		case "/repo/ekip%2Fweb/builds", "/api/repo/ekip%2Fweb/builds":
			lastQuery = r.URL.RawQuery
			w.Write([]byte(body))
		case "/repo/ekip%2Fhtml/builds":
			w.Write([]byte(`<html></html>`))
		case "/repo/ekip%2Fyonlen/builds":
			http.Redirect(w, r, "/login", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"@type":"error","error_type":"not_found"}`))
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := travisBuildChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return travisBuildChecker{}.Check(context.Background(), raw)
	}
	bl := func(n int, st, ev, br string, age time.Duration, msg string) string {
		fin := time.Now().Add(-age).UTC().Format(time.RFC3339)
		if st == "started" || st == "created" {
			fin = ""
		}
		return fmt.Sprintf(`{"number":"%d","state":%q,"event_type":%q,"finished_at":%q,"branch":{"name":%q},"commit":{"message":%q}}`,
			n, st, ev, fin, br, msg)
	}
	list := func(ps ...string) string { return `{"@type":"builds","builds":[` + strings.Join(ps, ",") + "]}" }
	base := `{"url":"` + srv.URL + `","repo":"ekip/web"`

	body = list(bl(12, "started", "push", "main", 0, ""), bl(11, "passed", "push", "main", 2*time.Hour, "ok"))
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "#11 sonuç passed") {
		t.Fatalf("başarılı: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Travis CI: ekip/web #11 result passed, 2 h ago" {
		t.Fatalf("EN: %q", en)
	}
	if !strings.Contains(lastQuery, "event_type=push%2Capi%2Ccron") || strings.Contains(lastQuery, "branch.name") {
		t.Fatalf("sorgu: %s", lastQuery)
	}

	// Enterprise alt yolu.
	if r = run(`{"url":"` + srv.URL + `/api/","repo":"ekip/web"}`); !r.Up {
		t.Fatalf("alt yol: %+v", r)
	}

	// Çekme isteği ve başka dal geçilir; dal süzgeci sorguya da eklenir.
	body = list(bl(15, "failed", "pull_request", "main", time.Minute, "pr"), bl(14, "failed", "push", "dev", time.Minute, "dev"),
		bl(13, "failed", "cron", "main", 5*time.Minute, "Derleme kırıldı\nayrıntı"))
	r = run(base + `,"branch":"main"}`)
	if r.Up || !strings.Contains(r.Message, "#13 başarısız: failed") || strings.Contains(r.Message, "ayrıntı") {
		t.Fatalf("başarısız: %+v", r)
	}
	if !strings.Contains(lastQuery, "branch.name=main") {
		t.Fatalf("dal sorgusu: %s", lastQuery)
	}
	if en := i18n.Message("en", r.Message); en != "Travis CI: ekip/web (main) #13 failed: failed, 5 min ago: Derleme kırıldı" {
		t.Fatalf("EN: %q", en)
	}
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "#14") {
		t.Fatalf("dalsız: %+v", r)
	}

	body = list(bl(5, "errored", "api", "main", time.Minute, ""))
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "#5 başarısız: errored") {
		t.Fatalf("errored: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Travis CI: ekip/web #5 failed: errored, 1 min ago" {
		t.Fatalf("EN: %q", en)
	}

	// canceled: kapalıyken geçilir, açıkken hata.
	body = list(bl(9, "created", "push", "main", 0, ""), bl(8, "canceled", "push", "main", time.Minute, ""), bl(7, "passed", "push", "main", time.Hour, ""))
	if r = run(base + `}`); !r.Up || !strings.Contains(r.Message, "#7") {
		t.Fatalf("canceled geçilmeli: %+v", r)
	}
	if r = run(base + `,"canceled_down":true}`); r.Up || !strings.Contains(r.Message, "#8 başarısız: canceled") {
		t.Fatalf("canceled hata: %+v", r)
	}

	body = list(bl(3, "passed", "push", "main", 72*time.Hour, ""))
	r = run(base + `,"max_age_h":26}`)
	if r.Up || !strings.Contains(r.Message, "26 sa") {
		t.Fatalf("bayat: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Travis CI: ekip/web #3 last build 3 days ago, at most 26 h allowed" {
		t.Fatalf("EN: %q", en)
	}

	body = list()
	if r = run(base + `}`); r.Up || i18n.Message("en", r.Message) != "Travis CI: no finished builds for ekip/web" {
		t.Fatalf("boş: %+v", r)
	}

	body = list(bl(2, "passed", "push", "main", time.Minute, ""))
	if r = run(`{"url":"` + srv.URL + `","repo":"ozel/x"}`); r.Up || !strings.Contains(r.Message, "API belirteci girin") {
		t.Fatalf("belirteçsiz: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","repo":"ozel/x","token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "belirtecini") {
		t.Fatalf("yanlış belirteç: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "access denied (HTTP 403)") {
		t.Fatalf("EN: %q", en)
	}
	if r = run(`{"url":"` + srv.URL + `","repo":"ozel/x","token":"token tok"}`); !r.Up {
		t.Fatalf("belirteçli (token öneki): %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","repo":"ekip/yok"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "enter an API token") {
		t.Fatalf("404 belirteçsiz: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","repo":"ekip/yok","token":"tok"}`); r.Up || i18n.Message("en", r.Message) == r.Message {
		t.Fatalf("404: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","repo":"ekip/html"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "does not look like") {
		t.Fatalf("html: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","repo":"ekip/yonlen"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "redirect (HTTP 302)") {
		t.Fatalf("yönlendirme: %+v", r)
	}
	for _, m := range []string{
		"Travis CI API adresi http:// ya da https:// ile başlamalı",
		"Travis CI API adresinde sorgu ya da kimlik olmamalı",
		"Travis CI API belirteci geçersiz",
	} {
		if i18n.Message("en", m) == m {
			t.Fatalf("EN yok: %s", m)
		}
	}
}

func TestTravisBuildNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"ekip/web":                             "ekip/web",
		" /ekip/web.git/ ":                     "ekip/web",
		"https://app.travis-ci.com/github/a/b": "a/b",
		"https://app.travis-ci.com/github/a/b/builds/12": "a/b",
		"https://travis.example.com/a/b":                 "a/b",
	} {
		raw, err := travisBuildChecker{}.Normalize(json.RawMessage(`{"repo":"` + in + `"}`))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c TravisBuildConfig
		json.Unmarshal(raw, &c)
		if c.Repo != want || c.URL != "https://api.travis-ci.com" {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	raw, _ := travisBuildChecker{}.Normalize(json.RawMessage(`{"url":"https://app.travis-ci.com/","repo":"a/b"}`))
	if !strings.Contains(string(raw), `"url":"https://api.travis-ci.com"`) {
		t.Fatalf("arayüz adresi: %s", raw)
	}
	for _, bad := range []string{`"repo":""`, `"repo":"tek"`, `"repo":"a/../b"`, `"repo":"a/b/c"`, `"repo":"a b/c"`, `"repo":"a/b","branch":"x y"`, `"repo":"a/b","max_age_h":-1`, `"repo":"a/b","url":"ftp://x"`, `"repo":"a/b","url":"https://x/?a=1"`} {
		if _, err := (travisBuildChecker{}).Normalize(json.RawMessage(`{` + bad + `}`)); err == nil {
			t.Fatalf("hata bekleniyordu: %s", bad)
		}
	}
}

func TestTravisBuildSayfalama(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("offset") == "0" {
			w.Write([]byte(`{"@type":"builds","builds":[` + strings.TrimSuffix(strings.Repeat(`{"number":"9","state":"canceled"},`, ciPageSize), ",") + `]}`))
			return
		}
		w.Write([]byte(`{"@type":"builds","builds":[{"number":"3","state":"failed"}]}`))
	}))
	defer srv.Close()
	r := travisBuildChecker{}.Check(context.Background(), json.RawMessage(`{"url":"`+srv.URL+`","repo":"a/b"}`))
	if r.Up || !strings.Contains(r.Message, "#3 başarısız") {
		t.Fatalf("ikinci sayfa okunmalı: %+v", r)
	}
}
