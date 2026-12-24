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

func TestDroneBuildCheck(t *testing.T) {
	body := "[]"
	var lastQuery string
	h := func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/api/repos/ozel/x/builds":
			if auth != "Bearer tok" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(body))
		case "/api/repos/ekip/web/builds", "/alt/api/repos/ekip/web/builds":
			lastQuery = r.URL.RawQuery
			w.Write([]byte(body))
		case "/api/repos/ekip/html/builds":
			w.Write([]byte(`<html></html>`))
		case "/api/repos/ekip/yonlen/builds":
			http.Redirect(w, r, "/login", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := droneBuildChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return droneBuildChecker{}.Check(context.Background(), raw)
	}
	bl := func(n int, st, ev, br string, age time.Duration, msg string) string {
		return fmt.Sprintf(`{"number":%d,"status":%q,"event":%q,"target":%q,"finished":%d,"message":%q}`,
			n, st, ev, br, time.Now().Add(-age).Unix(), msg)
	}
	list := func(ps ...string) string { return "[" + strings.Join(ps, ",") + "]" }
	base := `{"url":"` + srv.URL + `","repo":"ekip/web"`

	body = list(bl(12, "running", "push", "main", 0, ""), bl(11, "success", "push", "main", 2*time.Hour, "ok"))
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "#11 sonuç success") {
		t.Fatalf("başarılı: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Drone: ekip/web #11 result success, 2 h ago" {
		t.Fatalf("EN: %q", en)
	}
	if !strings.Contains(lastQuery, "page=1") || strings.Contains(lastQuery, "branch=") {
		t.Fatalf("sorgu: %s", lastQuery)
	}

	// Alt yolda çalışan sunucu.
	if r = run(`{"url":"` + srv.URL + `/alt/","repo":"ekip/web"}`); !r.Up {
		t.Fatalf("alt yol: %+v", r)
	}

	// Çekme isteği ve başka dal geçilir; dal süzgeci sorguya da eklenir.
	body = list(bl(15, "failure", "pull_request", "main", time.Minute, "pr"), bl(14, "failure", "push", "dev", time.Minute, "dev"),
		bl(13, "failure", "push", "main", 5*time.Minute, "Derleme kırıldı\nayrıntı"))
	r = run(base + `,"branch":"main"}`)
	if r.Up || !strings.Contains(r.Message, "#13 başarısız: failure") || strings.Contains(r.Message, "ayrıntı") {
		t.Fatalf("başarısız: %+v", r)
	}
	if !strings.Contains(lastQuery, "branch=main") {
		t.Fatalf("dal sorgusu: %s", lastQuery)
	}
	if en := i18n.Message("en", r.Message); en != "Drone: ekip/web (main) #13 failed: failure, 5 min ago: Derleme kırıldı" {
		t.Fatalf("EN: %q", en)
	}
	// Dalsız: çekme isteği geçilir, dev hatası görülür.
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "#14") {
		t.Fatalf("dalsız: %+v", r)
	}

	body = list(bl(5, "error", "cron", "main", time.Minute, ""), bl(4, "declined", "push", "main", time.Minute, ""))
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "#5 başarısız: error") {
		t.Fatalf("error: %+v", r)
	}

	// killed: kapalıyken geçilir, açıkken hata; bekleyen/onaysız geçilir.
	body = list(bl(9, "blocked", "push", "main", 0, ""), bl(8, "killed", "push", "main", time.Minute, ""), bl(7, "success", "push", "main", time.Hour, ""))
	if r = run(base + `}`); !r.Up || !strings.Contains(r.Message, "#7") {
		t.Fatalf("killed geçilmeli: %+v", r)
	}
	if r = run(base + `,"killed_down":true}`); r.Up || !strings.Contains(r.Message, "#8 başarısız: killed") {
		t.Fatalf("killed hata: %+v", r)
	}

	body = list(bl(3, "success", "push", "main", 72*time.Hour, ""))
	r = run(base + `,"max_age_h":26}`)
	if r.Up || !strings.Contains(r.Message, "26 sa") {
		t.Fatalf("bayat: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Drone: ekip/web #3 last build 3 days ago, at most 26 h allowed" {
		t.Fatalf("EN: %q", en)
	}

	body = "[]"
	if r = run(base + `}`); r.Up || i18n.Message("en", r.Message) != "Drone: no finished builds for ekip/web" {
		t.Fatalf("boş: %+v", r)
	}

	body = list(bl(2, "success", "push", "main", time.Minute, ""))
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
	if r = run(`{"url":"` + srv.URL + `","repo":"ekip/yok"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "enter an access token") {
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
		"Drone sunucu adresi gerekli",
		"Drone sunucu adresi http:// ya da https:// ile başlamalı",
		"Drone sunucu adresinde sorgu ya da kimlik olmamalı",
		"Drone erişim belirteci geçersiz",
	} {
		if i18n.Message("en", m) == m {
			t.Fatalf("EN yok: %s", m)
		}
	}
}

func TestDroneBuildNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"ekip/web":                          "ekip/web",
		" /ekip/web.git/ ":                  "ekip/web",
		"https://drone.example.com/a/b":     "a/b",
		"https://drone.example.com/a/b/124": "a/b",
	} {
		raw, err := droneBuildChecker{}.Normalize(json.RawMessage(`{"url":"https://ci.example.com/","repo":"` + in + `"}`))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c DroneBuildConfig
		json.Unmarshal(raw, &c)
		if c.Repo != want || c.URL != "https://ci.example.com" {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	for _, bad := range []string{`"repo":""`, `"repo":"tek"`, `"repo":"a/../b"`, `"repo":"a/b/c"`, `"repo":"a b/c"`, `"repo":"a/b","branch":"x y"`, `"repo":"a/b","max_age_h":-1`, `"repo":"a/b","url":"ftp://x"`} {
		cfg := `{"url":"https://ci.example.com",` + bad + `}`
		if strings.Contains(bad, `"url"`) {
			cfg = `{` + bad + `}`
		}
		if _, err := (droneBuildChecker{}).Normalize(json.RawMessage(cfg)); err == nil {
			t.Fatalf("hata bekleniyordu: %s", bad)
		}
	}
}

// Sunucu alanına yapıştırılan depo sayfası köke iner, alt yol korunur.
func TestDroneBuildURLRoot(t *testing.T) {
	for in, want := range map[string]string{
		"https://drone.example.com/a/b/12":  "https://drone.example.com",
		"https://drone.example.com/a/b":     "https://drone.example.com",
		"https://example.com/drone/a/b/3/1": "https://example.com/drone",
		"https://example.com/drone":         "https://example.com/drone",
		"https://example.com/a/bc":          "https://example.com/a/bc",
	} {
		raw, err := droneBuildChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `","repo":"a/b"}`))
		if err != nil {
			t.Fatal(err)
		}
		var c DroneBuildConfig
		json.Unmarshal(raw, &c)
		if c.URL != want {
			t.Errorf("%s: %s, beklenen %s", in, c.URL, want)
		}
	}
}
