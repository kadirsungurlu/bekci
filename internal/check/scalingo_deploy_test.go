package check

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestScalingoDeployCheck(t *testing.T) {
	now := time.Now().UTC()
	dep := func(status, ref string, ago time.Duration) string {
		return fmt.Sprintf(`{"id":"d","status":%q,"created_at":%q,"duration":60,"git_ref":%q}`,
			status, now.Add(-ago).Format(time.RFC3339), ref)
	}
	var list, lastQuery, lastAuth string
	exchanges := 0
	body := ""
	code := http.StatusOK
	jwt := "h." + base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"exp":%d}`, now.Add(time.Hour).Unix()))) + ".s"
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/tokens/exchange" {
			exchanges++
			if _, p, _ := r.BasicAuth(); r.Method != http.MethodPost || p != "tk_ok" {
				w.WriteHeader(http.StatusUnauthorized)
				w.Write([]byte(`{"error":"unauthorized"}`))
				return
			}
			w.WriteHeader(http.StatusCreated)
			w.Write([]byte(`{"token":"` + jwt + `"}`))
			return
		}
		lastQuery, lastAuth = r.URL.RequestURI(), r.Header.Get("Authorization")
		if body != "" {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		w.Write([]byte(`{"deployments":[` + list + `],"meta":{}}`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	oa, op := scalingoAuthURL, scalingoAPIURL
	scalingoAuthURL = srv.URL
	scalingoAPIURL = func(string) string { return srv.URL }
	defer func() { scalingoAuthURL, scalingoAPIURL = oa, op }()

	ch := scalingoDeployChecker{}
	run := func(cfg string) Result {
		t.Helper()
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	base := `{"app":"my-app","token":"tk_ok"`
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	// Süren geçilir, success başarılı; sorgu ve Bearer.
	list = dep("building", "", time.Minute) + "," + dep("success", "abc", time.Hour)
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "başarılı") || lastQuery != "/v1/apps/my-app/deployments?page=1&per_page=20" || lastAuth != "Bearer "+jwt {
		t.Fatalf("success: %+v %s %s", r, lastQuery, lastAuth)
	}
	if !strings.Contains(en(r), "deployment succeeded") {
		t.Fatalf("success EN: %s", en(r))
	}
	// Belirteç önbellekte: ikinci denetim değişim yapmaz.
	run(base + `}`)
	if exchanges != 1 {
		t.Fatalf("önbellek: %d değişim", exchanges)
	}
	// Hata durumları + ref ilk 7.
	for _, st := range []string{"build-error", "crashed-error", "timeout-error", "hook-error"} {
		list = dep(st, "0123456789abcdef", time.Minute) + "," + dep("success", "", time.Hour)
		if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "("+st+")") || !strings.HasSuffix(r.Message, ": 0123456") ||
			!strings.Contains(en(r), "deployment failed") {
			t.Fatalf("%s: %+v %s", st, r, en(r))
		}
	}
	list = dep("build-error", "", time.Minute)
	if r = run(base + `}`); r.Up || strings.HasSuffix(r.Message, ": ") || !strings.Contains(en(r), "deployment failed") {
		t.Fatalf("ref'siz: %+v %s", r, en(r))
	}
	// aborted kapalıyken geçilir, açıkken düşer.
	list = dep("aborted", "", time.Minute) + "," + dep("success", "", time.Hour)
	if r = run(base + `}`); !r.Up {
		t.Fatalf("aborted geçilmeli: %+v", r)
	}
	if r = run(base + `,"canceled_down":true}`); r.Up || !strings.Contains(en(r), "was canceled") {
		t.Fatalf("canceled_down: %+v %s", r, en(r))
	}
	// Bayat.
	list = dep("success", "", 3*time.Hour)
	if r = run(base + `,"max_age_h":1}`); r.Up || !strings.Contains(en(r), "at most 1 h") {
		t.Fatalf("bayat: %+v %s", r, en(r))
	}
	// Biten yok / boş.
	for _, l := range []string{dep("queued", "", time.Minute), ""} {
		list = l
		if r = run(base + `}`); r.Up || !strings.Contains(en(r), "no finished deployment") {
			t.Fatalf("biten yok %q: %+v", l, r)
		}
	}
	// Yanlış belirteç değişimde reddedilir.
	if r = run(`{"app":"my-app","token":"yanlis"}`); r.Up || !strings.Contains(en(r), "token was rejected (HTTP 401)") {
		t.Fatalf("yetki: %+v %s", r, en(r))
	}
	// API 401 önbelleği siler, sonraki denetim yeniden değişim yapar.
	body, code = `{}`, 401
	if r = run(base + `}`); r.Up || !strings.Contains(en(r), "access denied (HTTP 401)") {
		t.Fatalf("401: %+v %s", r, en(r))
	}
	body = ""
	ex := exchanges
	if r = run(base + `}`); exchanges != ex+1 {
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
		{500, `{"deployments":[]}`, "does not look like"},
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

func TestScalingoDeployNormalize(t *testing.T) {
	ch := scalingoDeployChecker{}
	for _, tc := range []struct{ in, app, region string }{
		{`{"app":" My-App ","token":" k "}`, "my-app", "osc-fr1"},
		{`{"app":"api1","region":"OSC-SECNUM-FR1","token":"k"}`, "api1", "osc-secnum-fr1"},
		{`{"app":"https://dashboard.scalingo.com/apps/osc-secnum-fr1/shop-prod/deploy/list","token":"k"}`, "shop-prod", "osc-secnum-fr1"},
		{`{"app":"https://dashboard.scalingo.com/apps/osc-fr1/web","region":"x-y","token":"k"}`, "web", "osc-fr1"},
	} {
		n, err := ch.Normalize(json.RawMessage(tc.in))
		if err != nil {
			t.Fatalf("%s: %v", tc.in, err)
		}
		var c ScalingoDeployConfig
		json.Unmarshal(n, &c)
		if c.App != tc.app || c.Region != tc.region || c.Token != "k" {
			t.Fatalf("%s: %+v", tc.in, c)
		}
	}
	if n, _ := ch.Normalize(json.RawMessage(`{"app":"a1","token":"k"}`)); ch.Target(n) != "scalingo:osc-fr1/a1" {
		t.Fatalf("target: %s", ch.Target(n))
	}
	for _, in := range []string{
		`{"app":"","token":"k"}`,
		`{"app":"a/b","token":"k"}`,
		`{"app":"-a","token":"k"}`,
		`{"app":"https://dashboard.scalingo.com/projects","token":"k"}`,
		`{"app":"ftp://dashboard.scalingo.com/apps/osc-fr1/a","token":"k"}`,
		`{"app":"a1","region":"evil.com/x","token":"k"}`,
		`{"app":"a1","region":"a..b","token":"k"}`,
		`{"app":"a1","token":""}`,
		`{"app":"a1","token":"a b"}`,
		`{"app":"a1","token":"k","max_age_h":9000}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(in)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", in)
		}
	}
}
