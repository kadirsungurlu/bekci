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

func TestCodePipelineCheck(t *testing.T) {
	body := `{"pipelineExecutionSummaries":[]}`
	var gotBody, gotTok string
	h := func(w http.ResponseWriter, r *http.Request) {
		a := r.Header.Get("Authorization")
		if !strings.HasPrefix(a, "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/") ||
			!strings.Contains(a, "/eu-central-1/codepipeline/aws4_request") ||
			!strings.Contains(a, "SignedHeaders=content-type;host;x-amz-date;x-amz-") {
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"InvalidSignatureException","message":"x"}`))
			return
		}
		if r.Header.Get("X-Amz-Target") != "CodePipeline_20150709.ListPipelineExecutions" || r.Method != http.MethodPost ||
			r.Header.Get("Content-Type") != "application/x-amz-json-1.1" {
			w.WriteHeader(400)
			return
		}
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		gotTok = r.Header.Get("X-Amz-Security-Token")
		var q struct {
			PipelineName string `json:"pipelineName"`
		}
		json.Unmarshal(b, &q)
		switch q.PipelineName {
		case "web":
			w.Write([]byte(body))
		case "yok":
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"com.amazonaws.codepipeline#PipelineNotFoundException","message":"x"}`))
		case "yasak":
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"AccessDeniedException","message":"x"}`))
		case "html":
			w.Write([]byte(`<html></html>`))
		case "yon":
			http.Redirect(w, r, "/login", http.StatusFound)
		default:
			w.WriteHeader(500)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := codePipelineChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return codePipelineChecker{}.Check(context.Background(), raw)
	}
	e := func(id, st, msg string, age time.Duration) string {
		ts := float64(time.Now().Add(-age).UnixMilli()) / 1000
		return fmt.Sprintf(`{"pipelineExecutionId":%q,"status":%q,"startTime":%.3f,"lastUpdateTime":%.3f,"sourceRevisions":[{"actionName":"Source","revisionSummary":%q}]}`, id, st, ts-60, ts, msg)
	}
	list := func(xs ...string) string { return `{"pipelineExecutionSummaries":[` + strings.Join(xs, ",") + `]}` }
	base := `"api_url":"` + srv.URL + `/","region":"EU-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s3cr3t"`
	cfg := func(name, extra string) string { return `{` + base + `,"pipeline":"` + name + `"` + extra + `}` }

	// Süren, durdurulan, yerini bırakan, iptal geçilir; biten ilk başarılı.
	body = list(e("aaaaaaaa-1", "InProgress", "", time.Minute), e("bbbbbbbb-2", "Stopped", "", time.Minute),
		e("cccccccc-3", "Superseded", "", time.Minute), e("dddddddd-4", "Cancelled", "", time.Minute), e("eeeeeeee-5", "Succeeded", "x", 2*time.Hour))
	r := run(cfg("web", ""))
	if !r.Up || !strings.Contains(r.Message, "yürütme eeeeeeee başarılı") {
		t.Fatalf("başarılı: %+v", r)
	}
	if !strings.Contains(gotBody, `"maxResults":20`) || !strings.Contains(gotBody, `"pipelineName":"web"`) || gotTok != "" {
		t.Fatalf("gövde/belirteç: %s %q", gotBody, gotTok)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "execution eeeeeeee succeeded") {
		t.Fatalf("EN: %q", en)
	}
	// Başarısız + commit iletisi (JSON özet) ilk satırı; oturum belirteci gider.
	body = list(e("ffffffff-6", "Failed", `{"ProviderType":"GitHub","CommitMessage":"düzeltme\nayrıntı"}`, 5*time.Minute), e("eeeeeeee-5", "Succeeded", "", time.Hour))
	r = run(cfg("web", `,"session_token":"tok123"`))
	if r.Up || !strings.Contains(r.Message, "yürütme ffffffff başarısız") || !strings.HasSuffix(r.Message, ": düzeltme") || gotTok != "tok123" {
		t.Fatalf("başarısız: %+v %q", r, gotTok)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "failed") || !strings.HasSuffix(en, ": düzeltme") {
		t.Fatalf("EN: %q", en)
	}
	// Düz metin özet, iletisiz başarısız.
	body = list(e("ffffffff-6", "Failed", "ilk satır\nikinci", time.Minute))
	if r = run(cfg("web", "")); r.Up || !strings.HasSuffix(r.Message, ": ilk satır") {
		t.Fatalf("düz özet: %+v", r)
	}
	body = list(e("ffffffff-6", "Failed", "", time.Minute))
	if r = run(cfg("web", "")); r.Up || !strings.HasSuffix(r.Message, "önce") {
		t.Fatalf("iletisiz: %+v", r)
	}
	// stopped_down: durdurulan hata + neden.
	body = list(`{"pipelineExecutionId":"99999999-7","status":"Stopped","lastUpdateTime":1700000000,"stopTrigger":{"reason":"elle durduruldu"}}`, e("eeeeeeee-5", "Succeeded", "", time.Hour))
	if r = run(cfg("web", `,"stopped_down":true`)); r.Up || !strings.Contains(r.Message, "99999999 durduruldu") || !strings.HasSuffix(r.Message, ": elle durduruldu") {
		t.Fatalf("stopped_down: %+v", r)
	}
	if r = run(cfg("web", "")); !r.Up {
		t.Fatalf("stopped geçilmeli: %+v", r)
	}
	// Bayat.
	body = list(e("eeeeeeee-5", "Succeeded", "", 30*time.Hour))
	if r = run(cfg("web", `,"max_age_h":26`)); r.Up || !strings.Contains(r.Message, "en fazla 26 sa") {
		t.Fatalf("bayat: %+v", r)
	}
	// Boş liste ve anahtarsız yanıt.
	for _, b := range []string{list(), `{}`} {
		body = b
		if r = run(cfg("web", "")); r.Up || !strings.Contains(r.Message, "biten yürütme yok") {
			t.Fatalf("boş %s: %+v", b, r)
		}
	}
	// Hatalar.
	for name, want := range map[string]string{
		"yok":   "bulunamadı",
		"yasak": "ListPipelineExecutions izni",
		"html":  "gibi görünmüyor",
		"yon":   "yönlendirme",
		"bilin": "HTTP 500",
	} {
		if r = run(cfg(name, "")); r.Up || !strings.Contains(r.Message, want) {
			t.Fatalf("%s: %+v", name, r)
		}
		if en := i18n.Message("en", r.Message); en == r.Message {
			t.Fatalf("%s EN çevrilmedi: %q", name, en)
		}
	}
	bad := `{"api_url":"` + srv.URL + `","region":"eu-central-1","access_key":"AKIAOTHERKEYEXAMPLE","secret_key":"s","pipeline":"web"}`
	if r = run(bad); r.Up || !strings.Contains(r.Message, "InvalidSignatureException") {
		t.Fatalf("imza: %+v", r)
	}
}

func TestCodePipelineNormalize(t *testing.T) {
	n := func(s string) (CodePipelineConfig, error) {
		raw, err := codePipelineChecker{}.Normalize(json.RawMessage(s))
		var c CodePipelineConfig
		if err == nil {
			json.Unmarshal(raw, &c)
		}
		return c, err
	}
	c, err := n(`{"pipeline":"https://eu-west-1.console.aws.amazon.com/codesuite/codepipeline/pipelines/web-app/view?region=eu-west-1","access_key":" AKIAIOSFODNN7EXAMPLE ","secret_key":"s"}`)
	if err != nil || c.Pipeline != "web-app" || c.Region != "eu-west-1" || c.AccessKey != "AKIAIOSFODNN7EXAMPLE" {
		t.Fatalf("konsol adresi: %+v %v", c, err)
	}
	if cpEndpoint("cn-north-1") != "https://codepipeline.cn-north-1.amazonaws.com.cn" || cpEndpoint("us-gov-west-1") != "https://codepipeline.us-gov-west-1.amazonaws.com" {
		t.Fatal("uç nokta")
	}
	for _, bad := range []string{
		`{"region":"avrupa","pipeline":"p","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"}`,
		`{"region":"eu-west-1","pipeline":"a b","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"}`,
		`{"region":"eu-west-1","pipeline":"p","access_key":"kisa","secret_key":"s"}`,
		`{"region":"eu-west-1","pipeline":"p","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":""}`,
		`{"region":"eu-west-1","pipeline":"p","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s","api_url":"ftp://x"}`,
		`{"region":"eu-west-1","pipeline":"p","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s","api_url":"https://x/yol"}`,
		`{"region":"eu-west-1","pipeline":"p","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s","max_age_h":9000}`,
	} {
		if _, err := n(bad); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		} else if en := i18n.Message("en", err.Error()); en == err.Error() && !strings.Contains(err.Error(), "8760") {
			t.Fatalf("EN yok: %q", err.Error())
		}
	}
}
