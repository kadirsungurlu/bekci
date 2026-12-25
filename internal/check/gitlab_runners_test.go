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
	if r := run(`{` + base + `,"id":"yasak"}`); r.Up || r.Message != "GitLab belirtecinin rolü yetersiz (HTTP 403): grup ve projede en az Maintainer, tüm sunucu için yönetici olmalı" {
		t.Fatalf("403: %+v", r)
	} else if en := i18n.Message("en", r.Message); en != "GitLab token role is too low (HTTP 403): at least Maintainer in the group or project, administrator for the whole instance" {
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

func TestGitLabYapistirilanAdres(t *testing.T) {
	for raw, want := range map[string]string{
		"https://git.dene/users/sign_in":                 "https://git.dene",
		"https://git.dene/admin/runners?status=ONLINE#x": "https://git.dene",
		"https://git.dene/gitlab/-/readiness?all=1":      "https://git.dene/gitlab",
		"https://git.dene/groups/ekip/-/runners":         "https://git.dene",
		"https://git.dene/api/v4/":                       "https://git.dene",
		"https://git.dene/gitlab/":                       "https://git.dene/gitlab",
	} {
		if got := gitlabKoku(raw); got != want {
			t.Errorf("%s: %s, beklenen %s", raw, got, want)
		}
	}
	for _, c := range []struct{ url, scope, id, wantURL, wantID string }{
		{"", "group", "https://git.dene/groups/ekip/alt/-/runners?x=1", "https://git.dene", "ekip/alt"},
		{"https://git.dene", "group", "https://git.dene/ekip/alt", "https://git.dene", "ekip/alt"},
		{"https://git.dene/gl", "", "https://git.dene/gl/groups/ekip/-/runners", "https://git.dene/gl", "ekip"},
		{"", "project", "https://git.dene/ekip/web/-/settings/ci_cd#js-runners-settings", "https://git.dene", "ekip/web"},
		{"", "group", "ekip", "https://gitlab.com", "ekip"},
	} {
		in, _ := json.Marshal(map[string]string{"url": c.url, "scope": c.scope, "id": c.id, "token": "x"})
		raw, err := gitlabRunnersChecker{}.Normalize(in)
		if err != nil {
			t.Errorf("%+v: %v", c, err)
			continue
		}
		var g GitLabRunnersConfig
		json.Unmarshal(raw, &g)
		if g.URL != c.wantURL || g.ID != c.wantID {
			t.Errorf("%+v: %s %s", c, g.URL, g.ID)
		}
	}
	if _, err := (gitlabRunnersChecker{}).Normalize(json.RawMessage(`{"url":"https://a.dene","id":"https://b.dene/ekip","token":"x"}`)); err == nil {
		t.Error("başka sunucunun adresi kabul edildi")
	}
}

func TestGitLabRunnersAyniAd(t *testing.T) {
	on := gitlabRunner{ID: 1, Description: "derle", Status: "online"}
	old := gitlabRunner{ID: 2, Description: "Derle", Status: "stale"}
	for _, rs := range [][]gitlabRunner{{on, old}, {old, on}} {
		if up, m := gitlabRunnersVerdict(rs, "derle", 0); !up {
			t.Errorf("aynı adda biri çevrimiçi: %s", m)
		}
		if up, m := gitlabRunnersVerdict(rs, "#2", 0); up || !strings.Contains(m, "çevrimdışı") {
			t.Errorf("kimlikle seçim: %v %s", up, m)
		}
	}
}

func TestGitLabRunnersReddedildi(t *testing.T) {
	kapsam := gitlabRunnersStatus(403, "", []byte(`{"error":"insufficient_scope","error_description":"x","scope":"api read_api"}`))
	if !strings.Contains(kapsam, "read_api kapsamı gerekli") {
		t.Errorf("kapsam: %s", kapsam)
	}
	if m := gitlabRunnersStatus(502, "", nil); !strings.Contains(m, "Puma") {
		t.Errorf("502: %s", m)
	}
	for _, m := range []string{kapsam, gitlabRunnersStatus(502, "", nil), "GitLab: bu etiketleri taşıyan çalıştırıcı yok: a,b"} {
		if i18n.Message("en", m) == m {
			t.Errorf("çevirisi yok: %s", m)
		}
	}
}
