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

func TestEC2Check(t *testing.T) {
	var items, body string
	var queries []string
	code := 0
	page2 := ""
	h := func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.RawQuery)
		if r.Method != http.MethodGet || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/ec2/aws4_request") {
			w.WriteHeader(401)
			w.Write([]byte(`<Response><Errors><Error><Code>AuthFailure</Code></Error></Errors></Response>`))
			return
		}
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		m, next := items, ""
		if r.URL.Query().Get("NextToken") == "p2" {
			m = page2
		} else if page2 != "" {
			next = "<nextToken>p2</nextToken>"
		}
		w.Write([]byte(`<DescribeInstanceStatusResponse xmlns="http://ec2.amazonaws.com/doc/2016-11-15/"><requestId>x</requestId><instanceStatusSet>` +
			m + `</instanceStatusSet>` + next + `</DescribeInstanceStatusResponse>`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	inst := func(id, state, sys, ins, ev string) string {
		return `<item><instanceId>` + id + `</instanceId><instanceState><code>16</code><name>` + state + `</name></instanceState>` +
			`<systemStatus><status>` + sys + `</status></systemStatus><instanceStatus><status>` + ins + `</status></instanceStatus>` +
			`<eventsSet>` + ev + `</eventsSet></item>`
	}
	const a, b, c = "i-0123456789abcdef0", "i-1234abcd", "i-0fedcba9876543210"
	ch := ec2Checker{}
	run := func(extra string) Result {
		cfg := `{"region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"` + extra + `}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		queries = nil
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	items = inst(a, "running", "ok", "ok", "")
	r := run(`,"instances":"I-0123456789ABCDEF0"`)
	if !r.Up || r.Message != "EC2: "+a+" çalışıyor, durum denetimleri ok" ||
		!strings.Contains(queries[0], "Action=DescribeInstanceStatus") || !strings.Contains(queries[0], "IncludeAllInstances=true") ||
		!strings.Contains(queries[0], "InstanceId.1="+a) || strings.Contains(queries[0], "MaxResults") {
		t.Fatalf("ok: %+v %v", r, queries)
	}
	if en(r) != "EC2: "+a+" running, status checks ok" {
		t.Fatalf("ok EN: %s", en(r))
	}

	// impaired ve durdurulmuş düşürür; zamanlanmış olay iletide.
	ev := `<item><code>system-reboot</code><description>scheduled reboot</description><notBefore>2026-12-30T03:00:00.000Z</notBefore></item>` +
		`<item><code>instance-stop</code><description>[Completed] done</description></item>`
	items = inst(a, "running", "impaired", "ok", ev) + inst(b, "stopped", "not-applicable", "not-applicable", "") + inst(c, "running", "ok", "ok", "")
	r = run(`,"instances":"` + a + `, ` + b + `\n` + c + `"`)
	want := "EC2: 2/3 örnek sorunlu: " + a + " (system impaired); " + b + " (stopped); zamanlanmış olay: " + a + " system-reboot 2026-12-30 03:00 UTC"
	if r.Up || r.Message != want {
		t.Fatalf("down: %+v", r)
	}
	if !strings.HasPrefix(en(r), "EC2: 2/3 instances have problems: ") || !strings.Contains(en(r), "; scheduled event: ") {
		t.Fatalf("down EN: %s", en(r))
	}

	// stopped_ok ve initializing beklenir.
	items = inst(a, "running", "initializing", "initializing", "") + inst(b, "stopped", "not-applicable", "not-applicable", "")
	r = run(`,"instances":"` + a + `,` + b + `","stopped_ok":true`)
	if !r.Up || !strings.Contains(r.Message, "0 örnek sağlıklı, 2 örnek bekleniyor") || !strings.Contains(r.Message, "system initializing") {
		t.Fatalf("wait: %+v", r)
	}
	if !strings.HasPrefix(en(r), "EC2: 0 instances healthy, 2 instances pending") {
		t.Fatalf("wait EN: %s", en(r))
	}

	// Yalnız durdurulmuş (izinli) örnek ayrı iletiyle.
	items = inst(a, "running", "ok", "ok", "") + inst(b, "stopped", "not-applicable", "not-applicable", "")
	r = run(`,"instances":"` + a + `,` + b + `","stopped_ok":true`)
	if !r.Up || !strings.Contains(r.Message, "1 örnek sağlıklı, 1 örnek durdurulmuş (izinli): "+b+" (stopped)") {
		t.Fatalf("stopped_ok: %+v", r)
	}
	if !strings.HasPrefix(en(r), "EC2: 1 instances healthy, 1 instances stopped (allowed)") {
		t.Fatalf("stopped_ok EN: %s", en(r))
	}

	// Sağlıklı ama zamanlanmış olay var.
	items = inst(a, "running", "ok", "ok", `<item><code>instance-retirement</code><description>retire</description></item>`)
	r = run(`,"instances":"` + a + `"`)
	if !r.Up || r.Message != "EC2: 1 örnek sağlıklı; zamanlanmış olay: "+a+" instance-retirement" {
		t.Fatalf("event: %+v", r)
	}

	// Bulunamayan kimlik.
	items = inst(a, "running", "ok", "ok", "")
	r = run(`,"instances":"` + a + `,` + b + `"`)
	if r.Up || !strings.Contains(r.Message, "bulunamadı: "+b) {
		t.Fatalf("missing: %+v", r)
	}

	// Tüm bölge, sayfalama, terminated.
	items, page2 = inst(a, "running", "ok", "ok", ""), inst(b, "terminated", "", "", "")
	r = run(``)
	if r.Up || !strings.Contains(r.Message, "1/2 örnek sorunlu: "+b+" (terminated)") || len(queries) != 2 || !strings.Contains(queries[0], "MaxResults=100") {
		t.Fatalf("all: %+v %v", r, queries)
	}
	page2 = ""
	items = ""
	if r = run(``); r.Up || r.Message != "EC2: eu-central-1 bölgesinde örnek yok" {
		t.Fatalf("empty: %+v", r)
	}

	// Hata kodları.
	code, body = 403, `<Response><Errors><Error><Code>UnauthorizedOperation</Code></Error></Errors></Response>`
	if r = run(``); r.Up || !strings.Contains(r.Message, "ec2:DescribeInstanceStatus") {
		t.Fatalf("403: %+v", r)
	}
	code, body = 400, `<Response><Errors><Error><Code>InvalidInstanceID.NotFound</Code></Error></Errors></Response>`
	if r = run(`,"instances":"` + a + `"`); r.Up || !strings.Contains(r.Message, "bulunamadı: "+a) {
		t.Fatalf("notfound: %+v", r)
	}
	code, body = 503, `<html/>`
	if r = run(``); r.Up || r.Message != "Yanıt EC2 API'si gibi görünmüyor (HTTP 503)" {
		t.Fatalf("503: %+v", r)
	}
}

func TestEC2Normalize(t *testing.T) {
	ch := ec2Checker{}
	base := `"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"`
	n, err := ch.Normalize(json.RawMessage(`{` + base + `,"instances":"arn:aws:ec2:eu-west-1:123456789012:instance/i-0123456789abcdef0\nhttps://eu-west-1.console.aws.amazon.com/ec2/home?region=eu-west-1#InstanceDetails:instanceId=i-1234abcd"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c EC2Config
	json.Unmarshal(n, &c)
	if c.Region != "eu-west-1" || c.Instances != "i-0123456789abcdef0\ni-1234abcd" {
		t.Fatalf("ref: %+v", c)
	}
	if got := ch.Target(n); got != "i-0123456789abcdef0 +1 (eu-west-1)" {
		t.Fatalf("target: %s", got)
	}
	for _, bad := range []string{
		`{` + base + `,"region":"eu-west-1","instances":"i-xyz"}`,
		`{` + base + `,"region":"eu-west-1","instances":"arn:aws:ec2:eu-west-1:1:volume/vol-1"}`,
		`{` + base + `,"region":"nowhere"}`,
		`{"region":"eu-west-1","access_key":"AKIAIOSFODNN7EXAMPLE"}`,
		`{` + base + `,"region":"eu-west-1","api_url":"https://x/yol"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçmeliydi değil: %s", bad)
		}
	}
	if ec2Endpoint("cn-north-1") != "https://ec2.cn-north-1.amazonaws.com.cn" {
		t.Fatal("cn")
	}
}
