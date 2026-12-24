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

func TestTeamCityBuildCheck(t *testing.T) {
	body := ""
	var lastPath, lastLoc string
	h := func(w http.ResponseWriter, r *http.Request) {
		lastPath, lastLoc = r.URL.Path, r.URL.Query().Get("locator")
		auth := r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/app/rest/builds", "/tc/app/rest/builds":
			if auth != "Bearer tok" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
		case "/guestAuth/app/rest/builds":
			if strings.Contains(lastLoc, "Kapali") {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch {
		case strings.Contains(lastLoc, "Yok"):
			w.WriteHeader(http.StatusNotFound)
		case strings.Contains(lastLoc, "Html"):
			w.Write([]byte(`<html></html>`))
		default:
			w.Write([]byte(body))
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := teamcityBuildChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return teamcityBuildChecker{}.Check(context.Background(), raw)
	}
	bd := func(n, st string, age time.Duration, extra string) string {
		return `{"number":"` + n + `","status":"` + st + `","state":"finished","finishDate":"` +
			time.Now().Add(-age).Format("20060102T150405-0700") + `"` + extra + `}`
	}
	list := func(bs ...string) string {
		return `{"count":` + string(rune('0'+len(bs))) + `,"build":[` + strings.Join(bs, ",") + `]}`
	}
	base := `"url":"` + srv.URL + `","build_type":"Web_Derle","token":"tok"`

	body = list(bd("42", "SUCCESS", 2*time.Hour, ""))
	r := run(`{` + base + `}`)
	if !r.Up || r.Message != "TeamCity: Web_Derle #42 sonuç SUCCESS, 2 sa önce" {
		t.Fatalf("başarılı: %+v", r)
	}
	if lastPath != "/app/rest/builds" || lastLoc != "buildType:(id:Web_Derle),state:finished,failedToStart:any,count:20" {
		t.Fatalf("istek: %s %s", lastPath, lastLoc)
	}
	if en := i18n.Message("en", r.Message); en != "TeamCity: Web_Derle #42 result SUCCESS, 2 h ago" {
		t.Fatalf("EN: %q", en)
	}

	body = list(bd("43", "FAILURE", 5*time.Minute, `,"statusText":"Tests failed: 3 (1 new), passed: 120"`), bd("42", "SUCCESS", time.Hour, ""))
	r = run(`{` + base + `,"branch":"main"}`)
	if r.Up || r.Message != "TeamCity: Web_Derle (main) #43 başarısız: FAILURE, 5 dk önce: Tests failed: 3 (1 new), passed: 120" {
		t.Fatalf("başarısız: %+v", r)
	}
	if !strings.Contains(lastLoc, ",branch:(name:main)") || strings.Contains(lastLoc, "canceled") {
		t.Fatalf("dal: %s", lastLoc)
	}
	if en := i18n.Message("en", r.Message); en != "TeamCity: Web_Derle (main) #43 failed: FAILURE, 5 min ago: Tests failed: 3 (1 new), passed: 120" {
		t.Fatalf("EN: %q", en)
	}
	body = list(bd("44", "ERROR", time.Minute, ""))
	if r = run(`{` + base + `}`); r.Up || r.Message != "TeamCity: Web_Derle #44 başarısız: ERROR, 1 dk önce" {
		t.Fatalf("error: %+v", r)
	}

	// İptal: kapalıyken geçilir, canceled_down ile hata ve locator canceled:any.
	body = list(bd("45", "UNKNOWN", time.Minute, `,"canceledInfo":{"text":"x"}`), bd("44", "SUCCESS", time.Hour, ""))
	if r = run(`{` + base + `}`); !r.Up || !strings.Contains(r.Message, "#44") {
		t.Fatalf("iptal geçilir: %+v", r)
	}
	if r = run(`{` + base + `,"canceled_down":true}`); r.Up || !strings.Contains(r.Message, "#45 başarısız: CANCELED") || !strings.HasSuffix(lastLoc, ",canceled:any") {
		t.Fatalf("canceled_down: %+v %s", r, lastLoc)
	}

	// Bayat.
	body = list(bd("42", "SUCCESS", 72*time.Hour, ""))
	r = run(`{` + base + `,"max_age_h":26}`)
	if r.Up || r.Message != "TeamCity: Web_Derle #42 son derleme 3 gün önce, en fazla 26 sa olmalı" {
		t.Fatalf("bayat: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "TeamCity: Web_Derle #42 last build 3 days ago, at most 26 h allowed" {
		t.Fatalf("EN: %q", en)
	}

	// Boş.
	body = `{"count":0}`
	r = run(`{` + base + `}`)
	if r.Up || r.Message != "TeamCity: Web_Derle için biten derleme yok" {
		t.Fatalf("boş: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "TeamCity: no finished builds for Web_Derle" {
		t.Fatalf("EN: %q", en)
	}

	// Misafir erişimi ve yol öneki.
	body = list(bd("7", "SUCCESS", time.Minute, ""))
	if r = run(`{"url":"` + srv.URL + `","build_type":"Acik"}`); !r.Up || lastPath != "/guestAuth/app/rest/builds" {
		t.Fatalf("misafir: %+v %s", r, lastPath)
	}
	if r = run(`{"url":"` + srv.URL + `/tc/","build_type":"Acik","token":"tok"}`); !r.Up {
		t.Fatalf("önek: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","build_type":"Kapali"}`); r.Up || !strings.Contains(r.Message, "misafir erişimi kapalı") {
		t.Fatalf("misafir kapalı: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","build_type":"A","token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Fatalf("401: %+v", r)
	}
	if r = run(`{` + `"url":"` + srv.URL + `","build_type":"Yok","token":"tok"}`); r.Up || r.Message != "TeamCity: derleme yapılandırması bulunamadı veya görme izni yok" {
		t.Fatalf("404: %+v", r)
	}
	if r = run(`{` + `"url":"` + srv.URL + `","build_type":"Html","token":"tok"}`); r.Up || !strings.Contains(r.Message, "TeamCity API") {
		t.Fatalf("html: %+v", r)
	}
	for _, m := range []string{
		"TeamCity misafir erişimi kapalı (HTTP 401): erişim belirteci girin",
		"TeamCity: derleme yapılandırması bulunamadı veya görme izni yok",
		"TeamCity yetki reddi (HTTP 401): erişim belirtecini ve proje görme iznini denetleyin",
	} {
		if i18n.Message("en", m) == m {
			t.Fatalf("EN yok: %s", m)
		}
	}
}

func TestTeamCityBuildNormalize(t *testing.T) {
	bad := []string{
		`{"url":"","build_type":"A"}`,
		`{"url":"ftp://x","build_type":"A"}`,
		`{"url":"https://x","build_type":""}`,
		`{"url":"https://x","build_type":"A-B"}`,
		`{"url":"https://x","build_type":"A","branch":"a,b"}`,
		`{"url":"https://x","build_type":"A","max_age_h":-1}`,
		`{"url":"https://x?a=1","build_type":"A"}`,
	}
	for _, b := range bad {
		if _, err := (teamcityBuildChecker{}).Normalize(json.RawMessage(b)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", b)
		}
	}
	for in, want := range map[string]string{
		"https://tc.x/buildConfiguration/Web_Derle?mode=builds":  "Web_Derle",
		"https://tc.x/viewType.html?buildTypeId=Web_Derle&tab=x": "Web_Derle",
		" Web_Derle ": "Web_Derle",
	} {
		raw, err := teamcityBuildChecker{}.Normalize(json.RawMessage(`{"url":"https://tc.x/","build_type":"` + in + `"}`))
		if err != nil {
			t.Fatal(in, err)
		}
		var c TeamCityBuildConfig
		json.Unmarshal(raw, &c)
		if c.BuildType != want || c.URL != "https://tc.x" {
			t.Fatalf("%s: %+v", in, c)
		}
		if tg := (teamcityBuildChecker{}).Target(raw); tg != "tc.x/Web_Derle" {
			t.Fatal(tg)
		}
	}
}
