package check

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

const (
	rwSrv = "11111111-2222-3333-4444-555555555555"
	rwEnv = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
)

func TestRailwayDeployCheck(t *testing.T) {
	now := time.Now().UTC()
	dep := func(status, msg string, ago time.Duration) string {
		return fmt.Sprintf(`{"node":{"id":"d","status":%q,"createdAt":%q,"updatedAt":%q,"meta":{"commitMessage":%q}}}`,
			status, now.Add(-ago).Format(time.RFC3339), now.Add(-ago+time.Minute).Format(time.RFC3339), msg)
	}
	var list, lastBody, lastProj, lastAuth string
	body := ""
	code := http.StatusOK
	h := func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		lastBody, lastProj, lastAuth = string(b), r.Header.Get("Project-Access-Token"), r.Header.Get("Authorization")
		if lastProj != "rw_ok" && lastAuth != "Bearer acc_ok" {
			w.Write([]byte(`{"errors":[{"message":"Not Authorized"}],"data":null}`))
			return
		}
		if body != "" {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		w.Write([]byte(`{"data":{"deployments":{"edges":[` + list + `]}}}`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	old := railwayAPI
	railwayAPI = srv.URL
	defer func() { railwayAPI = old }()

	ch := railwayDeployChecker{}
	run := func(cfg string) Result {
		t.Helper()
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	base := `{"service":"` + rwSrv + `","environment":"` + rwEnv + `","token":"rw_ok"`
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	// Süren geçilir, SUCCESS başarılı; sorgu değişkenleri.
	list = dep("BUILDING", "yeni", time.Minute) + "," + dep("SUCCESS", "Fix", time.Hour)
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "yayında") || !strings.Contains(lastBody, rwSrv) || !strings.Contains(lastBody, rwEnv) ||
		!strings.Contains(lastBody, "deployments(first: 20") {
		t.Fatalf("success: %+v %s", r, lastBody)
	}
	if !strings.Contains(en(r), "deployment is live") {
		t.Fatalf("success EN: %s", en(r))
	}
	// Sıra yanlış gelse de en yeni esas alınır; FAILED + commit ilk satırı.
	list = dep("SUCCESS", "eski", 2*time.Hour) + "," + dep("FAILED", "Kır\nayrıntı", time.Minute)
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "Kır") || strings.Contains(r.Message, "ayrıntı") ||
		!strings.Contains(en(r), "deployment failed") {
		t.Fatalf("failed: %+v %s", r, en(r))
	}
	// CRASHED, iletisiz.
	list = dep("CRASHED", "", time.Minute)
	if r = run(base + `}`); r.Up || !strings.Contains(en(r), "deployment crashed, ") {
		t.Fatalf("crashed: %+v %s", r, en(r))
	}
	// REMOVED/SKIPPED geçilir, SLEEPING başarılı.
	list = dep("SKIPPED", "", time.Minute) + "," + dep("REMOVED", "", 2*time.Minute) + "," + dep("SLEEPING", "", time.Hour)
	if r = run(base + `}`); !r.Up {
		t.Fatalf("sleeping: %+v", r)
	}
	// Bayat.
	list = dep("SUCCESS", "x", 3*time.Hour)
	if r = run(base + `,"max_age_h":1}`); r.Up || !strings.Contains(en(r), "at most 1 h") {
		t.Fatalf("bayat: %+v %s", r, en(r))
	}
	// Biten yok / boş.
	for _, l := range []string{dep("QUEUED", "", time.Minute), ""} {
		list = l
		if r = run(base + `}`); r.Up || !strings.Contains(en(r), "no finished deployment") {
			t.Fatalf("biten yok %q: %+v", l, r)
		}
	}
	// Hesap belirteci Bearer ile.
	list = dep("SUCCESS", "x", time.Minute)
	acc := `{"service":"` + rwSrv + `","environment":"` + rwEnv + `","token":"acc_ok","token_type":"account"}`
	if r = run(acc); !r.Up || lastProj != "" || lastAuth != "Bearer acc_ok" {
		t.Fatalf("account: %+v %q %q", r, lastProj, lastAuth)
	}
	// Yanlış belirteç (GraphQL hatası).
	if r = run(`{"service":"` + rwSrv + `","environment":"` + rwEnv + `","token":"yanlis"}`); r.Up || !strings.Contains(en(r), "no access to this service") {
		t.Fatalf("yetki: %+v %s", r, en(r))
	}
	// HTTP ve gövde hataları.
	for _, tc := range []struct {
		code int
		body string
		want string
	}{
		{200, `{"errors":[{"message":"Service not found"}]}`, "not found"},
		{200, `{"errors":[{"message":"Problem processing request"}]}`, "API error: Problem processing request"},
		{401, `{}`, "access denied (HTTP 401)"},
		{429, `{}`, "rate limit"},
		{302, ``, "redirect"},
		{200, `<html></html>`, "does not look like"},
		{200, `{"data":{}}`, "does not look like"},
		{500, `{"data":null}`, "does not look like"},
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

func TestRailwayDeployNormalize(t *testing.T) {
	ch := railwayDeployChecker{}
	ok := []string{
		`{"service":" ` + strings.ToUpper(rwSrv) + ` ","environment":"` + rwEnv + `","token":" k "}`,
		`{"service":"https://railway.com/project/99999999-2222-3333-4444-555555555555/service/` + rwSrv + `?environmentId=` + rwEnv + `","token":"k"}`,
		`{"service":"https://railway.app/project/x/service/` + rwSrv + `/settings","environment":"` + rwEnv + `","token":"k","token_type":"account"}`,
	}
	for _, in := range ok {
		n, err := ch.Normalize(json.RawMessage(in))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c RailwayDeployConfig
		json.Unmarshal(n, &c)
		if c.Service != rwSrv || c.Environment != rwEnv || c.Token != "k" || c.TokenType == "" || ch.Target(n) != "railway:"+rwSrv {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	for _, in := range []string{
		`{"service":"","environment":"` + rwEnv + `","token":"k"}`,
		`{"service":"abc","environment":"` + rwEnv + `","token":"k"}`,
		`{"service":"` + rwSrv + `","token":"k"}`,
		`{"service":"` + rwSrv + `","environment":"prod","token":"k"}`,
		`{"service":"https://example.com/project/x/service/` + rwSrv + `?environmentId=` + rwEnv + `","token":"k"}`,
		`{"service":"https://railway.com/project/x?environmentId=` + rwEnv + `","token":"k"}`,
		`{"service":"` + rwSrv + `","environment":"` + rwEnv + `","token":""}`,
		`{"service":"` + rwSrv + `","environment":"` + rwEnv + `","token":"a b"}`,
		`{"service":"` + rwSrv + `","environment":"` + rwEnv + `","token":"k","token_type":"team"}`,
		`{"service":"` + rwSrv + `","environment":"` + rwEnv + `","token":"k","max_age_h":9000}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(in)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", in)
		}
	}
}
