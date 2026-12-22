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

func TestGitLabRunnersCheck(t *testing.T) {
	body := ""
	var many []string
	var gotTags string
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("PRIVATE-TOKEN") != "glpat-ok" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"message":"401 Unauthorized"}`))
			return
		}
		if r.URL.Query().Get("per_page") != "100" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		gotTags = r.URL.Query().Get("tag_list")
		switch r.URL.EscapedPath() {
		case "/api/v4/groups/acme/runners", "/gl/api/v4/projects/acme%2Fweb/runners", "/api/v4/runners/all":
			w.Write([]byte(body))
		case "/api/v4/groups/buyuk/runners":
			p := r.URL.Query().Get("page")
			var rs []string
			if p == "1" {
				rs = many[:100]
				w.Header().Set("X-Next-Page", "2")
			} else if p == "2" {
				rs = many[100:]
			}
			fmt.Fprintf(w, `[%s]`, strings.Join(rs, ","))
		case "/api/v4/groups/yasak/runners":
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"message":"403 Forbidden"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"message":"404 Group Not Found"}`))
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := gitlabRunnersChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return gitlabRunnersChecker{}.Check(context.Background(), raw)
	}
	base := `"url":"` + srv.URL + `/","token":"glpat-ok"`
	cfg := `{` + base + `,"id":"acme"}`
	body = `[{"id":1,"description":"r1","status":"online","paused":false},{"id":2,"description":"r2","status":"online"},{"id":3,"description":"eski","status":"offline","paused":true}]`
	ok := "GitLab: 2 çalıştırıcı çevrimiçi (1 duraklatılmış)"
	if r := run(cfg); !r.Up || r.Message != ok {
		t.Fatalf("temiz: %+v", r)
	}
	if en := i18n.Message("en", ok); en != "GitLab: 2 runners online (1 paused)" {
		t.Fatalf("çeviri: %q", en)
	}
	body = `[{"id":1,"description":"r1","status":"online"},{"id":2,"description":"zz","status":"offline"},{"id":7,"description":"","status":"stale"},{"id":4,"description":"ab","status":"never_contacted","active":true}]`
	down := "GitLab: 3 çalıştırıcı çevrimdışı: #7, ab, zz"
	if r := run(cfg); r.Up || r.Message != down {
		t.Fatalf("çevrimdışı: %+v", r)
	}
	if en := i18n.Message("en", down); en != "GitLab: 3 runners offline: #7, ab, zz" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(`{` + base + `,"id":"acme","min_online":1}`); !r.Up {
		t.Fatalf("min 1: %+v", r)
	}
	if r := run(`{` + base + `,"id":"acme","min_online":2}`); r.Up || r.Message != "GitLab: 1 çalıştırıcı çevrimiçi, en az 2 olmalı" {
		t.Fatalf("min 2: %+v", r)
	}
	if r := run(`{` + base + `,"id":"acme","runners":" R1 "}`); !r.Up || r.Message != "GitLab: 1 çalıştırıcı çevrimiçi (0 duraklatılmış)" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(`{` + base + `,"id":"acme","runners":"r1,yok"}`); r.Up || r.Message != "GitLab: çalıştırıcı bulunamadı ya da duraklatılmış: yok" {
		t.Fatalf("süzgeç yok: %+v", r)
	}
	if r := run(`{` + base + `,"id":"acme","runners":"r1,zz"}`); r.Up || r.Message != "GitLab: 1 çalıştırıcı çevrimdışı: zz" {
		t.Fatalf("süzgeç çevrimdışı: %+v", r)
	}
	// etiket süzgeci GitLab'a gider
	body = `[{"id":1,"description":"r1","status":"online","active":false}]`
	if r := run(`{` + base + `,"id":"acme","tags":" docker , linux "}`); r.Up || r.Message != "GitLab: etkin çalıştırıcı yok (1 duraklatılmış)" || gotTags != "docker,linux" {
		t.Fatalf("etiket: %+v %q", r, gotTags)
	}
	body = `[]`
	if r := run(cfg); r.Up || r.Message != "GitLab: kayıtlı çalıştırıcı yok" {
		t.Fatalf("boş: %+v", r)
	}
	// proje yolu (kodlanmış) + yol öneki + örnek kapsamı
	body = `[{"id":1,"description":"w","status":"online"}]`
	if r := run(`{"url":"` + srv.URL + `/gl/api/v4","token":"glpat-ok","scope":"project","id":"acme/web"}`); !r.Up {
		t.Fatalf("proje: %+v", r)
	}
	if r := run(`{` + base + `,"scope":"instance","id":"x"}`); !r.Up {
		t.Fatalf("örnek: %+v", r)
	}
	for i := 0; i < 130; i++ {
		many = append(many, fmt.Sprintf(`{"id":%d,"description":"n%03d","status":"online"}`, i, i))
	}
	if r := run(`{` + base + `,"id":"buyuk"}`); !r.Up || r.Message != "GitLab: 130 çalıştırıcı çevrimiçi (0 duraklatılmış)" {
		t.Fatalf("sayfa: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","token":"yanlis","id":"acme"}`); r.Up || r.Message != "GitLab belirteci reddedildi (HTTP 401)" {
		t.Fatalf("401: %+v", r)
	}
	if r := run(`{` + base + `,"id":"yasak"}`); r.Up || r.Message != "GitLab erişimi reddetti (HTTP 403): 403 Forbidden" {
		t.Fatalf("403: %+v", r)
	} else if en := i18n.Message("en", r.Message); en != "GitLab denied access (HTTP 403): 403 Forbidden" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(`{` + base + `,"id":"baska"}`); r.Up || !strings.Contains(r.Message, "bulunamadı") {
		t.Fatalf("404: %+v", r)
	}
	body = `<html>giris</html>`
	if r := run(cfg); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("GitLab değil: %+v", r)
	}
}

func TestGitLabRunnersNormalize(t *testing.T) {
	raw, err := gitlabRunnersChecker{}.Normalize(json.RawMessage(`{"id":" /grup/alt/ ","token":" glpat-x ","runners":" a , ,b "}`))
	var c GitLabRunnersConfig
	json.Unmarshal(raw, &c)
	if err != nil || c.URL != "https://gitlab.com" || c.Scope != "group" || c.ID != "grup/alt" || c.Token != "glpat-x" || c.Runners != "a,b" {
		t.Fatalf("%+v %v", c, err)
	}
	if tg := (gitlabRunnersChecker{}).Target(raw); tg != "gitlab.com/grup/alt" {
		t.Fatalf("hedef: %q", tg)
	}
	for _, bad := range []string{`{}`, `{"id":"acme"}`, `{"id":"a/../b","token":"x"}`, `{"id":"a b","token":"x"}`, `{"scope":"kok","id":"a","token":"x"}`, `{"id":"acme","token":"a b"}`, `{"url":"ftp://h","id":"a","token":"x"}`, `{"url":"https://u:p@h","id":"a","token":"x"}`, `{"id":"a","token":"x","min_online":-1}`} {
		if _, err := (gitlabRunnersChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}
