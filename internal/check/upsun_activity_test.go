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

func TestUpsunActivityCheck(t *testing.T) {
	now := time.Now().UTC()
	act := func(typ, state, result, text string, ago time.Duration) string {
		return fmt.Sprintf(`{"id":"a","type":%q,"state":%q,"result":%q,"created_at":%q,"completed_at":%q,"text":%q}`,
			typ, state, result, now.Add(-ago-time.Minute).Format(time.RFC3339), now.Add(-ago).Format(time.RFC3339), text)
	}
	var list, lastQuery, lastAuth, lastForm string
	exchanges := 0
	body := ""
	code := http.StatusOK
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth2/token" {
			exchanges++
			r.ParseForm()
			lastForm = r.Form.Get("grant_type")
			if u, _, _ := r.BasicAuth(); r.Method != http.MethodPost || u != "platform-api-user" || r.Form.Get("api_token") != "tk_ok" {
				w.WriteHeader(http.StatusBadRequest)
				w.Write([]byte(`{"error":"invalid_grant"}`))
				return
			}
			w.Write([]byte(`{"access_token":"at1","expires_in":900,"token_type":"bearer"}`))
			return
		}
		lastQuery, lastAuth = r.URL.RequestURI(), r.Header.Get("Authorization")
		if body != "" {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		w.Write([]byte(`[` + list + `]`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	oa, op := upsunAuthURL, upsunAPIURL
	upsunAuthURL = func(string) string { return srv.URL }
	upsunAPIURL = func(string) string { return srv.URL }
	defer func() { upsunAuthURL, upsunAPIURL = oa, op }()

	ch := upsunActivityChecker{}
	run := func(cfg string) Result {
		t.Helper()
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	base := `{"project":"abcdefgh12345","environment":"main","token":"tk_ok"`
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	// Süren geçilir, yedek geçilir, success başarılı; sorgu, Bearer, grant.
	list = act("environment.push", "in_progress", "", "", 0) + "," + act("environment.backup", "complete", "failure", "", time.Minute) + "," +
		act("environment.push", "complete", "success", "Kadir pushed to main", time.Hour)
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "başarılı (environment.push)") || lastQuery != "/projects/abcdefgh12345/environments/main/activities?count=50" ||
		lastAuth != "Bearer at1" || lastForm != "api_token" {
		t.Fatalf("success: %+v %s %s %s", r, lastQuery, lastAuth, lastForm)
	}
	if !strings.Contains(en(r), "latest activity succeeded") {
		t.Fatalf("success EN: %s", en(r))
	}
	run(base + `}`)
	if exchanges != 1 {
		t.Fatalf("önbellek: %d değişim", exchanges)
	}
	// Başarısız; açıklama HTML'siz, sıra created_at'e göre.
	list = act("environment.redeploy", "complete", "success", "", 2*time.Hour) + "," +
		act("environment.push", "complete", "failure", "<user>Kadir</user> pushed  to <environment>main</environment>", time.Minute)
	if r = run(base + `}`); r.Up || !strings.HasSuffix(r.Message, ": Kadir pushed to main") || !strings.Contains(r.Message, "(environment.push)") ||
		!strings.Contains(en(r), "latest activity failed") {
		t.Fatalf("failure: %+v %s", r, en(r))
	}
	list = act("environment.push", "complete", "failure", "", time.Minute)
	if r = run(base + `}`); r.Up || strings.HasSuffix(r.Message, ": ") || !strings.Contains(en(r), "latest activity failed") {
		t.Fatalf("açıklamasız: %+v %s", r, en(r))
	}
	// cron varsayılan geçilir, crons_down ile sayılır.
	list = act("environment.cron", "complete", "failure", "cron", time.Minute) + "," + act("environment.push", "complete", "success", "", time.Hour)
	if r = run(base + `}`); !r.Up {
		t.Fatalf("cron geçilmeli: %+v", r)
	}
	if r = run(base + `,"crons_down":true}`); r.Up || !strings.Contains(r.Message, "environment.cron") {
		t.Fatalf("crons_down: %+v", r)
	}
	// cancelled kapalıyken geçilir, açıkken düşer.
	list = act("environment.push", "cancelled", "failure", "", time.Minute) + "," + act("environment.push", "complete", "success", "", time.Hour)
	if r = run(base + `}`); !r.Up {
		t.Fatalf("cancelled geçilmeli: %+v", r)
	}
	if r = run(base + `,"canceled_down":true}`); r.Up || !strings.Contains(en(r), "was canceled") {
		t.Fatalf("canceled_down: %+v %s", r, en(r))
	}
	// Bayat.
	list = act("environment.push", "complete", "success", "", 3*time.Hour)
	if r = run(base + `,"max_age_h":1}`); r.Up || !strings.Contains(en(r), "at most 1 h") {
		t.Fatalf("bayat: %+v %s", r, en(r))
	}
	// Biten yok / boş.
	for _, l := range []string{act("environment.push", "pending", "", "", 0), ""} {
		list = l
		if r = run(base + `}`); r.Up || !strings.Contains(en(r), "no finished activity") {
			t.Fatalf("biten yok %q: %+v", l, r)
		}
	}
	// Yanlış belirteç.
	if r = run(`{"project":"abcdefgh12345","token":"yanlis"}`); r.Up || !strings.Contains(en(r), "token was rejected (HTTP 400)") {
		t.Fatalf("yetki: %+v %s", r, en(r))
	}
	// API 401 önbelleği siler.
	body, code = `{}`, 401
	if r = run(base + `}`); r.Up || !strings.Contains(en(r), "access denied (HTTP 401)") {
		t.Fatalf("401: %+v %s", r, en(r))
	}
	body = ""
	ex := exchanges
	if run(base + `}`); exchanges != ex+1 {
		t.Fatalf("401 sonrası yenileme yok: %d %d", exchanges, ex)
	}
	for _, tc := range []struct {
		code int
		body string
		want string
	}{
		{404, `{}`, "not found"},
		{403, `{}`, "access denied (HTTP 403)"},
		{429, `{}`, "rate limit"},
		{302, ``, "redirect"},
		{200, `<html></html>`, "does not look like"},
		{200, `{}`, "does not look like"},
		{200, `null`, "does not look like"},
		{500, `[]`, "does not look like"},
	} {
		body, code = tc.body, tc.code
		if tc.body == "" {
			body = " "
		}
		if r = run(base + `}`); r.Up || !strings.Contains(en(r), tc.want) {
			t.Fatalf("%d %s: %+v %s", tc.code, tc.body, r, en(r))
		}
	}
}

func TestUpsunActivityNormalize(t *testing.T) {
	ch := upsunActivityChecker{}
	for _, tc := range []struct{ in, project, env, vendor string }{
		{`{"project":" ABCDEFGH12345 ","token":" k "}`, "abcdefgh12345", "main", "upsun"},
		{`{"project":"abcdefgh12345","environment":"staging","vendor":"PlatformSH","token":"k"}`, "abcdefgh12345", "staging", "platformsh"},
		{`{"project":"https://console.upsun.com/acme/abcdefgh12345/prod-1/log","token":"k"}`, "abcdefgh12345", "prod-1", "upsun"},
		{`{"project":"https://console.platform.sh/acme/abcdefgh12345","environment":"dev","token":"k"}`, "abcdefgh12345", "dev", "platformsh"},
	} {
		n, err := ch.Normalize(json.RawMessage(tc.in))
		if err != nil {
			t.Fatalf("%s: %v", tc.in, err)
		}
		var c UpsunActivityConfig
		json.Unmarshal(n, &c)
		if c.Project != tc.project || c.Environment != tc.env || c.Vendor != tc.vendor || c.Token != "k" {
			t.Fatalf("%s: %+v", tc.in, c)
		}
	}
	if n, _ := ch.Normalize(json.RawMessage(`{"project":"abcdef1","token":"k"}`)); ch.Target(n) != "upsun:abcdef1/main" {
		t.Fatalf("target: %s", ch.Target(n))
	}
	for _, in := range []string{
		`{"project":"","token":"k"}`,
		`{"project":"abc","token":"k"}`,
		`{"project":"abcdef1/x","token":"k"}`,
		`{"project":"https://console.upsun.com/acme","token":"k"}`,
		`{"project":"ftp://console.upsun.com/acme/abcdef1/main","token":"k"}`,
		`{"project":"abcdef1","environment":"a/b","token":"k"}`,
		`{"project":"abcdef1","environment":"../x","token":"k"}`,
		`{"project":"abcdef1","vendor":"aws","token":"k"}`,
		`{"project":"abcdef1","token":""}`,
		`{"project":"abcdef1","token":"a b"}`,
		`{"project":"abcdef1","token":"k","max_age_h":9000}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(in)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", in)
		}
	}
}
