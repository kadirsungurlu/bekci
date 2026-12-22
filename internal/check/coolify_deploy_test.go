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

func TestCoolifyDeployCheck(t *testing.T) {
	now := time.Now().UTC()
	dep := func(status, commit, msg string, ago time.Duration, pr int) string {
		return fmt.Sprintf(`{"deployment_uuid":"d","application_name":"web-api","status":%q,"commit":%q,"commit_message":%q,"pull_request_id":%d,"created_at":%q,"updated_at":%q}`,
			status, commit, msg, pr, now.Add(-ago).Format("2006-01-02T15:04:05.000000Z"), now.Add(-ago+time.Minute).Format("2006-01-02T15:04:05.000000Z"))
	}
	var list, lastQuery string
	body := ""
	code := http.StatusOK
	h := func(w http.ResponseWriter, r *http.Request) {
		lastQuery = r.URL.RequestURI()
		if r.Header.Get("Authorization") != "Bearer 1|ok" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"message":"Unauthenticated."}`))
			return
		}
		if body != "" {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		w.Write([]byte(`{"count":3,"deployments":[` + list + `]}`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()

	ch := coolifyDeployChecker{}
	run := func(cfg string) Result {
		t.Helper()
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	base := `{"url":"` + srv.URL + `","app":"x8k2m4abc","token":"1|ok"`
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	// Süren, kuyruktaki ve çekme isteği geçilir; finished başarılı; sorgu.
	list = dep("in_progress", "", "", time.Minute, 0) + "," + dep("queued", "", "", 30*time.Second, 0) + "," + dep("failed", "", "", 2*time.Minute, 7) + "," + dep("finished", "HEAD", "", time.Hour, 0)
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "web-api dağıtımı başarılı") || lastQuery != "/api/v1/deployments/applications/x8k2m4abc?skip=0&take=20" {
		t.Fatalf("finished: %+v %s", r, lastQuery)
	}
	if !strings.Contains(en(r), "deployment succeeded") {
		t.Fatalf("en: %s", en(r))
	}

	// Ters sıra gelse de en yeni sayılır; failed + commit iletisinin ilk satırı.
	list = dep("finished", "", "", 3*time.Hour, 0) + "," + dep("failed", "abcdef1234567", "Fix build\n\nayrıntı", 10*time.Minute, 0)
	r = run(base + `}`)
	if r.Up || !strings.Contains(r.Message, "başarısız") || !strings.HasSuffix(r.Message, ": Fix build") {
		t.Fatalf("failed: %+v", r)
	}
	if !strings.Contains(en(r), "latest deployment failed") {
		t.Fatalf("en: %s", en(r))
	}
	// İletisiz: kısa commit; HEAD ve boşta iletisiz biçim.
	list = dep("failed", "abcdef1234567", "", time.Minute, 0)
	if r = run(base + `}`); r.Up || !strings.HasSuffix(r.Message, ": commit abcdef1") {
		t.Fatalf("commit: %+v", r)
	}
	list = dep("failed", "HEAD", "", time.Minute, 0)
	if r = run(base + `}`); r.Up || !strings.HasSuffix(r.Message, "önce") {
		t.Fatalf("iletisiz: %+v", r)
	}

	// İptal: kapalıyken geçilir, açıkken down.
	list = dep("cancelled-by-user", "", "", time.Minute, 0) + "," + dep("finished", "", "", time.Hour, 0)
	if r = run(base + `}`); !r.Up {
		t.Fatalf("iptal geçilir: %+v", r)
	}
	if r = run(base + `,"canceled_down":true}`); r.Up || !strings.Contains(r.Message, "iptal") || !strings.Contains(en(r), "canceled") {
		t.Fatalf("iptal down: %+v", r)
	}

	// Bayat.
	list = dep("finished", "", "", 30*time.Hour, 0)
	if r = run(base + `,"max_age_h":24}`); r.Up || !strings.Contains(r.Message, "en fazla 24 sa") || !strings.Contains(en(r), "at most 24 h") {
		t.Fatalf("bayat: %+v", r)
	}

	// Biten yok / boş liste.
	list = dep("in_progress", "", "", time.Minute, 0)
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "biten dağıtım yok") {
		t.Fatalf("biten yok: %+v", r)
	}
	list = ""
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "x8k2m4abc için biten dağıtım yok") {
		t.Fatalf("boş: %+v", r)
	}

	// Düz dizi ve Laravel boşluklu zaman da çözülür.
	body = `[{"status":"finished","created_at":"` + now.Add(-time.Hour).Format("2006-01-02 15:04:05") + `"}]`
	if r = run(base + `}`); !r.Up {
		t.Fatalf("dizi: %+v", r)
	}

	// Yetki reddi.
	body = ""
	if r = run(`{"url":"` + srv.URL + `","app":"x8k2m4abc","token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Fatalf("401: %+v", r)
	}
	for _, tc := range []struct {
		code int
		body string
		want string
	}{
		{404, `{"message":"Application not found."}`, "bulunamadı"},
		{403, `{}`, "HTTP 403"},
		{429, `{}`, "429"},
		{302, ``, "yönlendirme"},
		{200, `<html></html>`, "gibi görünmüyor"},
		{200, `{}`, "gibi görünmüyor"},
		{200, `null`, "gibi görünmüyor"},
		{500, `{"message":"err"}`, "HTTP 500"},
	} {
		body, code = tc.body, tc.code
		if body == "" {
			body = " "
		}
		if r = run(base + `}`); r.Up || !strings.Contains(r.Message, tc.want) {
			t.Fatalf("%d %s: %+v", tc.code, tc.body, r)
		}
	}
}

func TestCoolifyDeployNormalize(t *testing.T) {
	ch := coolifyDeployChecker{}
	n, err := ch.Normalize(json.RawMessage(`{"app":"https://coolify.ornek.com/project/p1/environment/e1/application/k0abc123/deployment","token":" 1|t "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c CoolifyDeployConfig
	json.Unmarshal(n, &c)
	if c.URL != "https://coolify.ornek.com" || c.App != "k0abc123" || c.Token != "1|t" {
		t.Fatalf("adres: %+v", c)
	}
	if got := ch.Target(n); got != "coolify:coolify.ornek.com/k0abc123" {
		t.Fatalf("target: %s", got)
	}
	// Ayrı adres önceliklidir, /api/v1 soneki kırpılır.
	n, _ = ch.Normalize(json.RawMessage(`{"url":"https://ic.ornek:8000/api/v1/","app":"https://coolify.ornek.com/project/p/production/application/k0abc123","token":"t"}`))
	json.Unmarshal(n, &c)
	if c.URL != "https://ic.ornek:8000" {
		t.Fatalf("öncelik: %+v", c)
	}
	for _, bad := range []string{
		`{"url":"https://c.o","app":"","token":"t"}`,
		`{"url":"https://c.o","app":"a/b","token":"t"}`,
		`{"url":"https://c.o","app":"https://c.o/project/p","token":"t"}`,
		`{"app":"k0abc123","token":"t"}`,
		`{"url":"ftp://c.o","app":"k0abc123","token":"t"}`,
		`{"url":"https://u:p@c.o","app":"k0abc123","token":"t"}`,
		`{"url":"https://c.o","app":"k0abc123"}`,
		`{"url":"https://c.o","app":"k0abc123","token":"a b"}`,
		`{"url":"https://c.o","app":"k0abc123","token":"t","max_age_h":9000}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		}
	}
}
