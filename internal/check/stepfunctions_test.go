package check

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestStepFunctionsCheck(t *testing.T) {
	const sm = "arn:aws:states:eu-central-1:123456789012:stateMachine:Siparis"
	now := time.Now()
	ts := func(h float64) float64 { return float64(now.Add(-time.Duration(h*float64(time.Hour))).Unix()) + 0.25 }
	ex := func(name, st string, h float64) map[string]any {
		e := map[string]any{"executionArn": "arn:aws:states:eu-central-1:123456789012:execution:Siparis:" + name, "name": name, "status": st, "startDate": ts(h + 0.1)}
		if st != "RUNNING" {
			e["stopDate"] = ts(h)
		}
		return e
	}
	var execs []map[string]any
	var listErr, descErr string
	var gotBody map[string]any
	describes := 0
	h := func(w http.ResponseWriter, r *http.Request) {
		a := r.Header.Get("Authorization")
		if !strings.HasPrefix(a, "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/") || !strings.Contains(a, "/eu-central-1/states/aws4_request") {
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"com.amazon.coral.service#UnrecognizedClientException","message":"x"}`))
			return
		}
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-amz-json-1.0" {
			w.WriteHeader(400)
			return
		}
		b, _ := io.ReadAll(r.Body)
		switch r.Header.Get("X-Amz-Target") {
		case "AWSStepFunctions.ListExecutions":
			gotBody = nil
			json.Unmarshal(b, &gotBody)
			switch listErr {
			case "html":
				w.Write([]byte(`<html></html>`))
				return
			case "":
			default:
				w.WriteHeader(400)
				w.Write([]byte(`{"__type":"` + listErr + `","message":"x"}`))
				return
			}
			out, _ := json.Marshal(map[string]any{"executions": execs})
			w.Write(out)
		case "AWSStepFunctions.DescribeExecution":
			describes++
			if descErr != "" {
				w.WriteHeader(400)
				w.Write([]byte(`{"__type":"` + descErr + `"}`))
				return
			}
			w.Write([]byte(`{"status":"FAILED","error":"Lambda.Unknown","cause":"{\"errorMessage\":\"Stok servisi yanit vermedi\\nsatir 2\",\"errorType\":\"Error\"}"}`))
		default:
			w.WriteHeader(400)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	run := func(extra string) Result {
		cfg := `{"api_url":"` + srv.URL + `","state_machine":"` + sm + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"` + extra + `}`
		raw, err := stepFunctionsChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return stepFunctionsChecker{}.Check(context.Background(), raw)
	}
	en := func(m string) {
		t.Helper()
		if e := i18n.Message("en", m); e == m {
			t.Fatalf("EN çevrilmedi: %q", m)
		}
	}

	// Başarılı: süren yürütme beklenmez, eski başarısızlık sayılmaz.
	execs = []map[string]any{ex("c", "RUNNING", 0), ex("b", "SUCCEEDED", 2), ex("a", "FAILED", 5)}
	r := run(``)
	if !r.Up || !strings.Contains(r.Message, "Siparis son yürütme başarılı") || gotBody["stateMachineArn"] != sm || gotBody["maxResults"] != float64(50) || describes != 0 {
		t.Fatalf("başarılı: %+v %v", r, gotBody)
	}
	en(r.Message)

	// Başarısız: DescribeExecution nedeni (Lambda JSON errorMessage ilk satırı), art arda sayısı.
	execs = []map[string]any{ex("e", "FAILED", 1), ex("d", "TIMED_OUT", 2), ex("b", "SUCCEEDED", 3)}
	r = run(``)
	if r.Up || !strings.Contains(r.Message, "yürütmesi e FAILED") || !strings.Contains(r.Message, "Lambda.Unknown: Stok servisi yanit vermedi (art arda 2)") ||
		strings.Contains(r.Message, "satir 2") || describes != 1 {
		t.Fatalf("başarısız: %+v", r)
	}
	en(r.Message)

	// DescribeExecution izni yoksa yalnız durum.
	descErr = "AccessDeniedException"
	execs = []map[string]any{ex("t", "TIMED_OUT", 1)}
	if r = run(``); r.Up || !strings.HasSuffix(r.Message, "önce") || !strings.Contains(r.Message, "t TIMED_OUT") {
		t.Fatalf("izinsiz neden: %+v", r)
	}
	en(r.Message)
	descErr = ""

	// ABORTED: varsayılan down, aborted_ok ile geçilir.
	execs = []map[string]any{ex("x", "ABORTED", 1), ex("b", "SUCCEEDED", 4)}
	if r = run(``); r.Up || !strings.Contains(r.Message, "x ABORTED") {
		t.Fatalf("aborted: %+v", r)
	}
	if r = run(`,"aborted_ok":true`); !r.Up {
		t.Fatalf("aborted_ok: %+v", r)
	}
	// Yalnız izinli iptal: "biten yok" değil, iptal yazılır.
	execs = []map[string]any{ex("x", "ABORTED", 1)}
	if r = run(`,"aborted_ok":true`); !r.Up || !strings.Contains(r.Message, "x iptal edildi (izinli)") {
		t.Fatalf("yalnız izinli iptal: %+v", r)
	}
	en(r.Message)

	// max_age_h: bayat, hiç başarılı yok; iş yok; yalnız süren.
	execs = []map[string]any{ex("b", "SUCCEEDED", 30)}
	if r = run(`,"max_age_h":26`); r.Up || !strings.Contains(r.Message, "en fazla 26 sa olmalı") {
		t.Fatalf("bayat: %+v", r)
	}
	en(r.Message)
	execs = []map[string]any{}
	if r = run(`,"max_age_h":26`); r.Up || !strings.Contains(r.Message, "başarılı yok") {
		t.Fatalf("hiç yok: %+v", r)
	}
	en(r.Message)
	if r = run(``); !r.Up || !strings.Contains(r.Message, "biten yürütme yok") {
		t.Fatalf("boş: %+v", r)
	}
	en(r.Message)
	execs = []map[string]any{ex("c", "RUNNING", 0)}
	if r = run(``); !r.Up || !strings.Contains(r.Message, "1 yürütme sürüyor") {
		t.Fatalf("süren: %+v", r)
	}
	en(r.Message)

	for typ, want := range map[string]string{
		"StateMachineDoesNotExist":     "Siparis durum makinesi eu-central-1 bölgesinde bulunamadı",
		"StateMachineTypeNotSupported": "Express",
		"AccessDeniedException":        "states:ListExecutions",
		"InvalidArn":                   "InvalidArn",
		"ThrottlingException":          "istek sınırı",
		"html":                         "gibi görünmüyor",
	} {
		listErr = typ
		if r = run(``); r.Up || !strings.Contains(r.Message, want) {
			t.Fatalf("%s: %+v", typ, r)
		}
		en(r.Message)
	}
	listErr = ""
	bad := `{"api_url":"` + srv.URL + `","state_machine":"` + sm + `","access_key":"AKIAOTHERKEYEXAMPLE","secret_key":"s"}`
	raw, _ := stepFunctionsChecker{}.Normalize(json.RawMessage(bad))
	if r = (stepFunctionsChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "UnrecognizedClientException") {
		t.Fatalf("imza: %+v", r)
	}
	en(r.Message)
}

func TestStepFunctionsNormalize(t *testing.T) {
	base := `"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"`
	for in, want := range map[string][2]string{
		`"arn:aws:states:eu-west-1:123456789012:stateMachine:Gece"`:      {"arn:aws:states:eu-west-1:123456789012:stateMachine:Gece", "eu-west-1"},
		`"arn:aws:states:eu-west-1:123456789012:stateMachine:Gece:prod"`: {"arn:aws:states:eu-west-1:123456789012:stateMachine:Gece:prod", "eu-west-1"},
		`"arn:aws:states:us-east-1:123456789012:execution:Gece:9f1c-aa"`: {"arn:aws:states:us-east-1:123456789012:stateMachine:Gece", "us-east-1"},
		`"https://eu-central-1.console.aws.amazon.com/states/home?region=eu-central-1#/statemachines/view/arn%3Aaws%3Astates%3Aeu-central-1%3A123456789012%3AstateMachine%3ASiparis"`: {"arn:aws:states:eu-central-1:123456789012:stateMachine:Siparis", "eu-central-1"},
		`"https://us-east-1.console.aws.amazon.com/states/home?region=us-east-1#/v2/executions/details/arn:aws:states:us-east-1:123456789012:execution:Gece:abc"`:                     {"arn:aws:states:us-east-1:123456789012:stateMachine:Gece", "us-east-1"},
	} {
		raw, err := stepFunctionsChecker{}.Normalize(json.RawMessage(`{` + base + `,"state_machine":` + in + `}`))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c StepFunctionsConfig
		json.Unmarshal(raw, &c)
		if c.StateMachine != want[0] || c.Region != want[1] {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	for _, in := range []string{
		`{` + base + `}`,
		`{` + base + `,"state_machine":"Gece"}`,
		`{` + base + `,"state_machine":"arn:aws:lambda:eu-west-1:123456789012:function:x"}`,
		`{` + base + `,"state_machine":"arn:aws:states:eu-west-1:123456789012:stateMachine:Gece","max_age_h":9000}`,
		`{"access_key":"x","secret_key":"s","state_machine":"arn:aws:states:eu-west-1:123456789012:stateMachine:Gece"}`,
		`{` + base + `,"state_machine":"arn:aws:states:eu-west-1:123456789012:stateMachine:Gece","api_url":"https://h/yol"}`,
	} {
		if _, err := (stepFunctionsChecker{}).Normalize(json.RawMessage(in)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", in)
		}
	}
	if tg := (stepFunctionsChecker{}).Target(json.RawMessage(`{"region":"eu-central-1","state_machine":"arn:aws:states:eu-central-1:123456789012:stateMachine:Siparis"}`)); tg != "Siparis (eu-central-1)" {
		t.Fatal(tg)
	}
}
