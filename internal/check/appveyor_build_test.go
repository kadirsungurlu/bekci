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

func TestAppVeyorBuildCheck(t *testing.T) {
	body := `{"project":{"projectId":1},"builds":[]}`
	var lastQuery string
	h := func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/api/projects/ozel/x/history":
			if auth != "Bearer tok" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(body))
		case "/api/projects/ekip/web/history", "/av/api/projects/ekip/web/history":
			lastQuery = r.URL.RawQuery
			w.Write([]byte(body))
		case "/api/projects/ekip/html/history":
			w.Write([]byte(`<html></html>`))
		case "/api/projects/ekip/bos/history":
			w.Write([]byte(`{"builds":[]}`))
		case "/api/projects/ekip/yonlen/history":
			http.Redirect(w, r, "/login", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := appveyorBuildChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return appveyorBuildChecker{}.Check(context.Background(), raw)
	}
	bl := func(v, st, br, pr string, age time.Duration, msg string) string {
		fin := time.Now().Add(-age).UTC().Format("2006-01-02T15:04:05.0000000+00:00")
		if st == "running" || st == "queued" {
			fin = ""
		}
		return fmt.Sprintf(`{"version":%q,"status":%q,"branch":%q,"pullRequestId":%q,"finished":%q,"message":%q}`,
			v, st, br, pr, fin, msg)
	}
	list := func(ps ...string) string {
		return `{"project":{"projectId":1},"builds":[` + strings.Join(ps, ",") + "]}"
	}
	base := `{"url":"` + srv.URL + `","project":"ekip/web"`

	body = list(bl("1.0.12", "running", "main", "", 0, ""), bl("1.0.11", "success", "main", "", 2*time.Hour, "ok"))
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "1.0.11 sonuç success") {
		t.Fatalf("başarılı: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "AppVeyor: ekip/web 1.0.11 result success, 2 h ago" {
		t.Fatalf("EN: %q", en)
	}
	if !strings.Contains(lastQuery, "recordsNumber=100") || strings.Contains(lastQuery, "branch=") {
		t.Fatalf("sorgu: %s", lastQuery)
	}

	// Server alt yolu, sondaki /api atılır.
	if r = run(`{"url":"` + srv.URL + `/av/api/","project":"ekip/web"}`); !r.Up {
		t.Fatalf("alt yol: %+v", r)
	}

	// Başarısız + commit iletisi.
	body = list(bl("1.0.13", "failed", "main", "", 30*time.Minute, "testler kırıldı\nayrıntı"), bl("1.0.12", "success", "main", "", time.Hour, ""))
	r = run(base + `}`)
	if r.Up || !strings.Contains(r.Message, "1.0.13 başarısız: failed") || !strings.Contains(r.Message, ": testler kırıldı") || strings.Contains(r.Message, "ayrıntı") {
		t.Fatalf("başarısız: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "AppVeyor: ekip/web 1.0.13 failed: failed, 30 min ago") {
		t.Fatalf("EN başarısız: %q", en)
	}

	// Çekme isteği ve başka dal geçilir; dal sorguya girer.
	body = list(bl("9", "failed", "main", "42", time.Minute, ""), bl("8", "failed", "dev", "", time.Minute, ""), bl("7", "success", "main", "", time.Hour, ""))
	if r = run(base + `,"branch":"main"}`); !r.Up || !strings.Contains(r.Message, "ekip/web (main) 7 sonuç") {
		t.Fatalf("dal: %+v", r)
	}
	if !strings.Contains(lastQuery, "branch=main") {
		t.Fatalf("dal sorgusu: %s", lastQuery)
	}

	// İptal: kapalıyken geçilir, açıkken hata.
	body = list(bl("5", "cancelled", "main", "", time.Minute, ""), bl("4", "success", "main", "", time.Hour, ""))
	if r = run(base + `}`); !r.Up || !strings.Contains(r.Message, " 4 sonuç") {
		t.Fatalf("iptal geçilir: %+v", r)
	}
	if r = run(base + `,"cancelled_down":true}`); r.Up || !strings.Contains(r.Message, "başarısız: cancelled") {
		t.Fatalf("iptal hata: %+v", r)
	}

	// Bayat.
	body = list(bl("3", "success", "main", "", 30*time.Hour, ""))
	if r = run(base + `,"max_age_h":26}`); r.Up || !strings.Contains(r.Message, "en fazla 26 sa") {
		t.Fatalf("bayat: %+v", r)
	}

	// Biten derleme yok.
	body = list(bl("2", "queued", "main", "", 0, ""))
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "biten derleme yok") {
		t.Fatalf("boş: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "AppVeyor: no finished builds for ekip/web" {
		t.Fatalf("EN boş: %q", en)
	}

	// Belirteç: yoksa 401 ipucu, varsa geçer (Bearer öneki atılır).
	body = list(bl("1", "success", "main", "", time.Hour, ""))
	if r = run(`{"url":"` + srv.URL + `","project":"ozel/x"}`); r.Up || !strings.Contains(r.Message, "API belirteci girin") {
		t.Fatalf("belirteçsiz: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","project":"ozel/x","token":"Bearer tok"}`); !r.Up {
		t.Fatalf("belirteçli: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","project":"ozel/x","token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "proje erişimini") {
		t.Fatalf("yanlış belirteç: %+v", r)
	}

	for cfg, want := range map[string]string{
		`"project":"ekip/yok"`:    "proje bulunamadı",
		`"project":"ekip/html"`:   "gibi görünmüyor",
		`"project":"ekip/bos"`:    "gibi görünmüyor",
		`"project":"ekip/yonlen"`: "yönlendirme",
	} {
		r = run(`{"url":"` + srv.URL + `",` + cfg + `}`)
		if r.Up || !strings.Contains(r.Message, want) {
			t.Fatalf("%s: %+v", cfg, r)
		}
		if en := i18n.Message("en", r.Message); en == r.Message {
			t.Fatalf("EN çeviri yok: %q", en)
		}
	}
}

func TestAppVeyorBuildNormalize(t *testing.T) {
	norm := func(cfg string) (AppVeyorBuildConfig, error) {
		var c AppVeyorBuildConfig
		raw, err := appveyorBuildChecker{}.Normalize(json.RawMessage(cfg))
		if err == nil {
			json.Unmarshal(raw, &c)
		}
		return c, err
	}
	c, err := norm(`{"project":"https://ci.appveyor.com/project/ekip/web/build/1.0.5"}`)
	if err != nil || c.URL != appveyorDefaultURL || c.Project != "ekip/web" {
		t.Fatalf("adres: %+v %v", c, err)
	}
	if c, err = norm(`{"url":"https://www.appveyor.com/","project":"ekip/web"}`); err != nil || c.URL != appveyorDefaultURL {
		t.Fatalf("site adresi: %+v %v", c, err)
	}
	if c, _ = norm(`{"project":"https://ci.appveyor.com/api/projects/ekip/web/history"}`); c.Project != "ekip/web" {
		t.Fatalf("API adresi: %+v", c)
	}
	if c, _ = norm(`{"project":"ekip/web","token":" Bearer abc "}`); c.Token != "abc" {
		t.Fatalf("belirteç: %q", c.Token)
	}
	if got := (appveyorBuildChecker{}).Target(json.RawMessage(`{"url":"https://ci.appveyor.com","project":"ekip/web"}`)); got != "ci.appveyor.com/ekip/web" {
		t.Fatalf("hedef: %s", got)
	}
	for _, bad := range []string{
		`{"project":""}`,
		`{"project":"tek"}`,
		`{"project":"a/../b"}`,
		`{"project":"a/b/c"}`,
		`{"url":"ftp://x","project":"a/b"}`,
		`{"url":"https://u:p@x","project":"a/b"}`,
		`{"url":"https://x?a=1","project":"a/b"}`,
		`{"project":"a/b","branch":"a b"}`,
		`{"project":"a/b","token":"a b"}`,
		`{"project":"a/b","max_age_h":-1}`,
	} {
		if _, err := norm(bad); err == nil {
			t.Fatalf("kabul edildi: %s", bad)
		}
	}
}
