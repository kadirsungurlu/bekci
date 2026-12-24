package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestGitHubRunnersCheck(t *testing.T) {
	body := ""
	var many []string
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer ghp_ok" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"message":"Bad credentials"}`))
			return
		}
		if r.Header.Get("X-GitHub-Api-Version") == "" || r.URL.Query().Get("per_page") != "100" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/orgs/acme/actions/runners", "/api/v3/repos/acme/web/actions/runners":
			w.Write([]byte(body))
		case "/orgs/buyuk/actions/runners":
			p := r.URL.Query().Get("page")
			var rs []string
			if p == "1" {
				rs = many[:100]
			} else if p == "2" {
				rs = many[100:]
			}
			fmt.Fprintf(w, `{"total_count":%d,"runners":[%s]}`, len(many), strings.Join(rs, ","))
		case "/orgs/sinir/actions/runners":
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"message":"API rate limit exceeded"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"message":"Not Found"}`))
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := githubRunnersChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return githubRunnersChecker{}.Check(context.Background(), raw)
	}
	base := `"api_url":"` + srv.URL + `/","token":"ghp_ok"`
	cfg := `{` + base + `,"owner":"acme"}`
	body = `{"total_count":2,"runners":[{"id":1,"name":"r1","status":"online","busy":true},{"id":2,"name":"r2","status":"online","busy":false}]}`
	ok := "GitHub Actions: 2 çalıştırıcı çevrimiçi (1 meşgul)"
	if r := run(cfg); !r.Up || r.Message != ok {
		t.Fatalf("temiz: %+v", r)
	}
	if en := i18n.Message("en", ok); en != "GitHub Actions: 2 runners online (1 busy)" {
		t.Fatalf("çeviri: %q", en)
	}
	body = `{"total_count":3,"runners":[{"name":"r1","status":"online"},{"name":"zz","status":"offline"},{"name":"ab","status":"offline"}]}`
	down := "GitHub Actions: 2 çalıştırıcı çevrimdışı: ab, zz"
	if r := run(cfg); r.Up || r.Message != down {
		t.Fatalf("çevrimdışı: %+v", r)
	}
	if en := i18n.Message("en", down); en != "GitHub Actions: 2 runners offline: ab, zz" {
		t.Fatalf("çeviri: %q", en)
	}
	// en az çevrimiçi: çevrimdışılar tolere edilir
	if r := run(`{` + base + `,"owner":"acme","min_online":1}`); !r.Up {
		t.Fatalf("min 1: %+v", r)
	}
	if r := run(`{` + base + `,"owner":"acme","min_online":2}`); r.Up || r.Message != "GitHub Actions: 1 çalıştırıcı çevrimiçi, en az 2 olmalı" {
		t.Fatalf("min 2: %+v", r)
	}
	// süzgeç: büyük/küçük harf, bulunamayan, çevrimdışı
	if r := run(`{` + base + `,"owner":"acme","runners":" R1 "}`); !r.Up || r.Message != "GitHub Actions: 1 çalıştırıcı çevrimiçi (0 meşgul)" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(`{` + base + `,"owner":"acme","runners":"r1,yok"}`); r.Up || r.Message != "GitHub Actions: çalıştırıcı bulunamadı: yok" {
		t.Fatalf("süzgeç yok: %+v", r)
	}
	if r := run(`{` + base + `,"owner":"acme","runners":"r1,zz"}`); r.Up || r.Message != "GitHub Actions: 1 çalıştırıcı çevrimdışı: zz" {
		t.Fatalf("süzgeç çevrimdışı: %+v", r)
	}
	body = `{"total_count":0,"runners":[]}`
	if r := run(cfg); r.Up || r.Message != "GitHub Actions: kayıtlı çalıştırıcı yok" {
		t.Fatalf("boş: %+v", r)
	}
	// depo + GHES yolu
	body = `{"total_count":1,"runners":[{"name":"w","status":"online"}]}`
	if r := run(`{"api_url":"` + srv.URL + `/api/v3","token":"ghp_ok","owner":"acme","repo":"web"}`); !r.Up {
		t.Fatalf("depo: %+v", r)
	}
	// sayfalama
	for i := 0; i < 130; i++ {
		many = append(many, fmt.Sprintf(`{"name":"n%03d","status":"online","busy":%v}`, i, i%2 == 0))
	}
	if r := run(`{` + base + `,"owner":"buyuk"}`); !r.Up || r.Message != "GitHub Actions: 130 çalıştırıcı çevrimiçi (65 meşgul)" {
		t.Fatalf("sayfa: %+v", r)
	}
	if r := run(`{"api_url":"` + srv.URL + `","token":"yanlis","owner":"acme"}`); r.Up || r.Message != "GitHub belirteci reddedildi (HTTP 401)" {
		t.Fatalf("401: %+v", r)
	}
	if r := run(`{` + base + `,"owner":"sinir"}`); r.Up || r.Message != "GitHub erişimi reddetti (HTTP 403): API rate limit exceeded" {
		t.Fatalf("403: %+v", r)
	} else if en := i18n.Message("en", r.Message); en != "GitHub denied access (HTTP 403): API rate limit exceeded" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(`{` + base + `,"owner":"baska"}`); r.Up || !strings.Contains(r.Message, "bulunamadı") {
		t.Fatalf("404: %+v", r)
	}
	body = `<html>giris</html>`
	if r := run(cfg); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("GitHub değil: %+v", r)
	}
}

func TestGitHubRunnersNormalize(t *testing.T) {
	raw, err := githubRunnersChecker{}.Normalize(json.RawMessage(`{"owner":" acme ","token":" ghp_x ","runners":" a , ,b "}`))
	var c GitHubRunnersConfig
	json.Unmarshal(raw, &c)
	if err != nil || c.APIURL != "https://api.github.com" || c.Owner != "acme" || c.Token != "ghp_x" || c.Runners != "a,b" {
		t.Fatalf("%+v %v", c, err)
	}
	if tg := (githubRunnersChecker{}).Target(raw); tg != "acme" {
		t.Fatalf("hedef: %q", tg)
	}
	for _, bad := range []string{`{}`, `{"owner":"acme"}`, `{"owner":"a b/c","token":"x"}`, `{"owner":"acme","repo":"..","token":"x"}`, `{"owner":"acme","token":"a b"}`, `{"api_url":"ftp://h","owner":"a","token":"x"}`, `{"api_url":"https://u:p@h","owner":"a","token":"x"}`, `{"owner":"a","token":"x","min_online":-1}`} {
		if _, err := (githubRunnersChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}
