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

func TestNorthflankBuildCheck(t *testing.T) {
	now := time.Now().UTC()
	bld := func(status, branch, sha, msg string, ago time.Duration) string {
		return fmt.Sprintf(`{"id":"b","status":%q,"concluded":true,"branch":%q,"sha":%q,"message":%q,"createdAt":%q,"concludedAt":%q}`,
			status, branch, sha, msg, now.Add(-ago).Format(time.RFC3339Nano), now.Add(-ago+time.Minute).Format(time.RFC3339Nano))
	}
	var list, lastQuery string
	body := ""
	code := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastQuery = r.URL.RequestURI()
		if r.Header.Get("Authorization") != "Bearer nf-ok" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":{"status":401}}`))
			return
		}
		if body != "" {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		w.Write([]byte(`{"data":{"builds":[` + list + `]},"pagination":{"hasNextPage":false}}`))
	}))
	defer srv.Close()
	old := northflankAPI
	northflankAPI = srv.URL
	defer func() { northflankAPI = old }()

	ch := northflankBuildChecker{}
	run := func(cfg string) Result {
		t.Helper()
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	base := `{"project":"shop","service":"web-api","token":"nf-ok"`
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	// Süren geçilir, SUCCESS başarılı; yol.
	list = bld("BUILDING", "main", "", "", time.Minute) + "," + bld("SUCCESS", "main", "abc", "", time.Hour)
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "web-api derlemesi başarılı") || lastQuery != "/v1/projects/shop/services/web-api/build?per_page=20" {
		t.Fatalf("success: %+v %s", r, lastQuery)
	}
	if !strings.Contains(en(r), "build succeeded") {
		t.Fatalf("en: %s", en(r))
	}
	// Ters sıra + FAILURE commit iletisinin ilk satırı.
	list = bld("SUCCESS", "main", "", "", 3*time.Hour) + "," + bld("FAILURE", "main", "deadbeef1234", "Fix login\n\nbody", 10*time.Minute)
	r = run(base + `}`)
	if r.Up || !strings.Contains(r.Message, "başarısız") || !strings.HasSuffix(r.Message, ": Fix login") {
		t.Fatalf("failure: %+v", r)
	}
	if !strings.Contains(en(r), "latest build failed") {
		t.Fatalf("en: %s", en(r))
	}
	// İletisiz: kısa commit.
	list = bld("FAILURE", "main", "deadbeef1234", "", time.Minute)
	if r = run(base + `}`); r.Up || !strings.HasSuffix(r.Message, "commit deadbee") {
		t.Fatalf("sha: %+v", r)
	}
	// ABORTED seçimli.
	list = bld("ABORTED", "main", "", "", time.Minute) + "," + bld("SUCCESS", "main", "", "", time.Hour)
	if r = run(base + `}`); !r.Up {
		t.Fatalf("aborted skip: %+v", r)
	}
	if r = run(base + `,"canceled_down":true}`); r.Up || !strings.Contains(r.Message, "iptal") || !strings.Contains(en(r), "canceled") {
		t.Fatalf("aborted down: %+v", r)
	}
	// Dal süzgeci.
	list = bld("FAILURE", "dev", "", "", time.Minute) + "," + bld("SUCCESS", "main", "", "", time.Hour)
	if r = run(base + `,"branch":"main"}`); !r.Up || !strings.Contains(r.Message, "web-api (main)") {
		t.Fatalf("branch: %+v", r)
	}
	// Durumsuz, concluded + success=false.
	list = `{"id":"x","concluded":true,"success":false,"createdAt":"` + now.Format(time.RFC3339) + `"}`
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "başarısız") {
		t.Fatalf("concluded: %+v", r)
	}
	// Bayat.
	list = bld("SUCCESS", "main", "", "", 50*time.Hour)
	if r = run(base + `,"max_age_h":24}`); r.Up || !strings.Contains(r.Message, "en fazla 24 sa") || !strings.Contains(en(r), "at most 24 h") {
		t.Fatalf("stale: %+v", r)
	}
	// Biten yok / boş.
	list = bld("BUILDING", "main", "", "", time.Minute)
	if r = run(base + `}`); r.Up || !strings.Contains(en(r), "no finished build") {
		t.Fatalf("none: %+v", r)
	}
	list = ""
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "biten derleme yok") {
		t.Fatalf("empty: %+v", r)
	}
	// Yetki reddi.
	if r = run(`{"project":"shop","service":"web-api","token":"bad"}`); r.Up || !strings.Contains(r.Message, "yetki reddi (HTTP 401)") || !strings.Contains(en(r), "access denied") {
		t.Fatalf("401: %+v", r)
	}
	for _, tc := range []struct {
		code int
		body string
		want string
	}{
		{403, `{}`, "HTTP 403"},
		{404, `{}`, "bulunamadı"},
		{429, `{}`, "429"},
		{302, ``, "yönlendirme"},
		{200, `<html>`, "gibi görünmüyor"},
		{200, `{}`, "gibi görünmüyor"},
		{200, `{"data":{}}`, "gibi görünmüyor"},
		{500, `{"data":{"builds":[]}}`, "HTTP 500"},
	} {
		body, code = tc.body, tc.code
		if tc.body == "" {
			body = " "
		}
		if r = run(base + `}`); r.Up || !strings.Contains(r.Message, tc.want) {
			t.Fatalf("%d %s: %+v", tc.code, tc.body, r)
		}
		if en(r) == r.Message && !strings.HasPrefix(r.Message, "Northflank istek") {
			t.Fatalf("çeviri yok: %s", r.Message)
		}
	}
}

func TestNorthflankBuildNormalize(t *testing.T) {
	ch := northflankBuildChecker{}
	n, err := ch.Normalize(json.RawMessage(`{"service":"https://app.northflank.com/t/acme/project/shop/services/web-api/builds","token":" nf "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c NorthflankBuildConfig
	json.Unmarshal(n, &c)
	if c.Project != "shop" || c.Service != "web-api" || c.Token != "nf" {
		t.Fatalf("%+v", c)
	}
	if tg := ch.Target(n); tg != "northflank:shop/web-api" {
		t.Fatal(tg)
	}
	for _, bad := range []string{
		`{"service":"web-api","token":"x"}`,
		`{"project":"shop","service":"","token":"x"}`,
		`{"project":"shop","service":"web api","token":"x"}`,
		`{"project":"Sh_op","service":"web","token":"x"}`,
		`{"project":"shop","service":"web"}`,
		`{"service":"https://app.northflank.com/t/acme/project/shop","token":"x"}`,
		`{"service":"ftp://x/project/a/services/b","token":"x"}`,
		`{"project":"shop","service":"web","token":"x","max_age_h":9000}`,
		`{"project":"shop","service":"web","token":"x","branch":"a b"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edildi: %s", bad)
		}
	}
}
