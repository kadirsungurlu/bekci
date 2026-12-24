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

func TestCircleCIPipelineCheck(t *testing.T) {
	pipes := "[]"
	wfs := map[string]string{}
	var lastQuery, lastToken string
	h := func(w http.ResponseWriter, r *http.Request) {
		lastToken = r.Header.Get("Circle-Token")
		switch {
		case r.URL.Path == "/api/v2/project/gh/ozel/x/pipeline":
			if lastToken != "tok" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(`{"items":[]}`))
		case r.URL.Path == "/api/v2/project/gh/ekip/web/pipeline":
			lastQuery = r.URL.RawQuery
			w.Write([]byte(`{"items":` + pipes + `,"next_page_token":null}`))
		case r.URL.Path == "/api/v2/project/gh/ekip/html/pipeline":
			w.Write([]byte(`<html></html>`))
		case r.URL.Path == "/api/v2/project/gh/ekip/yonlen/pipeline":
			http.Redirect(w, r, "/login", http.StatusFound)
		case strings.HasPrefix(r.URL.Path, "/api/v2/pipeline/") && strings.HasSuffix(r.URL.Path, "/workflow"):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v2/pipeline/"), "/workflow")
			w.Write([]byte(`{"items":[` + wfs[id] + `]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := circleCIPipelineChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return circleCIPipelineChecker{}.Check(context.Background(), raw)
	}
	ts := func(age time.Duration) string { return time.Now().Add(-age).UTC().Format(time.RFC3339) }
	pl := func(id string, n int, state string, age time.Duration) string {
		return fmt.Sprintf(`{"id":%q,"number":%d,"state":%q,"created_at":%q,"errors":[]}`, id, n, state, ts(age))
	}
	wf := func(name, st string, age time.Duration) string {
		if age < 0 {
			return fmt.Sprintf(`{"name":%q,"status":%q,"stopped_at":null}`, name, st)
		}
		return fmt.Sprintf(`{"name":%q,"status":%q,"stopped_at":%q}`, name, st, ts(age))
	}
	list := func(ps ...string) string { return "[" + strings.Join(ps, ",") + "]" }
	base := `{"url":"` + srv.URL + `","project":"gh/ekip/web","token":"t"`

	// Süren boru hattı geçilir, bir öncekinin sonucu.
	pipes = list(pl("p2", 12, "created", time.Minute), pl("p1", 11, "created", 3*time.Hour))
	wfs = map[string]string{"p2": wf("build", "running", -1), "p1": wf("build", "success", 2*time.Hour) + "," + wf("deploy", "not_run", -1)}
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "#11 başarılı") || lastToken != "t" {
		t.Fatalf("başarılı: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "CircleCI: gh/ekip/web #11 succeeded, 2 h ago" {
		t.Fatalf("EN: %q", en)
	}
	if lastQuery != "" {
		t.Fatalf("sorgu: %s", lastQuery)
	}

	// failing süren iş akışı da hata; dal sorguya eklenir.
	wfs["p2"] = wf("build", "failing", -1) + "," + wf("lint", "failed", time.Minute)
	r = run(base + `,"branch":"main"}`)
	if r.Up || !strings.Contains(r.Message, "#12 başarısız: build failing, lint failed") {
		t.Fatalf("başarısız: %+v", r)
	}
	if lastQuery != "branch=main" {
		t.Fatalf("dal sorgusu: %s", lastQuery)
	}
	if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "CircleCI: gh/ekip/web (main) #12 failed: build failing, lint failed,") {
		t.Fatalf("EN: %q", en)
	}

	// İş akışı süzgeci: yalnız deploy sayılır.
	wfs["p2"] = wf("build", "failed", time.Minute)
	wfs["p1"] = wf("deploy", "success", time.Hour)
	if r = run(base + `,"workflow":"deploy"}`); !r.Up || !strings.Contains(r.Message, "#11") {
		t.Fatalf("iş akışı süzgeci: %+v", r)
	}

	// Yapılandırma hatası.
	pipes = list(`{"id":"p9","number":9,"state":"errored","created_at":"` + ts(time.Minute) + `","errors":[{"type":"config","message":"Config does not conform to schema\nayrinti"}]}`)
	r = run(base + `}`)
	if r.Up || !strings.Contains(r.Message, "#9 yapılandırma hatası") || strings.Contains(r.Message, "ayrinti") {
		t.Fatalf("errored: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "CircleCI: gh/ekip/web #9 configuration error, 1 min ago: Config does not conform to schema" {
		t.Fatalf("EN: %q", en)
	}

	// İptal: kapalıyken geçilir, açıkken hata.
	pipes = list(pl("p2", 12, "created", time.Minute), pl("p1", 11, "created", time.Hour))
	wfs = map[string]string{"p2": wf("build", "canceled", time.Minute), "p1": wf("build", "success", time.Hour)}
	if r = run(base + `}`); !r.Up || !strings.Contains(r.Message, "#11") {
		t.Fatalf("iptal geçilmeli: %+v", r)
	}
	if r = run(base + `,"canceled_down":true}`); r.Up || !strings.Contains(r.Message, "#12 iptal edildi: build") {
		t.Fatalf("iptal hata: %+v", r)
	}

	// Bayat.
	pipes = list(pl("p1", 3, "created", 73*time.Hour))
	wfs = map[string]string{"p1": wf("build", "success", 72*time.Hour)}
	r = run(base + `,"max_age_h":26}`)
	if r.Up || i18n.Message("en", r.Message) != "CircleCI: gh/ekip/web #3 last pipeline 3 days ago, at most 26 h allowed" {
		t.Fatalf("bayat: %+v %q", r, i18n.Message("en", r.Message))
	}

	// Boş ve hepsi süren.
	pipes = "[]"
	if r = run(base + `}`); r.Up || i18n.Message("en", r.Message) != "CircleCI: gh/ekip/web: no finished workflows in the last 20 pipelines" {
		t.Fatalf("boş: %+v", r)
	}

	if r = run(`{"url":"` + srv.URL + `","project":"gh/ozel/x"}`); r.Up || !strings.Contains(r.Message, "kişisel API belirteci") {
		t.Fatalf("belirteçsiz: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","project":"gh/ozel/x","token":"yanlis"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "access denied (HTTP 401)") {
		t.Fatalf("yanlış belirteç: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","project":"gh/ozel/x","token":"tok"}`); r.Up || !strings.Contains(r.Message, "biten iş akışı yok") {
		t.Fatalf("belirteçli: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","project":"gh/ekip/yok"}`); r.Up || i18n.Message("en", r.Message) == r.Message {
		t.Fatalf("404: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","project":"gh/ekip/html"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "does not look like") {
		t.Fatalf("html: %+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","project":"gh/ekip/yonlen"}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "redirect (HTTP 302)") {
		t.Fatalf("yönlendirme: %+v", r)
	}
	for _, m := range []string{
		"CircleCI adresi http:// ya da https:// ile başlamalı",
		"CircleCI adresinde sorgu ya da kimlik olmamalı",
		"CircleCI proje kısa adı gerekli (ör. gh/kurulus/depo)",
		"CircleCI proje kısa adı gh/kurulus/depo, bb/kurulus/depo ya da circleci/<kurulus>/<proje> biçiminde olmalı",
		"İş akışı adı geçersiz",
		"CircleCI erişim belirteci geçersiz",
		"CircleCI: %s #%d yapılandırma hatası, %s önce",
		"CircleCI: %s #%d iptal edildi: %s, %s önce",
	} {
		if !i18n.HasMessage(m) {
			t.Fatalf("EN yok: %s", m)
		}
	}
}

func TestCircleCIPipelineNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"gh/ekip/web":      "gh/ekip/web",
		" /bb/ekip/web/ ":  "bb/ekip/web",
		"circleci/abc/def": "circleci/abc/def",
		"https://app.circleci.com/pipelines/github/ekip/web":                "github/ekip/web",
		"https://app.circleci.com/pipelines/github/ekip/web/42/workflows/x": "github/ekip/web",
	} {
		raw, err := circleCIPipelineChecker{}.Normalize(json.RawMessage(`{"project":"` + in + `"}`))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c CircleCIPipelineConfig
		json.Unmarshal(raw, &c)
		if c.Project != want || c.URL != "https://circleci.com" {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	raw, _ := circleCIPipelineChecker{}.Normalize(json.RawMessage(`{"url":"https://app.circleci.com/","project":"gh/a/b"}`))
	if !strings.Contains(string(raw), `"url":"https://circleci.com"`) {
		t.Fatalf("app adresi: %s", raw)
	}
	for _, bad := range []string{`"project":""`, `"project":"ekip/web"`, `"project":"xx/a/b"`, `"project":"gh/a/.."`, `"project":"gh/a b/c"`,
		`"project":"gh/a/b","branch":"x y"`, `"project":"gh/a/b","max_age_h":-1`, `"project":"gh/a/b","url":"ftp://x"`} {
		if _, err := (circleCIPipelineChecker{}).Normalize(json.RawMessage(`{` + bad + `}`)); err == nil {
			t.Fatalf("hata bekleniyordu: %s", bad)
		}
	}
}

func TestCircleCIPipelineRerunVePR(t *testing.T) {
	now := time.Now()
	st := now.Add(-time.Minute)
	old := circleWorkflow{Name: "ci", Status: "failed", CreatedAt: now.Add(-time.Hour), StoppedAt: &st}
	yeni := circleWorkflow{Name: "ci", Status: "success", CreatedAt: now.Add(-10 * time.Minute), StoppedAt: &st}
	c := CircleCIPipelineConfig{Project: "gh/a/b"}
	for _, ws := range [][]circleWorkflow{{old, yeni}, {yeni, old}} {
		if done, up, msg := circlePipelineVerdict(circlePipeline{Number: 1}, ws, c, now); !done || !up {
			t.Fatalf("yeniden çalıştırma başarılı sayılmalı: %s", msg)
		}
	}
	yeni.Status = "running"
	if done, _, msg := circlePipelineVerdict(circlePipeline{Number: 1}, []circleWorkflow{yeni, old}, c, now); done {
		t.Fatalf("süren yeniden çalıştırma beklenmeli: %s", msg)
	}

	// İlk sayfa çatal çekme istekleriyle dolu: ikinci sayfadaki dal sonucu.
	limited := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case limited:
			w.WriteHeader(http.StatusTooManyRequests)
		case r.URL.Path == "/api/v2/pipeline/ana/workflow":
			w.Write([]byte(`{"items":[{"name":"ci","status":"success"}]}`))
		case strings.HasSuffix(r.URL.Path, "/workflow"):
			w.Write([]byte(`{"items":[{"name":"ci","status":"failed"}]}`))
		case r.URL.Query().Get("page-token") == "t2":
			w.Write([]byte(`{"items":[{"id":"ana","number":7,"state":"created","vcs":{"branch":"main"}}],"next_page_token":null}`))
		default:
			w.Write([]byte(`{"items":[{"id":"pr","number":9,"state":"created","vcs":{"branch":"pull/12"}},{"id":"pr2","number":8,"state":"created","vcs":{"branch":"pull/12/head"}}],"next_page_token":"t2"}`))
		}
	}))
	defer srv.Close()
	run := func(ek string) Result {
		return circleCIPipelineChecker{}.Check(context.Background(), json.RawMessage(`{"url":"`+srv.URL+`","project":"gh/a/b"`+ek+`}`))
	}
	if r := run(""); !r.Up || !strings.Contains(r.Message, "#7") {
		t.Fatalf("çekme isteği atlanmalı: %+v", r)
	}
	if r := run(`,"branch":"pull/12"`); r.Up || !strings.Contains(r.Message, "#9") {
		t.Fatalf("dal olarak verilen çekme isteği: %+v", r)
	}
	limited = true
	if r := run(""); r.Up || !strings.Contains(i18n.Message("en", r.Message), "rate limit exceeded (HTTP 429)") {
		t.Fatalf("429: %+v", r)
	}
}
