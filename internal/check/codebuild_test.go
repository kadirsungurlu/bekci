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

func TestCodeBuildCheck(t *testing.T) {
	ids := `{"ids":[]}`
	builds := `{"builds":[]}`
	var gotList, gotBatch, gotTok string
	h := func(w http.ResponseWriter, r *http.Request) {
		a := r.Header.Get("Authorization")
		if !strings.HasPrefix(a, "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/") ||
			!strings.Contains(a, "/eu-central-1/codebuild/aws4_request") {
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"InvalidSignatureException","message":"x"}`))
			return
		}
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-amz-json-1.1" {
			w.WriteHeader(400)
			return
		}
		b, _ := io.ReadAll(r.Body)
		gotTok = r.Header.Get("X-Amz-Security-Token")
		switch r.Header.Get("X-Amz-Target") {
		case "CodeBuild_20161006.ListBuildsForProject":
			gotList = string(b)
			var q struct {
				ProjectName string `json:"projectName"`
			}
			json.Unmarshal(b, &q)
			switch q.ProjectName {
			case "web":
				w.Write([]byte(ids))
			case "yok":
				w.WriteHeader(400)
				w.Write([]byte(`{"__type":"com.amazonaws.codebuild#ResourceNotFoundException","message":"x"}`))
			case "yasak":
				w.WriteHeader(400)
				w.Write([]byte(`{"__type":"AccessDeniedException","message":"x"}`))
			case "sinir":
				w.WriteHeader(400)
				w.Write([]byte(`{"__type":"ThrottlingException","message":"x"}`))
			case "html":
				w.Write([]byte(`<html></html>`))
			case "anahtarsiz":
				w.Write([]byte(`{}`))
			case "yon":
				http.Redirect(w, r, "/login", http.StatusFound)
			default:
				w.WriteHeader(500)
			}
		case "CodeBuild_20161006.BatchGetBuilds":
			gotBatch = string(b)
			w.Write([]byte(builds))
		default:
			w.WriteHeader(400)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := codeBuildChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return codeBuildChecker{}.Check(context.Background(), raw)
	}
	b := func(n int, st, phases string, age time.Duration) string {
		ts := float64(time.Now().Add(-age).UnixMilli()) / 1000
		if phases == "" {
			phases = "[]"
		}
		return fmt.Sprintf(`{"id":"web:%08d-aaaa","buildNumber":%d,"buildStatus":%q,"startTime":%.3f,"endTime":%.3f,"phases":%s}`, n, n, st, ts-60, ts, phases)
	}
	set := func(xs ...string) {
		var is []string
		for _, x := range xs {
			var o struct {
				ID string `json:"id"`
			}
			json.Unmarshal([]byte(x), &o)
			is = append(is, `"`+o.ID+`"`)
		}
		ids = `{"ids":[` + strings.Join(is, ",") + `]}`
		// BatchGetBuilds sırayı korumayabilir: ters ver.
		rev := make([]string, len(xs))
		for i, x := range xs {
			rev[len(xs)-1-i] = x
		}
		builds = `{"builds":[` + strings.Join(rev, ",") + `]}`
	}
	base := `"api_url":"` + srv.URL + `/","region":"EU-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s3cr3t"`
	cfg := func(name, extra string) string { return `{` + base + `,"project":"` + name + `"` + extra + `}` }

	// Süren ve durdurulan geçilir; biten ilk başarılı (ters gelen sıra düzeltilir).
	set(b(9, "IN_PROGRESS", "", time.Minute), b(8, "STOPPED", "", time.Minute), b(7, "SUCCEEDED", "", 2*time.Hour), b(6, "FAILED", "", 3*time.Hour))
	r := run(cfg("web", ""))
	if !r.Up || !strings.Contains(r.Message, "derleme #7 başarılı") {
		t.Fatalf("başarılı: %+v", r)
	}
	if !strings.Contains(gotList, `"sortOrder":"DESCENDING"`) || !strings.Contains(gotList, `"projectName":"web"`) || !strings.Contains(gotBatch, `"web:00000009-aaaa"`) || gotTok != "" {
		t.Fatalf("gövde/belirteç: %s %s %q", gotList, gotBatch, gotTok)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "build #7 succeeded") {
		t.Fatalf("EN: %q", en)
	}
	// Başarısız + aşama + neden ilk satırı; oturum belirteci gider.
	ph := `[{"phaseType":"SUBMITTED","phaseStatus":"SUCCEEDED"},{"phaseType":"BUILD","phaseStatus":"FAILED","contexts":[{"statusCode":"COMMAND_EXECUTION_ERROR","message":"Error while executing command: npm test. Reason: exit status 1\nayrıntı"}]},{"phaseType":"FINALIZING","phaseStatus":"SUCCEEDED"}]`
	set(b(10, "FAILED", ph, 5*time.Minute), b(7, "SUCCEEDED", "", time.Hour))
	r = run(cfg("web", `,"session_token":"tok123"`))
	if r.Up || !strings.Contains(r.Message, "derleme #10 başarısız") || !strings.HasSuffix(r.Message, ": BUILD: COMMAND_EXECUTION_ERROR: Error while executing command: npm test. Reason: exit status 1") || gotTok != "tok123" {
		t.Fatalf("başarısız: %+v %q", r, gotTok)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "build #10 failed") || !strings.Contains(en, ": BUILD: COMMAND_EXECUTION_ERROR") {
		t.Fatalf("EN: %q", en)
	}
	// FAULT iletisiz, TIMED_OUT.
	set(b(11, "FAULT", "", time.Minute))
	if r = run(cfg("web", "")); r.Up || !strings.HasSuffix(r.Message, "başarısız, 1 dk önce") && !strings.HasSuffix(r.Message, "önce") {
		t.Fatalf("fault: %+v", r)
	}
	set(b(12, "TIMED_OUT", `[{"phaseType":"BUILD","phaseStatus":"TIMED_OUT"}]`, time.Minute))
	if r = run(cfg("web", "")); r.Up || !strings.Contains(r.Message, "zaman aşımına uğradı") || !strings.HasSuffix(r.Message, ": BUILD") {
		t.Fatalf("timeout: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "timed out") {
		t.Fatalf("EN: %q", en)
	}
	// stopped_down.
	set(b(13, "STOPPED", "", time.Minute), b(7, "SUCCEEDED", "", time.Hour))
	if r = run(cfg("web", `,"stopped_down":true`)); r.Up || !strings.Contains(r.Message, "#13 durduruldu") {
		t.Fatalf("stopped_down: %+v", r)
	}
	if r = run(cfg("web", "")); !r.Up {
		t.Fatalf("stopped geçilmeli: %+v", r)
	}
	// Bayat.
	set(b(7, "SUCCEEDED", "", 30*time.Hour))
	if r = run(cfg("web", `,"max_age_h":26`)); r.Up || !strings.Contains(r.Message, "en fazla 26 sa") {
		t.Fatalf("bayat: %+v", r)
	}
	// Boş liste: BatchGetBuilds çağrılmaz.
	ids, gotBatch = `{"ids":[]}`, ""
	if r = run(cfg("web", "")); r.Up || !strings.Contains(r.Message, "biten derleme yok") || gotBatch != "" {
		t.Fatalf("boş: %+v %q", r, gotBatch)
	}
	// Hatalar.
	for name, want := range map[string]string{
		"yok":        "bulunamadı",
		"yasak":      "BatchGetBuilds izni",
		"sinir":      "ThrottlingException",
		"html":       "gibi görünmüyor",
		"anahtarsiz": "gibi görünmüyor",
		"yon":        "yönlendirme",
		"bilin":      "HTTP 500",
	} {
		if r = run(cfg(name, "")); r.Up || !strings.Contains(r.Message, want) {
			t.Fatalf("%s: %+v", name, r)
		}
		if en := i18n.Message("en", r.Message); en == r.Message {
			t.Fatalf("%s EN çevrilmedi: %q", name, en)
		}
	}
	bad := `{"api_url":"` + srv.URL + `","region":"eu-central-1","access_key":"AKIAOTHERKEYEXAMPLE","secret_key":"s","project":"web"}`
	if r = run(bad); r.Up || !strings.Contains(r.Message, "InvalidSignatureException") {
		t.Fatalf("imza: %+v", r)
	}
}

func TestCodeBuildNormalize(t *testing.T) {
	n := func(s string) (CodeBuildConfig, error) {
		raw, err := codeBuildChecker{}.Normalize(json.RawMessage(s))
		var c CodeBuildConfig
		if err == nil {
			json.Unmarshal(raw, &c)
		}
		return c, err
	}
	c, err := n(`{"project":"https://eu-west-1.console.aws.amazon.com/codesuite/codebuild/123456789012/projects/web-app/history?region=eu-west-1","access_key":" AKIAIOSFODNN7EXAMPLE ","secret_key":"s"}`)
	if err != nil || c.Project != "web-app" || c.Region != "eu-west-1" || c.AccessKey != "AKIAIOSFODNN7EXAMPLE" {
		t.Fatalf("konsol adresi: %+v %v", c, err)
	}
	c, err = n(`{"project":"https://us-east-2.console.aws.amazon.com/codesuite/codebuild/projects/api_build/details","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"}`)
	if err != nil || c.Project != "api_build" || c.Region != "us-east-2" {
		t.Fatalf("sorgusuz konsol adresi: %+v %v", c, err)
	}
	if cbEndpoint("cn-north-1") != "https://codebuild.cn-north-1.amazonaws.com.cn" || cbEndpoint("eu-west-1") != "https://codebuild.eu-west-1.amazonaws.com" {
		t.Fatal("uç nokta")
	}
	for _, bad := range []string{
		`{"region":"avrupa","project":"p1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"}`,
		`{"region":"eu-west-1","project":"a b","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"}`,
		`{"region":"eu-west-1","project":"p1","access_key":"kisa","secret_key":"s"}`,
		`{"region":"eu-west-1","project":"p1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":""}`,
		`{"region":"eu-west-1","project":"p1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s","api_url":"ftp://x"}`,
		`{"region":"eu-west-1","project":"p1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s","max_age_h":9000}`,
	} {
		if _, err := n(bad); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		} else if en := i18n.Message("en", err.Error()); en == err.Error() && !strings.Contains(err.Error(), "8760") {
			t.Fatalf("EN yok: %q", err.Error())
		}
	}
}
