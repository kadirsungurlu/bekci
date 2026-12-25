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

func TestDokployDeployCheck(t *testing.T) {
	now := time.Now().UTC()
	dep := func(status, title, errMsg string, ago time.Duration, preview bool) string {
		return fmt.Sprintf(`{"deploymentId":"x","title":%q,"status":%q,"createdAt":%q,"finishedAt":%q,"errorMessage":%q,"isPreviewDeployment":%v}`,
			title, status, now.Add(-ago).Format("2006-01-02T15:04:05.000Z"), now.Add(-ago+time.Minute).Format("2006-01-02T15:04:05.000Z"), errMsg, preview)
	}
	var list, lastQuery string
	body := ""
	code := http.StatusOK
	h := func(w http.ResponseWriter, r *http.Request) {
		lastQuery = r.URL.RequestURI()
		if r.Header.Get("x-api-key") != "dk_ok" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"message":"Unauthorized","code":"UNAUTHORIZED"}`))
			return
		}
		if body != "" {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		w.Write([]byte(`[` + list + `]`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()

	ch := dokployDeployChecker{}
	run := func(cfg string) Result {
		t.Helper()
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	base := `{"url":"` + srv.URL + `","service":"app_Ab12-x","token":"dk_ok"`
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	// Süren ve önizleme geçilir, done başarılı; sorgu.
	list = dep("running", "", "", time.Minute, false) + "," + dep("error", "", "", 2*time.Minute, true) + "," + dep("done", "Manual deployment", "", time.Hour, false)
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "başarılı") || lastQuery != "/api/deployment.all?applicationId=app_Ab12-x" {
		t.Fatalf("done: %+v %s", r, lastQuery)
	}
	if !strings.Contains(en(r), "deployment succeeded") {
		t.Fatalf("done EN: %s", en(r))
	}
	// Sıra yanlış gelse de en yeni; error + hata iletisi ilk satırı.
	list = dep("done", "", "", 2*time.Hour, false) + "," + dep("error", "Başlık", "Build failed\nayrıntı", time.Minute, false)
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "Build failed") || strings.Contains(r.Message, "ayrıntı") ||
		!strings.Contains(en(r), "deployment failed") {
		t.Fatalf("error: %+v %s", r, en(r))
	}
	// Hata iletisi yoksa başlık; başlık da yoksa iletisiz.
	list = dep("error", "Rebuild\nx", "", time.Minute, false)
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, ": Rebuild") {
		t.Fatalf("başlık: %+v", r)
	}
	for _, hazir := range []string{"", "Manual deployment", "Rebuild deployment"} {
		list = dep("error", hazir, "", time.Minute, false)
		if r = run(base + `}`); !strings.HasSuffix(r.Message, "önce") {
			t.Fatalf("hazır başlık %q: %+v", hazir, r)
		}
	}
	if r = run(base + `}`); r.Up || strings.HasSuffix(r.Message, ": ") || !strings.Contains(en(r), "deployment failed") {
		t.Fatalf("iletisiz: %+v %s", r, en(r))
	}
	// cancelled kapalıyken geçilir, açıkken düşer.
	list = dep("cancelled", "", "", time.Minute, false) + "," + dep("done", "", "", time.Hour, false)
	if r = run(base + `}`); !r.Up {
		t.Fatalf("cancelled geçilmeli: %+v", r)
	}
	if r = run(base + `,"canceled_down":true}`); r.Up || !strings.Contains(en(r), "was canceled") {
		t.Fatalf("canceled_down: %+v %s", r, en(r))
	}
	// Bayat.
	list = dep("done", "", "", 3*time.Hour, false)
	if r = run(base + `,"max_age_h":1}`); r.Up || !strings.Contains(en(r), "at most 1 h") {
		t.Fatalf("bayat: %+v %s", r, en(r))
	}
	// Biten yok / boş.
	for _, l := range []string{dep("running", "", "", time.Minute, false), ""} {
		list = l
		if r = run(base + `}`); r.Up || !strings.Contains(en(r), "no finished deployment") {
			t.Fatalf("biten yok %q: %+v", l, r)
		}
	}
	// Compose ucu.
	list = dep("done", "", "", time.Minute, false)
	if r = run(base + `,"kind":"compose"}`); !r.Up || lastQuery != "/api/deployment.allByCompose?composeId=app_Ab12-x" {
		t.Fatalf("compose: %+v %s", r, lastQuery)
	}
	// Yanlış anahtar.
	if r = run(`{"url":"` + srv.URL + `","service":"a1","token":"yanlis"}`); r.Up || !strings.Contains(en(r), "access denied (HTTP 401)") {
		t.Fatalf("yetki: %+v %s", r, en(r))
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
		{400, `{"message":"x"}`, "does not look like"},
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

func TestDokployDeployNormalize(t *testing.T) {
	ch := dokployDeployChecker{}
	for _, tc := range []struct{ in, url, svc, kind string }{
		{`{"url":" https://dp.ornek.com/api/ ","service":" abc_12 ","token":" k "}`, "https://dp.ornek.com", "abc_12", "application"},
		{`{"service":"https://dp.ornek.com/dashboard/project/p1/environment/e1/services/application/Ap-1?tab=deployments","token":"k"}`, "https://dp.ornek.com", "Ap-1", "application"},
		{`{"service":"http://10.0.0.5:3000/project/p1?environmentId=e1&service=Sv_3&tab=deployments","token":"k"}`, "http://10.0.0.5:3000", "Sv_3", "application"},
		{`{"service":"https://x.ornek.com/dp/project/p1?environmentId=e1&service=Sv_3","kind":"compose","token":"k"}`, "https://x.ornek.com/dp", "Sv_3", "compose"},
		{`{"url":"https://dp.ornek.com/settings/profile?a=1#b","service":"a1","token":"k"}`, "https://dp.ornek.com", "a1", "application"},
		{`{"service":"http://10.0.0.5:3000/dashboard/project/p1/services/compose/Cm_9","token":"k"}`, "http://10.0.0.5:3000", "Cm_9", "compose"},
		{`{"url":"https://baska.ornek.com","service":"https://dp.ornek.com/dashboard/project/p/services/compose/c1","token":"k"}`, "https://baska.ornek.com", "c1", "compose"},
	} {
		n, err := ch.Normalize(json.RawMessage(tc.in))
		if err != nil {
			t.Fatalf("%s: %v", tc.in, err)
		}
		var c DokployDeployConfig
		json.Unmarshal(n, &c)
		if c.URL != tc.url || c.Service != tc.svc || c.Kind != tc.kind || c.Token != "k" {
			t.Fatalf("%s: %+v", tc.in, c)
		}
	}
	if n, _ := ch.Normalize(json.RawMessage(`{"url":"https://dp.ornek.com","service":"a1","token":"k"}`)); ch.Target(n) != "dokploy:dp.ornek.com/a1" {
		t.Fatalf("target: %s", ch.Target(n))
	}
	for _, in := range []string{
		`{"url":"https://dp.ornek.com","service":"","token":"k"}`,
		`{"url":"https://dp.ornek.com","service":"a/b","token":"k"}`,
		`{"service":"a1","token":"k"}`,
		`{"service":"https://dp.ornek.com/dashboard/projects","token":"k"}`,
		`{"service":"https://dp.ornek.com/project/p1?environmentId=e1","token":"k"}`,
		`{"service":"https://dp.ornek.com/project/p1?service=a%2Fb","token":"k"}`,
		`{"url":"ftp://dp.ornek.com","service":"a1","token":"k"}`,
		`{"url":"https://u:p@dp.ornek.com","service":"a1","token":"k"}`,
		`{"url":"https://dp.ornek.com","service":"a1","token":"k","kind":"docker"}`,
		`{"url":"https://dp.ornek.com","service":"a1","token":""}`,
		`{"url":"https://dp.ornek.com","service":"a1","token":"a b"}`,
		`{"url":"https://dp.ornek.com","service":"a1","token":"k","max_age_h":9000}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(in)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", in)
		}
	}
}
