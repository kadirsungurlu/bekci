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

const cfTestAcc = "0123456789abcdef0123456789abcdef"

func TestCFPagesDeployCheck(t *testing.T) {
	now := time.Now().UTC()
	ts := func(d time.Duration) string { return now.Add(-d).Format(time.RFC3339Nano) }
	dep := func(env, stage, status, branch, msg string, ago time.Duration) string {
		return fmt.Sprintf(`{"id":"d1","environment":%q,"created_on":%q,"modified_on":%q,"latest_stage":{"name":%q,"status":%q,"ended_on":%q},"deployment_trigger":{"type":"github:push","metadata":{"branch":%q,"commit_message":%q}}}`,
			env, ts(ago+time.Minute), ts(ago), stage, status, ts(ago), branch, msg)
	}
	var list, lastQuery, lastPath string
	h := func(w http.ResponseWriter, r *http.Request) {
		lastPath, lastQuery = r.URL.Path, r.URL.RawQuery
		if r.Header.Get("Authorization") != "Bearer ctok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		pre := "/client/v4/accounts/" + cfTestAcc + "/pages/projects/"
		switch r.URL.Path {
		case pre + "yok/deployments":
			w.WriteHeader(http.StatusNotFound)
			return
		case pre + "html/deployments":
			w.Write([]byte(`<html></html>`))
			return
		case pre + "yonlen/deployments":
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		case pre + "sinir/deployments":
			w.WriteHeader(http.StatusTooManyRequests)
			return
		case pre + "yasak/deployments":
			w.WriteHeader(http.StatusForbidden)
			return
		case pre + "apihata/deployments":
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"success":false,"errors":[{"code":8000000,"message":"Bad request"}],"result":null}`))
			return
		}
		w.Write([]byte(`{"success":true,"errors":[],"result":[` + list + `]}`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	old := cfPagesAPI
	cfPagesAPI = srv.URL
	defer func() { cfPagesAPI = old }()

	ch := cfPagesDeployChecker{}
	run := func(cfg string) Result {
		t.Helper()
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	base := `{"account":"` + cfTestAcc + `","project":"site","token":"ctok"`

	// Süren (build active, ara aşama success) geçilir, en yeni biten üretim dağıtımı başarılı.
	list = dep("production", "build", "active", "main", "", 0) + "," + dep("production", "build", "success", "main", "", 0) + "," +
		dep("production", "deploy", "success", "main", "ilk", 2*time.Hour)
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "site yayında") {
		t.Fatalf("hazır: %+v", r)
	}
	if lastPath != "/client/v4/accounts/"+cfTestAcc+"/pages/projects/site/deployments" || !strings.Contains(lastQuery, "env=production") || !strings.Contains(lastQuery, "per_page=20") {
		t.Fatalf("istek: %s ? %s", lastPath, lastQuery)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "is live") {
		t.Fatalf("en: %s", en)
	}
	// failure down + aşama + commit ilk satırı.
	list = dep("production", "build", "failure", "main", "Derleme bozuk\nayrinti", 0) + "," + dep("production", "deploy", "success", "main", "", 2*time.Hour)
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "build aşamasında") || !strings.Contains(r.Message, "Derleme bozuk") || strings.Contains(r.Message, "ayrinti") {
		t.Fatalf("hata: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "failed at the build stage") {
		t.Fatalf("en hata: %s", en)
	}
	// İptal: kapalıyken geçilir, açıkken hata.
	list = dep("production", "build", "canceled", "main", "", 0) + "," + dep("production", "deploy", "success", "main", "", 2*time.Hour)
	if r = run(base + `}`); !r.Up {
		t.Fatalf("iptal geçilmeli: %+v", r)
	}
	if r = run(base + `,"canceled_down":true}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "canceled") {
		t.Fatalf("iptal hata: %+v", r)
	}
	// Önizleme: kapalıyken sayılmaz, açıkken sayılır ve env sorgusu yok.
	list = dep("preview", "build", "failure", "ozellik", "x", 0) + "," + dep("production", "deploy", "success", "main", "", 2*time.Hour)
	if r = run(base + `}`); !r.Up {
		t.Fatalf("önizleme geçilmeli: %+v", r)
	}
	if r = run(base + `,"preview":true}`); r.Up || strings.Contains(lastQuery, "env=") {
		t.Fatalf("önizleme sayılmalı: %+v %s", r, lastQuery)
	}
	// Dal süzgeci (istemci tarafında).
	if r = run(base + `,"preview":true,"branch":"main"}`); !r.Up || !strings.Contains(r.Message, "(main)") {
		t.Fatalf("dal: %+v", r)
	}
	if r = run(base + `,"branch":"yok"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "no finished deployment") {
		t.Fatalf("dal yok: %+v", r)
	}
	// Bayat.
	if r = run(base + `,"max_age_h":1}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "at most 1 h") {
		t.Fatalf("bayat: %+v", r)
	}
	// Hatalar.
	for p, want := range map[string]string{
		"yok": "not found", "html": "does not look like", "yonlen": "redirect", "sinir": "rate limit", "yasak": "HTTP 403", "apihata": "API error 8000000",
	} {
		if r = run(`{"account":"` + cfTestAcc + `","project":"` + p + `","token":"ctok"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), want) {
			t.Fatalf("%s: %+v / %s", p, r, i18n.Message("en", r.Message))
		}
	}
	if r = run(`{"account":"` + cfTestAcc + `","project":"site","token":"yanlis"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "check the API token") {
		t.Fatalf("401: %+v", r)
	}
	list = ""
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "biten dağıtım yok") {
		t.Fatalf("boş: %+v", r)
	}
}

func TestCFPagesDeployNormalize(t *testing.T) {
	ch := cfPagesDeployChecker{}
	for in, want := range map[string][2]string{
		`{"account":"` + strings.ToUpper(cfTestAcc) + `","project":"Sitem"}`:                                                      {cfTestAcc, "sitem"},
		`{"project":"https://dash.cloudflare.com/` + cfTestAcc + `/pages/view/sitem"}`:                                            {cfTestAcc, "sitem"},
		`{"project":"https://dash.cloudflare.com/` + cfTestAcc + `/workers/pages/view/sitem/abc"}`:                                {cfTestAcc, "sitem"},
		`{"account":"` + cfTestAcc + `","project":"https://dash.cloudflare.com/ffffffffffffffffffffffffffffffff/pages/view/x-1"}`: {cfTestAcc, "x-1"},
	} {
		n, err := ch.Normalize(json.RawMessage(strings.TrimSuffix(in, "}") + `,"token":" t "}`))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c CFPagesDeployConfig
		json.Unmarshal(n, &c)
		if c.Account != want[0] || c.Project != want[1] || c.Token != "t" {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	a := `"account":"` + cfTestAcc + `",`
	for _, bad := range []string{
		`{` + a + `"project":"","token":"t"}`,
		`{` + a + `"project":"site","token":""}`,
		`{"account":"abc","project":"site","token":"t"}`,
		`{` + a + `"project":"a_b","token":"t"}`,
		`{` + a + `"project":"-a","token":"t"}`,
		`{` + a + `"project":"https://ornek.com/pages/view/x","token":"t"}`,
		`{` + a + `"project":"https://dash.cloudflare.com/` + cfTestAcc + `/workers","token":"t"}`,
		`{` + a + `"project":"site","token":"t","max_age_h":-1}`,
		`{` + a + `"project":"site","token":"t","branch":"a b"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
}
