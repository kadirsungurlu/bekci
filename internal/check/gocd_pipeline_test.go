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

func TestGoCDPipelineCheck(t *testing.T) {
	body := `{"pipelines":[]}`
	var accept string
	h := func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/go/api/pipelines/ozel/history":
			u, p, ok := r.BasicAuth()
			if r.Header.Get("Authorization") != "Bearer tok" && !(ok && u == "ben" && p == "gizli") {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(body))
		case "/go/api/pipelines/web/history":
			accept = r.Header.Get("Accept")
			w.Write([]byte(body))
		case "/go/api/pipelines/html/history":
			w.Write([]byte(`<html></html>`))
		case "/go/api/pipelines/yonlen/history":
			http.Redirect(w, r, "/go/auth/login", http.StatusFound)
		case "/go/api/pipelines/html404/history": // GoCD olmayan servis
			http.NotFound(w, r)
		default: // gerçek GoCD 25.4: {"message":"Pipeline with name 'x' was not found!"}
			w.Header().Set("Content-Type", "application/vnd.go.cd.v1+json;charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := gocdPipelineChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return gocdPipelineChecker{}.Check(context.Background(), raw)
	}
	// st: "ad:sonuç:durum:çalıştı" virgülle
	pl := func(n int, age time.Duration, stages ...string) string {
		ms := time.Now().Add(-age).UnixMilli()
		var ss []string
		for _, s := range stages {
			f := strings.Split(s, ":")
			ss = append(ss, fmt.Sprintf(`{"name":%q,"result":%q,"status":%q,"scheduled":%s,"jobs":[{"scheduled_date":%d}]}`, f[0], f[1], f[2], f[3], ms))
		}
		return fmt.Sprintf(`{"counter":%d,"label":"%d","scheduled_date":%d,"stages":[%s]}`, n, n, ms-60000, strings.Join(ss, ","))
	}
	list := func(ps ...string) string { return `{"pipelines":[` + strings.Join(ps, ",") + `]}` }
	base := `{"url":"` + srv.URL + `/go/tab/pipeline/history/web","pipeline":"web"`

	// Süren çalışma geçilir, önceki başarılı; onay bekleyen aşama sayılmaz.
	body = list(pl(8, 0, "derle:Passed:Passed:true", "test:Unknown:Building:true"),
		pl(7, 2*time.Hour, "derle:Passed:Passed:true", "yayin:Unknown:Unknown:false"))
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "#7 başarılı") || accept != "application/vnd.go.cd.v1+json" {
		t.Fatalf("başarılı: %+v %q", r, accept)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "#7 passed") {
		t.Fatalf("EN: %q", en)
	}
	// Başarısız aşama, sonraki aşama sürse de hata.
	body = list(pl(9, time.Hour, "derle:Failed:Failed:true", "test:Unknown:Building:true"))
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "#9 başarısız (derle aşaması)") {
		t.Fatalf("başarısız: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "failed (stage derle)") {
		t.Fatalf("EN: %q", en)
	}
	// İptal: kapalıyken geçilir, açıkken hata.
	body = list(pl(10, time.Hour, "derle:Cancelled:Cancelled:true"), pl(9, 3*time.Hour, "derle:Passed:Passed:true"))
	if r = run(base + `}`); !r.Up || !strings.Contains(r.Message, "#9") {
		t.Fatalf("iptal geçilir: %+v", r)
	}
	if r = run(base + `,"cancelled_down":true}`); r.Up || !strings.Contains(r.Message, "#10 iptal edildi") {
		t.Fatalf("iptal hata: %+v", r)
	}
	// Bayat.
	body = list(pl(3, 30*time.Hour, "derle:Passed:Passed:true"))
	if r = run(base + `,"max_age_h":26}`); r.Up || !strings.Contains(r.Message, "en fazla 26 sa") {
		t.Fatalf("bayat: %+v", r)
	}
	if r = run(base + `}`); !r.Up {
		t.Fatalf("yaş kapalı: %+v", r)
	}
	// Boş / yalnız süren.
	body = list(pl(1, 0, "derle:Unknown:Building:true"))
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "biten çalışma yok") {
		t.Fatalf("boş: %+v", r)
	}
	// Kimlik.
	body = list(pl(2, time.Hour, "derle:Passed:Passed:true"))
	ozel := `{"url":"` + srv.URL + `","pipeline":"ozel"`
	if r = run(ozel + `}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "enter a username and password") {
		t.Fatalf("kimliksiz: %+v", r)
	}
	if r = run(ozel + `,"token":"yanlis"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "check the credentials") {
		t.Fatalf("yanlış belirteç: %+v", r)
	}
	if r = run(ozel + `,"token":"tok"}`); !r.Up {
		t.Fatalf("Bearer: %+v", r)
	}
	if r = run(ozel + `,"username":"ben","token":"gizli"}`); !r.Up {
		t.Fatalf("Basic: %+v", r)
	}
	srvURL := `{"url":"` + srv.URL + `","pipeline":`
	if r = run(srvURL + `"yok"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "pipeline yok not found") {
		t.Fatalf("404: %+v", r)
	}
	if r = run(srvURL + `"html404"}`); r.Up || !strings.Contains(r.Message, "GoCD gibi görünmüyor (HTTP 404)") {
		t.Fatalf("GoCD olmayan 404: %+v", r)
	}
	if r = run(srvURL + `"html"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "does not look like") {
		t.Fatalf("html: %+v", r)
	}
	if r = run(srvURL + `"yonlen"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "redirect (HTTP 302)") {
		t.Fatalf("yönlendirme: %+v", r)
	}
}

func TestGoCDPipelineNormalize(t *testing.T) {
	norm := func(s string) (GoCDPipelineConfig, error) {
		var c GoCDPipelineConfig
		raw, err := gocdPipelineChecker{}.Normalize(json.RawMessage(s))
		if err == nil {
			json.Unmarshal(raw, &c)
		}
		return c, err
	}
	for in, want := range map[string]string{
		"https://ci.ornek.com":                              "https://ci.ornek.com",
		"https://ci.ornek.com/go":                           "https://ci.ornek.com",
		"https://ci.ornek.com/go/":                          "https://ci.ornek.com",
		"https://ci.ornek.com/go/tab/pipeline/history/web":  "https://ci.ornek.com",
		"https://ornek.com/araclar/gocd/go/pipelines/web/1": "https://ornek.com/araclar/gocd",
		"https://ornek.com/gopher":                          "https://ornek.com/gopher",
		"http://g:8153/go/pipelines#!/dene":                 "http://g:8153",
		"http://g:8153/go/tab/pipeline/history/web?a=1":     "http://g:8153",
	} {
		c, err := norm(`{"url":"` + in + `","pipeline":"web"}`)
		if err != nil || c.URL != want {
			t.Fatalf("%q: %+v %v", in, c, err)
		}
	}
	if c, err := norm(`{"url":"https://x","pipeline":"a","username":"ben","token":"parola boşluklu"}`); err != nil || c.Token != "parola boşluklu" {
		t.Fatalf("boşluklu parola: %+v %v", c, err)
	}
	for _, bad := range []string{
		`{"url":"","pipeline":"a"}`, `{"url":"ftp://x","pipeline":"a"}`, `{"url":"https://u:p@x","pipeline":"a"}`,
		`{"url":"https://x?a=1","pipeline":"a"}`, `{"url":"https://x","pipeline":""}`, `{"url":"https://x","pipeline":"a/b"}`,
		`{"url":"https://x","pipeline":"a","username":"ben"}`, `{"url":"https://x","pipeline":"a","token":"a b"}`,
		`{"url":"https://x","pipeline":"a","max_age_h":9000}`,
	} {
		if _, err := norm(bad); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}
