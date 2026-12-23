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

func TestAWSBatchCheck(t *testing.T) {
	now := time.Now()
	ms := func(h float64) int64 { return now.Add(-time.Duration(h * float64(time.Hour))).UnixMilli() }
	job := func(id, name string, h float64, reason, cReason string, code int) map[string]any {
		j := map[string]any{"jobId": id, "jobName": name, "createdAt": ms(h + 0.5), "stoppedAt": ms(h), "status": "FAILED"}
		if reason != "" {
			j["statusReason"] = reason
		}
		if cReason != "" || code != 0 {
			j["container"] = map[string]any{"reason": cReason, "exitCode": code}
		}
		return j
	}
	queue := map[string]any{"jobQueueName": "gece", "state": "ENABLED", "status": "VALID"}
	var jobs [][]map[string]any // sayfalar
	var qErr, listErr string
	var pages int
	var gotList map[string]any
	h := func(w http.ResponseWriter, r *http.Request) {
		a := r.Header.Get("Authorization")
		if !strings.HasPrefix(a, "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/") || !strings.Contains(a, "/eu-central-1/batch/aws4_request") {
			w.Header().Set("X-Amzn-Errortype", "UnrecognizedClientException")
			w.WriteHeader(403)
			w.Write([]byte(`{"message":"x"}`))
			return
		}
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			w.WriteHeader(400)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var in map[string]any
		json.Unmarshal(b, &in)
		fail := func(typ string) {
			if typ == "html" {
				w.Write([]byte(`<html></html>`))
				return
			}
			w.Header().Set("X-Amzn-Errortype", typ+":http://internal.amazon.com/coral/com.amazon.batch/")
			w.WriteHeader(400)
			w.Write([]byte(`{"message":"Job queue gece is not valid"}`))
		}
		switch r.URL.Path {
		case "/v1/describejobqueues":
			if qErr != "" {
				fail(qErr)
				return
			}
			list := []any{}
			if queue != nil {
				list = append(list, queue)
			}
			out, _ := json.Marshal(map[string]any{"jobQueues": list})
			w.Write(out)
		case "/v1/listjobs":
			if listErr != "" {
				fail(listErr)
				return
			}
			gotList = in
			p := 0
			if tk, _ := in["nextToken"].(string); tk != "" {
				p = int(tk[0] - '0')
			}
			pages++
			resp := map[string]any{"jobSummaryList": []any{}}
			if p < len(jobs) {
				resp["jobSummaryList"] = jobs[p]
				if p+1 < len(jobs) {
					resp["nextToken"] = string(rune('0' + p + 1))
				}
			}
			out, _ := json.Marshal(resp)
			w.Write(out)
		default:
			w.WriteHeader(404)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	check := func(extra string) Result {
		cfg := `{"api_url":"` + srv.URL + `","job_queue":"gece","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"` + extra + `}`
		raw, err := awsBatchChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		pages = 0
		return awsBatchChecker{}.Check(context.Background(), raw)
	}
	en := func(m string) {
		t.Helper()
		if e := i18n.Message("en", m); e == m {
			t.Fatalf("EN çevrilmedi: %q", m)
		}
	}

	// Başarılı: pencereden eski başarısız iş sayılmaz.
	jobs = [][]map[string]any{{job("j1", "eski", 30, "", "", 0)}}
	r := check(``)
	if !r.Up || !strings.Contains(r.Message, "gece kuyruğu etkin, son 24 sa içinde başarısız iş yok") || gotList["jobStatus"] != "FAILED" || gotList["jobQueue"] != "gece" {
		t.Fatalf("başarılı: %+v %v", r, gotList)
	}
	en(r.Message)

	// Tek başarısız: kapsayıcı nedeni + çıkış kodu.
	jobs = [][]map[string]any{{job("j2", "rapor", 1, "Essential container in task exited", "OutOfMemoryError: Container killed", 137)}}
	if r = check(``); r.Up || !strings.Contains(r.Message, "rapor işi başarısız") || !strings.Contains(r.Message, "OutOfMemoryError: Container killed (exitCode=137)") {
		t.Fatalf("tek: %+v", r)
	}
	en(r.Message)
	// Birden çok, sayfalı: en yenisi seçilir, sayı toplanır.
	jobs = [][]map[string]any{
		{job("j3", "a", 3, "Host EC2 terminated", "", 0), job("j4", "b", 0.5, "", "", 0)},
		{job("j5", "c", 5, "", "", 1)},
	}
	if r = check(``); r.Up || !strings.Contains(r.Message, "3 iş başarısız; en yenisi b") || pages != 2 {
		t.Fatalf("çok: %+v %d", r, pages)
	}
	en(r.Message)
	// Ad süzgeci (önek) ve pencere.
	if r = check(`,"job_name":"c*"`); r.Up || !strings.Contains(r.Message, "c işi başarısız") || !strings.Contains(r.Message, "exitCode=1") {
		t.Fatalf("süzgeç: %+v", r)
	}
	en(r.Message)
	if r = check(`,"job_name":"c","window_h":4`); !r.Up {
		t.Fatalf("pencere: %+v", r)
	}
	if r = check(`,"job_name":"a"`); r.Up || !strings.HasSuffix(r.Message, "Host EC2 terminated") {
		t.Fatalf("a: %+v", r)
	}
	// Eski sayfadan sonra devam edilmez.
	jobs = [][]map[string]any{{job("j1", "eski", 30, "", "", 0)}, {job("j9", "x", 1, "", "", 0)}}
	if r = check(``); !r.Up || pages != 1 {
		t.Fatalf("sayfa sonu: %+v %d", r, pages)
	}
	jobs = nil

	// Kuyruk durumu.
	queue["state"] = "DISABLED"
	if r = check(``); r.Up || !strings.Contains(r.Message, "kapalı (DISABLED)") {
		t.Fatalf("disabled: %+v", r)
	}
	en(r.Message)
	if r = check(`,"disabled_ok":true`); !r.Up || !strings.Contains(r.Message, "kapalı (DISABLED), son 24 sa") {
		t.Fatalf("disabled_ok: %+v", r)
	}
	en(r.Message)
	queue["state"], queue["status"], queue["statusReason"] = "ENABLED", "INVALID", "CE ortamı geçersiz\nayrıntı"
	if r = check(``); r.Up || !strings.HasSuffix(r.Message, "geçersiz (INVALID): CE ortamı geçersiz") {
		t.Fatalf("invalid: %+v", r)
	}
	en(r.Message)
	queue["status"] = "DELETING"
	if r = check(``); r.Up || !strings.Contains(r.Message, "siliniyor (DELETING)") {
		t.Fatalf("deleting: %+v", r)
	}
	en(r.Message)
	saved := queue
	queue = nil
	if r = check(``); r.Up || !strings.Contains(r.Message, "gece kuyruğu eu-central-1 bölgesinde bulunamadı") {
		t.Fatalf("yok: %+v", r)
	}
	en(r.Message)
	queue = saved
	queue["status"] = "VALID"

	for typ, want := range map[string]string{
		"ClientException":       "ClientException): Job queue gece is not valid",
		"AccessDeniedException": "batch:DescribeJobQueues",
		"ThrottlingException":   "istek sınırı",
		"html":                  "gibi görünmüyor",
	} {
		qErr = typ
		if r = check(``); r.Up || !strings.Contains(r.Message, want) {
			t.Fatalf("%s: %+v", typ, r)
		}
		en(r.Message)
	}
	qErr, listErr = "", "AccessDeniedException"
	if r = check(``); r.Up || !strings.Contains(r.Message, "batch:ListJobs") {
		t.Fatalf("list izin: %+v", r)
	}
	listErr = ""
	bad := `{"api_url":"` + srv.URL + `","job_queue":"gece","region":"eu-central-1","access_key":"AKIAOTHERKEYEXAMPLE","secret_key":"s"}`
	raw, _ := awsBatchChecker{}.Normalize(json.RawMessage(bad))
	if r = (awsBatchChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "UnrecognizedClientException") {
		t.Fatalf("imza: %+v", r)
	}
	en(r.Message)
}

func TestAWSBatchNormalize(t *testing.T) {
	base := `"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"`
	for in, want := range map[string][2]string{
		`"job_queue":"gece","region":"eu-west-1"`:                                             {"gece", "eu-west-1"},
		`"job_queue":"arn:aws:batch:us-east-1:123456789012:job-queue/gece_kuyruk"`:            {"gece_kuyruk", "us-east-1"},
		`"job_queue":"arn:aws:batch:us-east-1:123456789012:job-queue/x","region":"eu-west-1"`: {"x", "eu-west-1"},
		`"job_queue":"https://eu-central-1.console.aws.amazon.com/batch/home?region=eu-central-1#queues/detail/arn:aws:batch:eu-central-1:123456789012:job-queue/gece"`: {"gece", "eu-central-1"},
		`"job_queue":"https://us-east-2.console.aws.amazon.com/batch/home#queues/detail/arn%3Aaws%3Abatch%3Aus-east-2%3A123456789012%3Ajob-queue%2Fq1"`:                 {"q1", "us-east-2"},
		`"job_queue":"https://us-east-2.console.aws.amazon.com/batch/home#queues/detail/q2"`:                                                                            {"q2", "us-east-2"},
	} {
		raw, err := awsBatchChecker{}.Normalize(json.RawMessage(`{` + base + `,` + in + `}`))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c AWSBatchConfig
		json.Unmarshal(raw, &c)
		if c.JobQueue != want[0] || c.Region != want[1] || c.WindowH != 24 {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	for _, in := range []string{
		`{` + base + `}`,
		`{` + base + `,"job_queue":"gece"}`,
		`{` + base + `,"job_queue":"gece kuyruk","region":"eu-west-1"}`,
		`{` + base + `,"job_queue":"arn:aws:lambda:eu-west-1:123456789012:function:x"}`,
		`{` + base + `,"job_queue":"https://eu-central-1.console.aws.amazon.com/batch/home?region=eu-central-1#jobs"}`,
		`{` + base + `,"job_queue":"gece","region":"eu-west-1","window_h":0}`,
		`{` + base + `,"job_queue":"gece","region":"eu-west-1","window_h":200}`,
		`{` + base + `,"job_queue":"gece","region":"eu-west-1","job_name":"a*b"}`,
		`{"access_key":"x","secret_key":"s","job_queue":"gece","region":"eu-west-1"}`,
		`{` + base + `,"job_queue":"gece","region":"eu-west-1","api_url":"https://h/yol"}`,
	} {
		if _, err := (awsBatchChecker{}).Normalize(json.RawMessage(in)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", in)
		}
	}
	if tg := (awsBatchChecker{}).Target(json.RawMessage(`{"region":"eu-central-1","job_queue":"gece"}`)); tg != "gece (eu-central-1)" {
		t.Fatal(tg)
	}
}
