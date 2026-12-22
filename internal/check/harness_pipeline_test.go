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

func TestHarnessPipelineCheck(t *testing.T) {
	body := `{"status":"SUCCESS","data":{"content":[]}}`
	var query, method, ctype string
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/gateway/pipeline/api/pipelines/execution/summary" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.URL.Query().Get("projectIdentifier") {
		case "yetkisiz":
			w.WriteHeader(http.StatusForbidden)
			return
		case "hatali":
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"status":"ERROR","code":"INVALID_REQUEST","message":"Project with identifier [hatali] not found\nek"}`))
			return
		case "html":
			w.Write([]byte(`<html></html>`))
			return
		case "yonlen":
			http.Redirect(w, r, "/ng/", http.StatusFound)
			return
		}
		if r.Header.Get("x-api-key") != "pat.acc.x.y" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		query, method, ctype = r.URL.RawQuery, r.Method, r.Header.Get("Content-Type")
		w.Write([]byte(body))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := harnessPipelineChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return harnessPipelineChecker{}.Check(context.Background(), raw)
	}
	ex := func(id, status string, seq int, age time.Duration, branch, msg string) string {
		ms := time.Now().Add(-age).UnixMilli()
		return fmt.Sprintf(`{"pipelineIdentifier":%q,"name":%q,"runSequence":%d,"status":%q,"startTs":%d,"endTs":%d,"moduleInfo":{"ci":{"branch":%q}},"executionErrorInfo":{"message":%q}}`,
			id, strings.ToUpper(id[:1])+id[1:]+" Hattı", seq, status, ms-60000, ms, branch, msg)
	}
	list := func(es ...string) string {
		return `{"status":"SUCCESS","data":{"content":[` + strings.Join(es, ",") + `]}}`
	}
	base := `{"url":"` + srv.URL + `/gateway/","account":"Acc_1","org":"default","project":"web","token":"pat.acc.x.y"`

	body = list(ex("dagit", "Failed", 4, 5*time.Hour, "main", "eski"), ex("dagit", "Success", 5, time.Hour, "main", ""), ex("diger", "Failed", 1, time.Hour, "main", "x"))
	r := run(base + `,"pipeline":"dagit"}`)
	if !r.Up || !strings.Contains(r.Message, "Dagit Hattı başarılı") || method != "POST" || ctype != "application/json" ||
		!strings.Contains(query, "pipelineIdentifier=dagit") || !strings.Contains(query, "accountIdentifier=Acc_1") || !strings.Contains(query, "size=20") {
		t.Fatalf("başarılı: %+v %s %q", r, method, query)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "Dagit Hattı succeeded") {
		t.Fatalf("EN: %q", en)
	}
	// Başarısız + hata iletisinin ilk satırı.
	body = list(ex("dagit", "Failed", 6, time.Hour, "main", "Shell Script step failed\nayrıntı"), ex("dagit", "Success", 5, 3*time.Hour, "main", ""))
	if r = run(base + `,"pipeline":"dagit"}`); r.Up || !strings.Contains(r.Message, "Dagit Hattı #6 başarısız (Failed: Shell Script step failed)") || strings.Contains(r.Message, "ayrıntı") {
		t.Fatalf("başarısız: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "Dagit Hattı #6 failed (Failed: Shell") {
		t.Fatalf("EN: %q", en)
	}
	body = list(ex("dagit", "ApprovalRejected", 7, time.Hour, "", ""))
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "#7 başarısız (ApprovalRejected)") {
		t.Fatalf("onay reddi: %+v", r)
	}
	// Süren geçilir; IgnoreFailed başarılı.
	body = list(ex("dagit", "Running", 8, 0, "", ""), ex("dagit", "IgnoreFailed", 7, time.Hour, "", ""))
	if r = run(base + `}`); !r.Up {
		t.Fatalf("süren/ignore: %+v", r)
	}
	// İptal: kapalıyken geçilir, açıkken hata.
	body = list(ex("dagit", "Aborted", 9, time.Hour, "", ""), ex("dagit", "Success", 8, 3*time.Hour, "", ""))
	if r = run(base + `}`); !r.Up {
		t.Fatalf("iptal geçilir: %+v", r)
	}
	if r = run(base + `,"aborted_down":true}`); r.Up || !strings.Contains(r.Message, "#9 iptal edildi") {
		t.Fatalf("iptal hata: %+v", r)
	}
	// Dal süzgeci.
	body = list(ex("dagit", "Failed", 3, time.Hour, "ozellik", ""), ex("dagit", "Success", 2, 2*time.Hour, "main", ""))
	if r = run(base + `,"branch":"main"}`); !r.Up {
		t.Fatalf("dal: %+v", r)
	}
	if r = run(base + `,"branch":"yok"}`); r.Up || !strings.Contains(r.Message, "web projesinde biten yürütme yok") {
		t.Fatalf("dal eşleşmez: %+v", r)
	}
	// Proje geneli: birden çok başarısız.
	body = list(ex("a", "Failed", 1, time.Hour, "", ""), ex("b", "Errored", 1, time.Hour, "", ""), ex("c", "Success", 1, time.Hour, "", ""))
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "2 boru hattı başarısız: A Hattı, B Hattı") {
		t.Fatalf("çoklu: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "2 pipelines failed") {
		t.Fatalf("EN: %q", en)
	}
	body = list(ex("a", "Success", 1, time.Hour, "", ""), ex("c", "Success", 1, 2*time.Hour, "", ""))
	if r = run(base + `}`); !r.Up || !strings.Contains(r.Message, "2 boru hattı başarılı") {
		t.Fatalf("hepsi: %+v", r)
	}
	// Bayat.
	body = list(ex("dagit", "Success", 1, 30*time.Hour, "", ""))
	if r = run(base + `,"max_age_h":26}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "at most 26 h") {
		t.Fatalf("bayat: %+v", r)
	}
	if r = run(base + `,"pipeline":"yok"}`); r.Up || !strings.Contains(r.Message, "yok için biten yürütme yok") {
		t.Fatalf("eşleşmeyen: %+v", r)
	}
	// Hatalar.
	if r = run(strings.Replace(base, "pat.acc.x.y", "yanlis", 1) + `}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "check the API key") {
		t.Fatalf("401: %+v", r)
	}
	pr := func(p string) Result { return run(strings.Replace(base, `"web"`, `"`+p+`"`, 1) + `}`) }
	if r = pr("yetkisiz"); r.Up || !strings.Contains(i18n.Message("en", r.Message), "HTTP 403") {
		t.Fatalf("403: %+v", r)
	}
	if r = pr("hatali"); r.Up || !strings.Contains(r.Message, "Project with identifier [hatali] not found") || strings.Contains(r.Message, "\n") {
		t.Fatalf("400: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "Harness error (HTTP 400)") {
		t.Fatalf("400 EN: %q", en)
	}
	if r = pr("html"); r.Up || !strings.Contains(i18n.Message("en", r.Message), "does not look like") {
		t.Fatalf("html: %+v", r)
	}
	if r = pr("yonlen"); r.Up || !strings.Contains(i18n.Message("en", r.Message), "redirect (HTTP 302)") {
		t.Fatalf("yönlendirme: %+v", r)
	}
	if r = run(strings.Replace(base, "/gateway/", "/", 1) + `}`); r.Up || !strings.Contains(i18n.Message("en", r.Message), "API address not found") {
		t.Fatalf("404: %+v", r)
	}
}

func TestHarnessPipelineNormalize(t *testing.T) {
	norm := func(s string) (HarnessPipelineConfig, error) {
		var c HarnessPipelineConfig
		raw, err := harnessPipelineChecker{}.Normalize(json.RawMessage(s))
		if err == nil {
			json.Unmarshal(raw, &c)
		}
		return c, err
	}
	c, err := norm(`{"account":"abc","org":"default","project":"web","token":"pat.a.b.c"}`)
	if err != nil || c.URL != harnessDefaultURL {
		t.Fatalf("varsayılan: %+v %v", c, err)
	}
	c, err = norm(`{"url":"https://app.harness.io/ng/account/AbC-1/all/orgs/default/projects/web/pipelines/dagit/executions?storeType=INLINE","token":"pat.a.b.c"}`)
	if err != nil || c.URL != "https://app.harness.io" || c.Account != "AbC-1" || c.Org != "default" || c.Project != "web" || c.Pipeline != "dagit" {
		t.Fatalf("arayüz adresi: %+v %v", c, err)
	}
	c, err = norm(`{"url":"https://harness.ornek.com/ng/#/account/x1/cd/orgs/o/projects/p/pipelines/-1/pipeline-studio","token":"pat.a.b.c"}`)
	if err != nil || c.URL != "https://harness.ornek.com/gateway" || c.Account != "x1" || c.Pipeline != "" {
		t.Fatalf("kurulu sürüm: %+v %v", c, err)
	}
	c, err = norm(`{"url":"https://app.harness.io/ng/account/a/all/orgs/o/projects/p/pipelines/b","project":"diger","token":"pat.a.b.c"}`)
	if err != nil || c.Project != "diger" {
		t.Fatalf("alan önceliği: %+v %v", c, err)
	}
	for _, bad := range []string{
		`{"url":"ftp://x","account":"a","org":"o","project":"p","token":"t"}`,
		`{"url":"https://u:p@x","account":"a","org":"o","project":"p","token":"t"}`,
		`{"url":"https://x?a=1","account":"a","org":"o","project":"p","token":"t"}`,
		`{"url":"https://x/ng/home","org":"o","project":"p","token":"t"}`,
		`{"account":"","org":"o","project":"p","token":"t"}`,
		`{"account":"a","org":"","project":"p","token":"t"}`,
		`{"account":"a","org":"o","project":"p-x","token":"t"}`,
		`{"account":"a","org":"o","project":"p","pipeline":"a/b","token":"t"}`,
		`{"account":"a","org":"o","project":"p","token":""}`,
		`{"account":"a","org":"o","project":"p","token":"a b"}`,
		`{"account":"a","org":"o","project":"p","token":"t","branch":"a b"}`,
		`{"account":"a","org":"o","project":"p","token":"t","max_age_h":9000}`,
	} {
		if _, err := norm(bad); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}
