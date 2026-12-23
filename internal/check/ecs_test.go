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

func TestECSCheck(t *testing.T) {
	svc := `{"services":[]}`
	var gotBody, gotTok string
	h := func(w http.ResponseWriter, r *http.Request) {
		a := r.Header.Get("Authorization")
		if !strings.HasPrefix(a, "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/") ||
			!strings.Contains(a, "/eu-central-1/ecs/aws4_request") {
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"InvalidSignatureException","message":"x"}`))
			return
		}
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-amz-json-1.1" ||
			r.Header.Get("X-Amz-Target") != "AmazonEC2ContainerServiceV20141113.DescribeServices" {
			w.WriteHeader(400)
			return
		}
		b, _ := io.ReadAll(r.Body)
		gotBody, gotTok = string(b), r.Header.Get("X-Amz-Security-Token")
		var q struct {
			Cluster string `json:"cluster"`
		}
		json.Unmarshal(b, &q)
		switch q.Cluster {
		case "prod":
			w.Write([]byte(svc))
		case "yok":
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"com.amazonaws.ecs#ClusterNotFoundException","message":"x"}`))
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
		case "eksik":
			w.Write([]byte(`{"services":[],"failures":[{"arn":"x","reason":"MISSING"}]}`))
		case "yon":
			http.Redirect(w, r, "/login", http.StatusFound)
		default:
			w.WriteHeader(500)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := ecsChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return ecsChecker{}.Check(context.Background(), raw)
	}
	dep := func(st, roll, reason string, run, want int, age time.Duration) string {
		ts := float64(time.Now().Add(-age).UnixMilli()) / 1000
		return fmt.Sprintf(`{"status":%q,"rolloutState":%q,"rolloutStateReason":%q,"taskDefinition":"arn:aws:ecs:eu-central-1:123456789012:task-definition/web:42","desiredCount":%d,"runningCount":%d,"createdAt":%.3f}`, st, roll, reason, want, run, ts)
	}
	set := func(status string, run, want int, ev string, deps ...string) {
		evs := "[]"
		if ev != "" {
			evs = `[{"createdAt":1700000000.5,"message":` + fmt.Sprintf("%q", ev) + `}]`
		}
		svc = fmt.Sprintf(`{"services":[{"serviceName":"web","status":%q,"desiredCount":%d,"runningCount":%d,"deployments":[%s],"events":%s}],"failures":[]}`, status, want, run, strings.Join(deps, ","), evs)
	}
	base := `"api_url":"` + srv.URL + `/","region":"EU-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s3cr3t"`
	cfg := func(cluster, extra string) string {
		return `{` + base + `,"cluster":"` + cluster + `","service":"web"` + extra + `}`
	}

	// Sağlıklı.
	set("ACTIVE", 3, 3, "", dep("PRIMARY", "COMPLETED", "", 3, 3, time.Hour))
	r := run(cfg("prod", ""))
	if !r.Up || !strings.Contains(r.Message, "3/3 görev çalışıyor (web:42)") {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if !strings.Contains(gotBody, `"cluster":"prod"`) || !strings.Contains(gotBody, `"services":["web"]`) || gotTok != "" {
		t.Fatalf("gövde/belirteç: %s %q", gotBody, gotTok)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "3/3 tasks running (web:42)") {
		t.Fatalf("EN: %q", en)
	}
	// Dağıtım başarısız + neden; oturum belirteci gider.
	set("ACTIVE", 2, 3, "", dep("PRIMARY", "FAILED", "ECS deployment circuit breaker: tasks failed to start.\nayrıntı", 0, 3, 10*time.Minute), dep("ACTIVE", "COMPLETED", "", 2, 3, time.Hour))
	r = run(cfg("prod", `,"session_token":"tok123"`))
	if r.Up || !strings.HasSuffix(r.Message, "dağıtımı başarısız (web:42): ECS deployment circuit breaker: tasks failed to start.") || gotTok != "tok123" {
		t.Fatalf("başarısız: %+v %q", r, gotTok)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "deployment failed (web:42): ECS deployment") {
		t.Fatalf("EN: %q", en)
	}
	set("ACTIVE", 1, 3, "", dep("PRIMARY", "FAILED", "", 0, 3, time.Minute))
	if r = run(cfg("prod", "")); r.Up || !strings.HasSuffix(r.Message, "dağıtımı başarısız (web:42)") {
		t.Fatalf("nedensiz: %+v", r)
	}
	// Süren dağıtım beklenir; süre sınırı aşılırsa çalışmıyor.
	set("ACTIVE", 1, 3, "", dep("PRIMARY", "IN_PROGRESS", "", 1, 3, 40*time.Minute))
	if r = run(cfg("prod", "")); !r.Up || !strings.Contains(r.Message, "dağıtımı sürüyor (web:42, 1/3 görev)") {
		t.Fatalf("süren: %+v", r)
	}
	if r = run(cfg("prod", `,"rollout_max_min":30`)); r.Up || !strings.Contains(r.Message, "en fazla 30 dk") {
		t.Fatalf("uzun süren: %+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.Contains(en, "at most 30 min") {
		t.Fatalf("EN: %q", en)
	}
	// Eksik görev + son olay.
	set("ACTIVE", 1, 3, "(service web) was unable to place a task because no container instance met all of its requirements.", dep("PRIMARY", "COMPLETED", "", 1, 3, time.Hour))
	if r = run(cfg("prod", "")); r.Up || !strings.Contains(r.Message, "1/3 görev çalışıyor: (service web) was unable") {
		t.Fatalf("eksik: %+v", r)
	}
	set("ACTIVE", 0, 2, "")
	if r = run(cfg("prod", "")); r.Up || !strings.HasSuffix(r.Message, "0/2 görev çalışıyor") {
		t.Fatalf("eksik olaysız: %+v", r)
	}
	// INACTIVE, DRAINING.
	set("INACTIVE", 0, 0, "")
	if r = run(cfg("prod", "")); r.Up || !strings.Contains(r.Message, "INACTIVE") {
		t.Fatalf("inactive: %+v", r)
	}
	set("DRAINING", 0, 0, "")
	if r = run(cfg("prod", "")); r.Up || !strings.Contains(r.Message, "DRAINING") {
		t.Fatalf("draining: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en == r.Message {
		t.Fatalf("EN: %q", en)
	}
	// Hatalar.
	for name, want := range map[string]string{
		"yok":        "kümesi eu-central-1 bölgesinde bulunamadı",
		"eksik":      "hizmeti eksik kümesinde bulunamadı",
		"yasak":      "ecs:DescribeServices",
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
	bad := `{"api_url":"` + srv.URL + `","region":"eu-central-1","access_key":"AKIAOTHERKEYEXAMPLE","secret_key":"s","cluster":"prod","service":"web"}`
	if r = run(bad); r.Up || !strings.Contains(r.Message, "InvalidSignatureException") {
		t.Fatalf("imza: %+v", r)
	}
}

func TestECSNormalize(t *testing.T) {
	n := func(s string) (ECSConfig, error) {
		raw, err := ecsChecker{}.Normalize(json.RawMessage(s))
		var c ECSConfig
		if err == nil {
			json.Unmarshal(raw, &c)
		}
		return c, err
	}
	k := `,"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"}`
	c, err := n(`{"service":"https://eu-west-1.console.aws.amazon.com/ecs/v2/clusters/prod-1/services/web_api/health?region=eu-west-1"` + k)
	if err != nil || c.Cluster != "prod-1" || c.Service != "web_api" || c.Region != "eu-west-1" {
		t.Fatalf("konsol adresi: %+v %v", c, err)
	}
	c, err = n(`{"service":"arn:aws:ecs:us-east-2:123456789012:service/prod/web"` + k)
	if err != nil || c.Cluster != "prod" || c.Service != "web" || c.Region != "us-east-2" {
		t.Fatalf("ARN: %+v %v", c, err)
	}
	c, err = n(`{"region":"eu-west-1","service":"web"` + k)
	if err != nil || c.Cluster != "default" {
		t.Fatalf("varsayılan küme: %+v %v", c, err)
	}
	if ecsEndpoint("cn-north-1") != "https://ecs.cn-north-1.amazonaws.com.cn" || ecsEndpoint("eu-west-1") != "https://ecs.eu-west-1.amazonaws.com" {
		t.Fatal("uç nokta")
	}
	for _, bad := range []string{
		`{"region":"avrupa","service":"web"` + k,
		`{"region":"eu-west-1","service":"a b"` + k,
		`{"region":"eu-west-1","cluster":"a/b","service":"web"` + k,
		`{"region":"eu-west-1","service":"web","access_key":"kisa","secret_key":"s"}`,
		`{"region":"eu-west-1","service":"web","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":""}`,
		`{"region":"eu-west-1","service":"web","api_url":"ftp://x"` + k,
		`{"region":"eu-west-1","service":"web","rollout_max_min":20000` + k,
	} {
		if _, err := n(bad); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		} else if en := i18n.Message("en", err.Error()); en == err.Error() {
			t.Fatalf("EN yok: %q", err.Error())
		}
	}
}
