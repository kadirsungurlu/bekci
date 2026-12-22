package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestJenkinsJobCheck(t *testing.T) {
	body := ""
	var lastPath, lastQuery string
	h := func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); ok && (u != "izle" || p != "tok") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		lastPath, lastQuery = r.URL.EscapedPath(), r.URL.RawQuery
		switch r.URL.Path {
		case "/job/ekip/job/web/api/json", "/jenkins/job/tek/api/json":
			w.Write([]byte(body))
		case "/job/gizli/api/json":
			w.Header().Set("Location", "/login")
			w.WriteHeader(http.StatusFound)
		case "/job/html/api/json":
			w.Write([]byte(`<html></html>`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := jenkinsJobChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return jenkinsJobChecker{}.Check(context.Background(), raw)
	}
	bd := func(n int, res string, age time.Duration) string {
		r := `null`
		building := "true"
		if res != "" {
			r, building = `"`+res+`"`, "false"
		}
		end := time.Now().Add(-age).UnixMilli()
		return `{"number":` + strconv.Itoa(n) + `,"result":` + r + `,"building":` + building + `,"timestamp":` + strconv.FormatInt(end-60000, 10) + `,"duration":60000}`
	}
	list := func(bs ...string) string { return `{"_class":"x","builds":[` + strings.Join(bs, ",") + `]}` }
	base := `"url":"` + srv.URL + `","job":"job/ekip/job/web/"`

	body = list(bd(12, "", 0), bd(11, "SUCCESS", 2*time.Hour))
	r := run(`{` + base + `,"username":"izle","token":"tok"}`)
	if !r.Up || r.Message != "Jenkins: ekip/web #11 sonuç SUCCESS, 2 sa önce" {
		t.Fatalf("başarılı: %+v", r)
	}
	if lastPath != "/job/ekip/job/web/api/json" || !strings.Contains(lastQuery, "builds") {
		t.Fatalf("istek: %s %s", lastPath, lastQuery)
	}
	if en := i18n.Message("en", r.Message); en != "Jenkins: ekip/web #11 result SUCCESS, 2 h ago" {
		t.Fatalf("EN: %q", en)
	}

	body = list(bd(11, "FAILURE", 5*time.Minute), bd(10, "SUCCESS", time.Hour))
	r = run(`{` + base + `}`)
	if r.Up || r.Message != "Jenkins: ekip/web #11 başarısız: FAILURE, 5 dk önce" {
		t.Fatalf("başarısız: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Jenkins: ekip/web #11 failed: FAILURE, 5 min ago" {
		t.Fatalf("EN: %q", en)
	}

	// ABORTED ve NOT_BUILT geçilir; aborted_down açıkken ABORTED hata.
	body = list(bd(13, "ABORTED", time.Minute), bd(12, "NOT_BUILT", time.Minute), bd(11, "SUCCESS", time.Hour))
	if r = run(`{` + base + `}`); !r.Up || !strings.Contains(r.Message, "#11") {
		t.Fatalf("iptal geçilir: %+v", r)
	}
	if r = run(`{` + base + `,"aborted_down":true}`); r.Up || !strings.Contains(r.Message, "#13 başarısız: ABORTED") {
		t.Fatalf("aborted_down: %+v", r)
	}

	// UNSTABLE varsayılan geçer, unstable_down ile hata.
	body = list(bd(14, "UNSTABLE", time.Hour))
	if r = run(`{` + base + `}`); !r.Up || !strings.Contains(r.Message, "UNSTABLE") {
		t.Fatalf("unstable: %+v", r)
	}
	if r = run(`{` + base + `,"unstable_down":true}`); r.Up {
		t.Fatalf("unstable_down: %+v", r)
	}

	// Bayat.
	body = list(bd(11, "SUCCESS", 72*time.Hour))
	r = run(`{` + base + `,"max_age_h":26}`)
	if r.Up || r.Message != "Jenkins: ekip/web #11 son derleme 3 gün önce, en fazla 26 sa olmalı" {
		t.Fatalf("bayat: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Jenkins: ekip/web #11 last build 3 days ago, at most 26 h allowed" {
		t.Fatalf("EN: %q", en)
	}

	// Boş ve yalnız süren.
	body = list(bd(1, "", 0))
	r = run(`{` + base + `}`)
	if r.Up || r.Message != "Jenkins: ekip/web için biten derleme yok" {
		t.Fatalf("boş: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Jenkins: no finished builds for ekip/web" {
		t.Fatalf("EN: %q", en)
	}

	// Yol öneki, tek iş.
	body = list(bd(3, "SUCCESS", time.Minute))
	if r = run(`{"url":"` + srv.URL + `/jenkins/","job":"tek"}`); !r.Up {
		t.Fatalf("önek: %+v", r)
	}

	if r = run(`{` + base + `,"username":"izle","token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Fatalf("401: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","job":"yok"}`); r.Up || r.Message != "Jenkins: iş bulunamadı veya kullanıcının görme izni yok" {
		t.Fatalf("404: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","job":"gizli"}`); r.Up || !strings.Contains(r.Message, "HTTP 302") {
		t.Fatalf("302: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","job":"html"}`); r.Up || !strings.Contains(r.Message, "Jenkins API") {
		t.Fatalf("html: %+v", r)
	}
	for _, m := range []string{
		"Jenkins: iş bulunamadı veya kullanıcının görme izni yok",
		"Jenkins yönlendirme döndürdü (HTTP 302): adresi ya da oturum açma ayarını denetleyin",
	} {
		if i18n.Message("en", m) == m {
			t.Fatalf("EN yok: %s", m)
		}
	}
}

func TestJenkinsJobNormalize(t *testing.T) {
	bad := []string{
		`{"url":"","job":"a"}`,
		`{"url":"ftp://x","job":"a"}`,
		`{"url":"https://x","job":""}`,
		`{"url":"https://x","job":"a/../b"}`,
		`{"url":"https://x","job":"a","max_age_h":-1}`,
		`{"url":"https://x?a=1","job":"a"}`,
	}
	for _, b := range bad {
		if _, err := (jenkinsJobChecker{}).Normalize(json.RawMessage(b)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", b)
		}
	}
	raw, err := jenkinsJobChecker{}.Normalize(json.RawMessage(`{"url":"https://ci.x/","job":"/job/a/job/b%20c/"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c JenkinsJobConfig
	json.Unmarshal(raw, &c)
	if c.Job != "a/b c" || c.URL != "https://ci.x" {
		t.Fatalf("%+v", c)
	}
	if tg := (jenkinsJobChecker{}).Target(raw); tg != "ci.x/a/b c" {
		t.Fatal(tg)
	}
}
