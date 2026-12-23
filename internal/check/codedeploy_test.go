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

func TestCodeDeployCheck(t *testing.T) {
	ids := `{"deployments":[]}`
	infos := `{"deploymentsInfo":[]}`
	var gotList, gotBatch, gotTok string
	h := func(w http.ResponseWriter, r *http.Request) {
		a := r.Header.Get("Authorization")
		if !strings.HasPrefix(a, "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/") ||
			!strings.Contains(a, "/eu-central-1/codedeploy/aws4_request") {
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
		case "CodeDeploy_20141006.ListDeployments":
			gotList = string(b)
			var q struct {
				App   string `json:"applicationName"`
				Group string `json:"deploymentGroupName"`
			}
			json.Unmarshal(b, &q)
			switch q.App + "/" + q.Group {
			case "web/prod":
				w.Write([]byte(ids))
			case "yok/prod":
				w.WriteHeader(400)
				w.Write([]byte(`{"__type":"com.amazonaws.codedeploy#ApplicationDoesNotExistException","message":"x"}`))
			case "web/yok":
				w.WriteHeader(400)
				w.Write([]byte(`{"__type":"DeploymentGroupDoesNotExistException","message":"x"}`))
			case "yasak/prod":
				w.WriteHeader(400)
				w.Write([]byte(`{"__type":"AccessDeniedException","message":"x"}`))
			case "sinir/prod":
				w.WriteHeader(400)
				w.Write([]byte(`{"__type":"ThrottlingException","message":"x"}`))
			case "html/prod":
				w.Write([]byte(`<html></html>`))
			case "anahtarsiz/prod":
				w.Write([]byte(`{}`))
			case "yon/prod":
				http.Redirect(w, r, "/login", http.StatusFound)
			default:
				w.WriteHeader(500)
			}
		case "CodeDeploy_20141006.BatchGetDeployments":
			gotBatch = string(b)
			w.Write([]byte(infos))
		default:
			w.WriteHeader(400)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := codeDeployChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return codeDeployChecker{}.Check(context.Background(), raw)
	}
	d := func(n int, st, errInfo string, age time.Duration) string {
		ts := float64(time.Now().Add(-age).UnixMilli()) / 1000
		if errInfo == "" {
			errInfo = "null"
		}
		return fmt.Sprintf(`{"deploymentId":"d-%09d","status":%q,"createTime":%.3f,"completeTime":%.3f,"errorInformation":%s}`, n, st, ts-60, ts, errInfo)
	}
	set := func(xs ...string) {
		var is []string
		for _, x := range xs {
			var o struct {
				ID string `json:"deploymentId"`
			}
			json.Unmarshal([]byte(x), &o)
			is = append(is, `"`+o.ID+`"`)
		}
		ids = `{"deployments":[` + strings.Join(is, ",") + `]}`
		rev := make([]string, len(xs))
		for i, x := range xs {
			rev[len(xs)-1-i] = x
		}
		infos = `{"deploymentsInfo":[` + strings.Join(rev, ",") + `]}`
	}
	base := `"api_url":"` + srv.URL + `/","region":"EU-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s3cr3t"`
	cfg := func(app, group, extra string) string {
		return `{` + base + `,"application":"` + app + `","group":"` + group + `"` + extra + `}`
	}

	// Süren geçilir; en yeni biten başarılı (ters gelen sıra oluşturma zamanına göre düzeltilir).
	set(d(9, "InProgress", "", time.Minute), d(7, "Succeeded", "", 2*time.Hour), d(6, "Failed", "", 3*time.Hour))
	r := run(cfg("web", "prod", ""))
	if !r.Up || !strings.Contains(r.Message, "dağıtım d-000000007 başarılı") {
		t.Fatalf("başarılı: %+v", r)
	}
	if !strings.Contains(gotList, `"includeOnlyStatuses":["Succeeded","Failed","Stopped"]`) || !strings.Contains(gotBatch, `"d-000000009"`) || gotTok != "" {
		t.Fatalf("gövde/belirteç: %s %s %q", gotList, gotBatch, gotTok)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "deployment d-000000007 succeeded") {
		t.Fatalf("EN: %q", en)
	}
	// Başarısız + hata kodu + ilk satır; oturum belirteci gider.
	set(d(10, "Failed", `{"code":"HEALTH_CONSTRAINTS","message":"The overall deployment failed because too many individual instances failed.\nayrıntı"}`, 5*time.Minute), d(7, "Succeeded", "", time.Hour))
	r = run(cfg("web", "prod", `,"session_token":"tok123"`))
	if r.Up || !strings.Contains(r.Message, "d-000000010 başarısız") || !strings.HasSuffix(r.Message, ": HEALTH_CONSTRAINTS: The overall deployment failed because too many individual instances failed.") || gotTok != "tok123" {
		t.Fatalf("başarısız: %+v %q", r, gotTok)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "deployment d-000000010 failed") || !strings.Contains(en, ": HEALTH_CONSTRAINTS") {
		t.Fatalf("EN: %q", en)
	}
	// Stopped varsayılan çalışmıyor, stopped_ok geçer.
	set(d(13, "Stopped", `{"code":"MANUAL_STOP","message":"stopped by user"}`, time.Minute), d(7, "Succeeded", "", time.Hour))
	if r = run(cfg("web", "prod", "")); r.Up || !strings.Contains(r.Message, "d-000000013 durduruldu") || !strings.HasSuffix(r.Message, ": MANUAL_STOP: stopped by user") {
		t.Fatalf("stopped: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "stopped") {
		t.Fatalf("EN: %q", en)
	}
	if r = run(cfg("web", "prod", `,"stopped_ok":true`)); !r.Up {
		t.Fatalf("stopped_ok: %+v", r)
	}
	// Bayat.
	set(d(7, "Succeeded", "", 30*time.Hour))
	if r = run(cfg("web", "prod", `,"max_age_h":26`)); r.Up || !strings.Contains(r.Message, "en fazla 26 sa") {
		t.Fatalf("bayat: %+v", r)
	}
	// Boş liste: BatchGetDeployments çağrılmaz.
	ids, gotBatch = `{"deployments":[]}`, ""
	if r = run(cfg("web", "prod", "")); r.Up || !strings.Contains(r.Message, "biten dağıtım yok") || gotBatch != "" {
		t.Fatalf("boş: %+v %q", r, gotBatch)
	}
	// Hatalar.
	for name, want := range map[string]string{
		"yok/prod":        "uygulaması",
		"web/yok":         "dağıtım grubu",
		"yasak/prod":      "BatchGetDeployments izni",
		"sinir/prod":      "ThrottlingException",
		"html/prod":       "gibi görünmüyor",
		"anahtarsiz/prod": "gibi görünmüyor",
		"yon/prod":        "yönlendirme",
		"bilin/prod":      "HTTP 500",
	} {
		p := strings.SplitN(name, "/", 2)
		if r = run(cfg(p[0], p[1], "")); r.Up || !strings.Contains(r.Message, want) {
			t.Fatalf("%s: %+v", name, r)
		}
		if en := i18n.Message("en", r.Message); en == r.Message {
			t.Fatalf("%s EN çevrilmedi: %q", name, en)
		}
	}
	bad := `{"api_url":"` + srv.URL + `","region":"eu-central-1","access_key":"AKIAOTHERKEYEXAMPLE","secret_key":"s","application":"web","group":"prod"}`
	if r = run(bad); r.Up || !strings.Contains(r.Message, "InvalidSignatureException") {
		t.Fatalf("imza: %+v", r)
	}
}

func TestCodeDeployNormalize(t *testing.T) {
	n := func(s string) (CodeDeployConfig, error) {
		raw, err := codeDeployChecker{}.Normalize(json.RawMessage(s))
		var c CodeDeployConfig
		if err == nil {
			json.Unmarshal(raw, &c)
		}
		return c, err
	}
	c, err := n(`{"application":"https://eu-west-1.console.aws.amazon.com/codesuite/codedeploy/applications/web-app/deployment-groups/prod?region=eu-west-1","access_key":" AKIAIOSFODNN7EXAMPLE ","secret_key":"s"}`)
	if err != nil || c.Application != "web-app" || c.Group != "prod" || c.Region != "eu-west-1" || c.AccessKey != "AKIAIOSFODNN7EXAMPLE" {
		t.Fatalf("konsol adresi: %+v %v", c, err)
	}
	c, err = n(`{"application":"https://us-east-2.console.aws.amazon.com/codesuite/codedeploy/applications/api","group":"blue","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"}`)
	if err != nil || c.Application != "api" || c.Group != "blue" || c.Region != "us-east-2" {
		t.Fatalf("grupsuz konsol adresi: %+v %v", c, err)
	}
	if cdEndpoint("cn-north-1") != "https://codedeploy.cn-north-1.amazonaws.com.cn" || cdEndpoint("eu-west-1") != "https://codedeploy.eu-west-1.amazonaws.com" {
		t.Fatal("uç nokta")
	}
	for _, s := range []string{
		`{"region":"eu-west-1","application":"web","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"}`,
		`{"region":"eu-west-1","application":"a/b","group":"g","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"}`,
		`{"region":"x","application":"a","group":"g","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"}`,
		`{"region":"eu-west-1","application":"a","group":"g","access_key":"bad","secret_key":"s"}`,
		`{"region":"eu-west-1","application":"a","group":"g","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":""}`,
		`{"region":"eu-west-1","application":"a","group":"g","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s","max_age_h":-1}`,
		`{"region":"eu-west-1","application":"a","group":"g","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s","api_url":"https://x/yol"}`,
	} {
		if _, err := n(s); err == nil {
			t.Fatalf("geçersiz kabul edildi: %s", s)
		}
	}
}
