package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestAppRunnerCheck(t *testing.T) {
	const arn = "arn:aws:apprunner:eu-central-1:123456789012:service/web-api/0123456789abcdef0123456789abcdef"
	var status, ops, body string
	code := 0
	var targets []string
	h := func(w http.ResponseWriter, r *http.Request) {
		tg := r.Header.Get("X-Amz-Target")
		targets = append(targets, tg)
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-amz-json-1.0" || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/apprunner/aws4_request") {
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"UnrecognizedClientException"}`))
			return
		}
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		if tg == "AppRunner.ListOperations" {
			w.Write([]byte(`{"OperationSummaryList":` + ops + `}`))
			return
		}
		w.Write([]byte(`{"Service":{"ServiceName":"web-api","ServiceArn":"` + arn + `","Status":"` + status + `"}}`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	ch := appRunnerChecker{}
	run := func(svc, extra string) Result {
		targets = nil
		cfg := `{"service":"` + svc + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"` + extra + `}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize: %v", err)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	status, ops = "RUNNING", `[{"Type":"START_DEPLOYMENT","Status":"SUCCEEDED"}]`
	r := run(arn, "")
	if !r.Up || !strings.Contains(r.Message, "web-api hizmeti çalışıyor, son işlem START_DEPLOYMENT SUCCEEDED") || len(targets) != 2 || targets[0] != "AppRunner.DescribeService" {
		t.Fatalf("çalışıyor: %+v %v", r, targets)
	}
	if e := en(r); !strings.Contains(e, "service web-api is running, last operation START_DEPLOYMENT SUCCEEDED") {
		t.Fatalf("en: %s", e)
	}
	console := "https://eu-central-1.console.aws.amazon.com/apprunner/home?region=eu-central-1#/services/dashboard?service_arn=" + strings.ReplaceAll(arn, "/", "%2F") + "&active_tab=logs"
	if r = run(console, ""); !r.Up {
		t.Fatalf("konsol adresi: %+v", r)
	}
	ops = `[{"Type":"START_DEPLOYMENT","Status":"ROLLBACK_SUCCEEDED"}]`
	if r = run(arn, ""); r.Up || !strings.Contains(r.Message, "önceki sürüme geri dönüldü") {
		t.Fatalf("geri alındı: %+v", r)
	}
	if e := en(r); !strings.Contains(e, "rolled back to the previous version") {
		t.Fatalf("en: %s", e)
	}
	if r = run(arn, `,"rollback_ok":true`); !r.Up {
		t.Fatalf("rollback_ok: %+v", r)
	}
	ops = `[{"Type":"UPDATE_SERVICE","Status":"FAILED"}]`
	if r = run(arn, `,"rollback_ok":true`); r.Up || !strings.Contains(r.Message, "son UPDATE_SERVICE işlemi FAILED") {
		t.Fatalf("başarısız: %+v", r)
	}
	ops = `[]`
	if r = run(arn, ""); !r.Up || !strings.HasSuffix(r.Message, "hizmeti çalışıyor") {
		t.Fatalf("işlem yok: %+v", r)
	}
	status, ops = "OPERATION_IN_PROGRESS", `[{"Type":"START_DEPLOYMENT","Status":"IN_PROGRESS"}]`
	if r = run(arn, ""); !r.Up || !strings.Contains(r.Message, "START_DEPLOYMENT işlemi sürüyor") {
		t.Fatalf("sürüyor: %+v", r)
	}
	status = "PAUSED"
	if r = run(arn, ""); r.Up || !strings.Contains(r.Message, "duraklatılmış (PAUSED)") || len(targets) != 1 {
		t.Fatalf("duraklatılmış: %+v %v", r, targets)
	}
	if r = run(arn, `,"paused_ok":true`); !r.Up {
		t.Fatalf("paused_ok: %+v", r)
	}
	status = "CREATE_FAILED"
	if r = run(arn, ""); r.Up || !strings.Contains(r.Message, "CREATE_FAILED durumunda") {
		t.Fatalf("oluşturma başarısız: %+v", r)
	}
	if e := en(r); !strings.Contains(e, "service web-api is in state CREATE_FAILED") {
		t.Fatalf("en: %s", e)
	}
	code, body = 400, `{"__type":"ResourceNotFoundException","Message":"yok"}`
	if r = run(arn, ""); r.Up || !strings.Contains(r.Message, "bulunamadı") {
		t.Fatalf("bulunamadı: %+v", r)
	}
	code, body = 400, `{"__type":"AccessDeniedException"}`
	if r = run(arn, ""); r.Up || !strings.Contains(r.Message, "apprunner:DescribeService") {
		t.Fatalf("erişim reddi: %+v", r)
	}
	code = 0

	for _, bad := range []string{
		`{"service":"","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"service":"web-api","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"service":"arn:aws:apprunner:eu-central-1:123456789012:service/web-api/xyz","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"service":"` + arn + `","access_key":"kotu","secret_key":"x"}`,
		`{"service":"` + arn + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":""}`,
		`{"service":"` + arn + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x","api_url":"https://a/b"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçersiz kabul edildi: %s", bad)
		}
	}
	n, _ := ch.Normalize(json.RawMessage(`{"service":"` + arn + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`))
	if tg := ch.Target(n); tg != "App Runner web-api (eu-central-1)" {
		t.Fatalf("hedef: %s", tg)
	}
}
