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

func TestBitbucketPipelineCheck(t *testing.T) {
	body := `{"values":[]}`
	var lastQuery string
	h := func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/2.0/repositories/ozel/x/pipelines/":
			u, p, ok := r.BasicAuth()
			if auth != "Bearer tok" && !(ok && u == "ben@ornek.com" && p == "tok") {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(body))
		case "/2.0/repositories/ekip/web/pipelines/":
			lastQuery = r.URL.RawQuery
			w.Write([]byte(body))
		case "/2.0/repositories/ekip/html/pipelines/":
			w.Write([]byte(`<html></html>`))
		case "/2.0/repositories/ekip/yonlen/pipelines/":
			http.Redirect(w, r, "/login", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := bitbucketPipelineChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return bitbucketPipelineChecker{}.Check(context.Background(), raw)
	}
	pl := func(n int, state, result, typ, br string, age time.Duration) string {
		done := time.Now().Add(-age).UTC().Format(time.RFC3339)
		return fmt.Sprintf(`{"build_number":%d,"state":{"name":%q,"result":{"name":%q}},"target":{"type":%q,"ref_name":%q},"created_on":%q,"completed_on":%q}`,
			n, state, result, typ, br, done, done)
	}
	ref := "pipeline_ref_target"
	list := func(ps ...string) string { return `{"pagelen":50,"values":[` + strings.Join(ps, ",") + `]}` }
	base := `{"api_url":"` + srv.URL + `","repo":"ekip/web"`

	body = list(pl(12, "IN_PROGRESS", "", ref, "main", 0), pl(11, "COMPLETED", "SUCCESSFUL", ref, "main", 2*time.Hour))
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "#11 sonuç SUCCESSFUL") {
		t.Fatalf("başarılı: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Bitbucket: ekip/web #11 result SUCCESSFUL, 2 h ago" {
		t.Fatalf("EN: %q", en)
	}
	if !strings.Contains(lastQuery, "sort=-created_on") || strings.Contains(lastQuery, "branch") {
		t.Fatalf("sorgu: %s", lastQuery)
	}

	// Çekme isteği ve başka dal geçilir; dal süzgeci sorguya da eklenir.
	body = list(pl(15, "COMPLETED", "FAILED", "pipeline_pullrequest_target", "main", time.Minute),
		pl(14, "COMPLETED", "FAILED", ref, "dev", time.Minute), pl(13, "COMPLETED", "FAILED", ref, "main", 5*time.Minute))
	r = run(base + `,"branch":"main"}`)
	if r.Up || !strings.Contains(r.Message, "#13 başarısız: FAILED") {
		t.Fatalf("başarısız: %+v", r)
	}
	if !strings.Contains(lastQuery, "target.branch=main") {
		t.Fatalf("dal sorgusu: %s", lastQuery)
	}
	if en := i18n.Message("en", r.Message); en != "Bitbucket: ekip/web (main) #13 failed: FAILED, 5 min ago" {
		t.Fatalf("EN: %q", en)
	}
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "#14") {
		t.Fatalf("dalsız: %+v", r)
	}

	body = list(pl(6, "COMPLETED", "EXPIRED", ref, "main", 0), pl(5, "COMPLETED", "ERROR", ref, "main", time.Minute))
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "#5 başarısız: ERROR") {
		t.Fatalf("error: %+v", r)
	}

	// STOPPED: kapalıyken geçilir, açıkken hata; bekleyen geçilir.
	body = list(pl(9, "PENDING", "", ref, "main", 0), pl(8, "COMPLETED", "STOPPED", ref, "main", time.Minute),
		pl(7, "COMPLETED", "SUCCESSFUL", ref, "main", time.Hour))
	if r = run(base + `}`); !r.Up || !strings.Contains(r.Message, "#7") {
		t.Fatalf("stopped geçilmeli: %+v", r)
	}
	if r = run(base + `,"stopped_down":true}`); r.Up || !strings.Contains(r.Message, "#8 başarısız: STOPPED") {
		t.Fatalf("stopped hata: %+v", r)
	}

	body = list(pl(3, "COMPLETED", "SUCCESSFUL", ref, "main", 72*time.Hour))
	r = run(base + `,"max_age_h":26}`)
	if r.Up || !strings.Contains(r.Message, "26 sa") {
		t.Fatalf("bayat: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Bitbucket: ekip/web #3 last run 3 days ago, at most 26 h allowed" {
		t.Fatalf("EN: %q", en)
	}

	body = list()
	if r = run(base + `}`); r.Up || i18n.Message("en", r.Message) != "Bitbucket: no finished runs for ekip/web" {
		t.Fatalf("boş: %+v", r)
	}

	body = list(pl(2, "COMPLETED", "SUCCESSFUL", ref, "main", time.Minute))
	ozel := `{"api_url":"` + srv.URL + `","repo":"ozel/x"`
	if r = run(ozel + `}`); r.Up || !strings.Contains(r.Message, "özel depo için") {
		t.Fatalf("belirteçsiz: %+v", r)
	}
	if r = run(ozel + `,"token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "denetleyin") {
		t.Fatalf("yanlış belirteç: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "access denied (HTTP 401)") {
		t.Fatalf("EN: %q", en)
	}
	if r = run(ozel + `,"token":"tok"}`); !r.Up {
		t.Fatalf("Bearer: %+v", r)
	}
	if r = run(ozel + `,"username":"ben@ornek.com","token":"tok"}`); !r.Up {
		t.Fatalf("Basic: %+v", r)
	}
	if r = run(`{"api_url":"` + srv.URL + `","repo":"ekip/yok"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "enter an API token") {
		t.Fatalf("404 belirteçsiz: %+v", r)
	}
	if r = run(`{"api_url":"` + srv.URL + `","repo":"ekip/yok","token":"tok"}`); r.Up || i18n.Message("en", r.Message) == r.Message {
		t.Fatalf("404: %+v", r)
	}
	if r = run(`{"api_url":"` + srv.URL + `","repo":"ekip/html"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "does not look like") {
		t.Fatalf("html: %+v", r)
	}
	if r = run(`{"api_url":"` + srv.URL + `","repo":"ekip/yonlen"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "redirect (HTTP 302)") {
		t.Fatalf("yönlendirme: %+v", r)
	}
}

func TestBitbucketPipelineNormalize(t *testing.T) {
	norm := func(s string) (BitbucketPipelineConfig, error) {
		var c BitbucketPipelineConfig
		raw, err := bitbucketPipelineChecker{}.Normalize(json.RawMessage(s))
		if err == nil {
			json.Unmarshal(raw, &c)
		}
		return c, err
	}
	for in, want := range map[string]string{
		"ekip/web": "ekip/web",
		"https://bitbucket.org/ekip/web/pipelines/results/5": "ekip/web",
		"bitbucket.org/ekip/web.git":                         "ekip/web",
		" /ekip/web/ ":                                       "ekip/web",
	} {
		c, err := norm(`{"repo":"` + in + `"}`)
		if err != nil || c.Repo != want {
			t.Fatalf("%q: %+v %v", in, c, err)
		}
	}
	c, err := norm(`{"api_url":"https://api.bitbucket.org/","repo":"a/b"}`)
	if err != nil || c.APIURL != "" {
		t.Fatalf("varsayılan adres: %+v %v", c, err)
	}
	for _, bad := range []string{
		`{"repo":""}`, `{"repo":"tek"}`, `{"repo":"a/b/c d"}`, `{"repo":"a/.."}`,
		`{"repo":"a/b","branch":"a b"}`, `{"repo":"a/b","max_age_h":9000}`,
		`{"repo":"a/b","username":"ben@ornek.com"}`, `{"repo":"a/b","token":"a b"}`,
		`{"repo":"a/b","api_url":"ftp://x"}`, `{"repo":"a/b","api_url":"https://u:p@x"}`,
	} {
		if _, err := norm(bad); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}
