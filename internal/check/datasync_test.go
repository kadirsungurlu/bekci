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

const dsTaskARN = "arn:aws:datasync:eu-central-1:123456789012:task/task-0123456789abcdef0"

func TestDataSyncCheck(t *testing.T) {
	now := time.Now()
	ts := func(h float64) float64 { return float64(now.Add(-time.Duration(h*float64(time.Hour))).Unix()) + 0.5 }
	type ex struct {
		id, st string
		h      float64
		code   string
		detail string
	}
	var execs []ex
	taskStatus := "AVAILABLE"
	var taskErr, listErr string
	pages := 1
	described := 0
	h := func(w http.ResponseWriter, r *http.Request) {
		a := r.Header.Get("Authorization")
		if !strings.HasPrefix(a, "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/") || !strings.Contains(a, "/eu-central-1/datasync/aws4_request") {
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"UnrecognizedClientException","message":"x"}`))
			return
		}
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-amz-json-1.1" {
			w.WriteHeader(400)
			return
		}
		var in map[string]any
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &in)
		fail := func(typ, msg string) {
			w.Header().Set("X-Amzn-Errortype", typ+":http://internal.amazon.com/coral/com.amazonaws.datasync/")
			w.WriteHeader(400)
			w.Write([]byte(`{"message":"` + msg + `"}`))
		}
		switch r.Header.Get("X-Amz-Target") {
		case "FmrsService.DescribeTask":
			if in["TaskArn"] != dsTaskARN {
				fail("InvalidRequestException", "Task not found")
				return
			}
			if taskErr == "html" {
				w.Write([]byte(`<html></html>`))
				return
			}
			if taskErr != "" {
				fail(taskErr, "x")
				return
			}
			out := map[string]any{"TaskArn": dsTaskARN, "Status": taskStatus}
			if taskStatus == "UNAVAILABLE" {
				out["ErrorCode"] = "AgentOffline"
				out["ErrorDetail"] = "The agent is offline"
			}
			json.NewEncoder(w).Encode(out)
		case "FmrsService.ListTaskExecutions":
			if listErr != "" {
				fail(listErr, "x")
				return
			}
			// Sayfalama: execs pages parçaya bölünür.
			start := 0
			if tok, _ := in["NextToken"].(string); tok != "" {
				start = int(tok[0] - '0')
			}
			per := (len(execs) + pages - 1) / max(pages, 1)
			if per == 0 {
				per = 1
			}
			end := min(start+per, len(execs))
			list := []map[string]any{}
			for _, e := range execs[start:end] {
				list = append(list, map[string]any{"TaskExecutionArn": dsTaskARN + "/execution/" + e.id, "Status": e.st})
			}
			out := map[string]any{"TaskExecutions": list}
			if end < len(execs) {
				out["NextToken"] = string(rune('0' + end))
			}
			json.NewEncoder(w).Encode(out)
		case "FmrsService.DescribeTaskExecution":
			described++
			arn, _ := in["TaskExecutionArn"].(string)
			for _, e := range execs {
				if strings.HasSuffix(arn, "/"+e.id) {
					out := map[string]any{"TaskExecutionArn": arn, "Status": e.st, "StartTime": ts(e.h), "Result": map[string]any{"ErrorCode": e.code, "ErrorDetail": e.detail}}
					json.NewEncoder(w).Encode(out)
					return
				}
			}
			fail("InvalidRequestException", "execution not found")
		default:
			w.WriteHeader(400)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	check := func(extra string) Result {
		cfg := `{"api_url":"` + srv.URL + `","task":"` + dsTaskARN + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"` + extra + `}`
		raw, err := dataSyncChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return dataSyncChecker{}.Check(context.Background(), raw)
	}
	en := func(m string) {
		t.Helper()
		if e := i18n.Message("en", m); e == m {
			t.Fatalf("EN çevrilmedi: %q", m)
		}
	}

	// Başarılı: süren beklenmez, eski hata sayılmaz; sıra karışık.
	execs = []ex{{"exec-a", "ERROR", 9, "x", "eski"}, {"exec-c", "TRANSFERRING", 0, "", ""}, {"exec-b", "SUCCESS", 2, "", ""}}
	r := check(``)
	if !r.Up || !strings.Contains(r.Message, "task-0123456789abcdef0 son yürütme başarılı") {
		t.Fatalf("başarılı: %+v", r)
	}
	en(r.Message)

	// Başarısız: ErrorCode + ErrorDetail ilk satırı, art arda; sayfalama ve iki uç seçimi.
	execs = []ex{
		{"exec-new", "ERROR", 1, "PermissionDenied", "Access denied to the S3 bucket\nmore"},
		{"exec-m1", "SUCCESS", 50, "", ""}, {"exec-m2", "SUCCESS", 51, "", ""}, {"exec-m3", "SUCCESS", 52, "", ""},
		{"exec-m4", "SUCCESS", 53, "", ""}, {"exec-m5", "SUCCESS", 54, "", ""},
		{"exec-old", "SUCCESS", 60, "", ""}, {"exec-x", "ERROR", 1.5, "", ""}, {"exec-ok", "SUCCESS", 3, "", ""},
	}
	pages, described = 3, 0
	r = check(``)
	if r.Up || !strings.Contains(r.Message, "exec-new başarısız") || !strings.Contains(r.Message, "PermissionDenied: Access denied to the S3 bucket (art arda 2)") || strings.Contains(r.Message, "more") || described != 6 {
		t.Fatalf("başarısız: %+v %d", r, described)
	}
	en(r.Message)
	pages = 1

	// İptal: varsayılan down, cancel_ok ile geçilir.
	execs = []ex{{"exec-s", "ERROR", 1, "OperationCanceled", ""}, {"exec-b", "SUCCESS", 4, "", ""}}
	if r = check(``); r.Up || !strings.Contains(r.Message, "exec-s başarısız") {
		t.Fatalf("iptal: %+v", r)
	}
	en(r.Message)
	if r = check(`,"cancel_ok":true`); !r.Up {
		t.Fatalf("cancel_ok: %+v", r)
	}
	execs = []ex{{"exec-s", "ERROR", 1, "", ""}}
	if r = check(``); r.Up || !strings.HasSuffix(r.Message, "önce başladı") {
		t.Fatalf("yalın: %+v", r)
	}
	en(r.Message)

	// max_age_h, boş, yalnız süren.
	execs = []ex{{"exec-b", "SUCCESS", 30, "", ""}}
	if r = check(`,"max_age_h":26`); r.Up || !strings.Contains(r.Message, "en fazla 26 sa olmalı") {
		t.Fatalf("bayat: %+v", r)
	}
	en(r.Message)
	execs = nil
	if r = check(`,"max_age_h":26`); r.Up || !strings.Contains(r.Message, "başarılı yok") {
		t.Fatalf("hiç yok: %+v", r)
	}
	en(r.Message)
	if r = check(``); !r.Up || !strings.Contains(r.Message, "biten yürütme yok") {
		t.Fatalf("boş: %+v", r)
	}
	en(r.Message)
	execs = []ex{{"exec-q", "QUEUED", 0, "", ""}}
	if r = check(``); !r.Up || !strings.Contains(r.Message, "1 yürütme sürüyor") {
		t.Fatalf("süren: %+v", r)
	}
	en(r.Message)

	// Görev kullanılamıyor.
	taskStatus = "UNAVAILABLE"
	if r = check(``); r.Up || !strings.Contains(r.Message, "kullanılamıyor") || !strings.Contains(r.Message, "AgentOffline: The agent is offline") {
		t.Fatalf("unavailable: %+v", r)
	}
	en(r.Message)
	taskStatus = "AVAILABLE"

	for typ, want := range map[string]string{
		"AccessDeniedException": "datasync:ListTaskExecutions",
		"ThrottlingException":   "istek sınırı",
		"html":                  "gibi görünmüyor",
	} {
		taskErr = typ
		if r = check(``); r.Up || !strings.Contains(r.Message, want) {
			t.Fatalf("%s: %+v", typ, r)
		}
		en(r.Message)
	}
	taskErr = ""
	listErr = "InvalidRequestException"
	if r = check(``); r.Up || !strings.Contains(r.Message, "InvalidRequestException") {
		t.Fatalf("invalid: %+v", r)
	}
	en(r.Message)
	listErr = ""
	other := strings.Replace(dsTaskARN, "123456789012", "999999999999", 1)
	raw, _ := dataSyncChecker{}.Normalize(json.RawMessage(`{"api_url":"` + srv.URL + `","task":"` + other + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"}`))
	if r = (dataSyncChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "bulunamadı") {
		t.Fatalf("yok: %+v", r)
	}
	en(r.Message)
	raw, _ = dataSyncChecker{}.Normalize(json.RawMessage(`{"api_url":"` + srv.URL + `","task":"` + dsTaskARN + `","access_key":"AKIAOTHERKEYEXAMPLE","secret_key":"s"}`))
	if r = (dataSyncChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "UnrecognizedClientException") {
		t.Fatalf("imza: %+v", r)
	}
	en(r.Message)
}

func TestDataSyncNormalize(t *testing.T) {
	base := `"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"`
	for in, want := range map[string][3]string{
		`"task":"` + dsTaskARN + `"`: {"task-0123456789abcdef0", "eu-central-1", "123456789012"},
		`"task":"https://eu-west-1.console.aws.amazon.com/datasync/home?region=eu-west-1#/tasks/task-0123456789abcdef0","account":"111122223333"`: {"task-0123456789abcdef0", "eu-west-1", "111122223333"},
		`"task":"task-0123456789abcdef0","region":"us-east-1","account":"111122223333"`:                                                          {"task-0123456789abcdef0", "us-east-1", "111122223333"},
	} {
		raw, err := dataSyncChecker{}.Normalize(json.RawMessage(`{` + base + `,` + in + `}`))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c DataSyncConfig
		json.Unmarshal(raw, &c)
		if c.Task != want[0] || c.Region != want[1] || c.Account != want[2] {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	for _, in := range []string{
		`{` + base + `}`,
		`{` + base + `,"task":"task-0123456789abcdef0","region":"eu-west-1"}`,
		`{` + base + `,"task":"arn:aws:glue:eu-west-1:123456789012:job/x"}`,
		`{` + base + `,"task":"https://eu-west-1.console.aws.amazon.com/datasync/home?region=eu-west-1#/tasks","account":"111122223333"}`,
		`{` + base + `,"task":"` + dsTaskARN + `","max_age_h":9000}`,
		`{"access_key":"x","secret_key":"s","task":"` + dsTaskARN + `"}`,
		`{` + base + `,"task":"` + dsTaskARN + `","api_url":"https://h/yol"}`,
	} {
		if _, err := (dataSyncChecker{}).Normalize(json.RawMessage(in)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", in)
		}
	}
	if a := (DataSyncConfig{Task: "task-0123456789abcdef0", Region: "cn-north-1", Account: "123456789012"}).arn(); a != "arn:aws-cn:datasync:cn-north-1:123456789012:task/task-0123456789abcdef0" {
		t.Fatal(a)
	}
	if tg := (dataSyncChecker{}).Target(json.RawMessage(`{"region":"eu-central-1","task":"task-0123456789abcdef0"}`)); tg != "task-0123456789abcdef0 (eu-central-1)" {
		t.Fatal(tg)
	}
}
