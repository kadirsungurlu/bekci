package check

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestSQSCheck(t *testing.T) {
	var vis, inflight, body, path, query string
	code := 0
	h := func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		path, query = r.URL.Path, string(b)
		if r.Method != http.MethodPost || r.URL.RawQuery != "" || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded; charset=utf-8" || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/sqs/aws4_request") {
			w.WriteHeader(403)
			w.Write([]byte(`<ErrorResponse><Error><Type>Sender</Type><Code>InvalidClientTokenId</Code></Error></ErrorResponse>`))
			return
		}
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		w.Write([]byte(`<GetQueueAttributesResponse xmlns="http://queue.amazonaws.com/doc/2012-11-05/"><GetQueueAttributesResult>` +
			`<Attribute><Name>ApproximateNumberOfMessages</Name><Value>` + vis + `</Value></Attribute>` +
			`<Attribute><Name>ApproximateNumberOfMessagesNotVisible</Name><Value>` + inflight + `</Value></Attribute>` +
			`<Attribute><Name>ApproximateNumberOfMessagesDelayed</Name><Value>2</Value></Attribute>` +
			`</GetQueueAttributesResult><ResponseMetadata><RequestId>x</RequestId></ResponseMetadata></GetQueueAttributesResponse>`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	ch := sqsChecker{}
	run := func(extra string) Result {
		cfg := `{"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"` + extra + `}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	vis, inflight = "5", "1"
	r := run(`,"queue":"https://sqs.eu-central-1.amazonaws.com/123456789012/isler","max_messages":10`)
	if !r.Up || r.Message != "SQS: isler kuyruğunda 5 ileti bekliyor, 1 işleniyor, 2 gecikmeli" || path != "/123456789012/isler" ||
		!strings.Contains(query, "Action=GetQueueAttributes") || !strings.Contains(query, "AttributeName.2=ApproximateNumberOfMessagesNotVisible") {
		t.Fatalf("ok: %+v %s %s", r, path, query)
	}
	if en(r) != "SQS: 5 messages waiting in queue isler, 1 in flight, 2 delayed" {
		t.Fatalf("ok EN: %s", en(r))
	}
	vis = "11"
	if r = run(`,"queue":"arn:aws:sqs:eu-central-1:123456789012:isler","max_messages":10`); r.Up || r.Message != "SQS: isler kuyruğunda 11 ileti bekliyor (sınır 10)" {
		t.Fatalf("max: %+v", r)
	}
	if en(r) != "SQS: 11 messages waiting in queue isler (limit 10)" {
		t.Fatalf("max EN: %s", en(r))
	}
	vis, inflight = "0", "40"
	if r = run(`,"queue":"123456789012/isler.fifo","region":"eu-central-1","max_in_flight":30`); r.Up || r.Message != "SQS: isler.fifo kuyruğunda 40 ileti işleniyor (sınır 30)" {
		t.Fatalf("inflight: %+v", r)
	}
	vis = "1"
	console := "https://eu-central-1.console.aws.amazon.com/sqs/v3/home?region=eu-central-1#/queues/https%3A%2F%2Fsqs.eu-central-1.amazonaws.com%2F123456789012%2Fisler-dlq"
	if r = run(`,"queue":"` + console + `","dead_letter":true`); r.Up || r.Message != "SQS: ölü mektup kuyruğu isler-dlq içinde 1 ileti var" || path != "/123456789012/isler-dlq" {
		t.Fatalf("dlq: %+v %s", r, path)
	}
	if en(r) != "SQS: dead-letter queue isler-dlq holds 1 message(s)" {
		t.Fatalf("dlq EN: %s", en(r))
	}
	code, body = 400, `<ErrorResponse><Error><Type>Sender</Type><Code>AWS.SimpleQueueService.NonExistentQueue</Code></Error></ErrorResponse>`
	if r = run(`,"queue":"123456789012/yok","region":"eu-central-1"`); r.Up || r.Message != "SQS: yok kuyruğu eu-central-1 bölgesinde bulunamadı" {
		t.Fatalf("yok: %+v", r)
	}
	body = `<ErrorResponse><Error><Code>AccessDenied</Code></Error></ErrorResponse>`
	code = 403
	if r = run(`,"queue":"123456789012/isler","region":"eu-central-1"`); r.Up || !strings.Contains(r.Message, "sqs:GetQueueAttributes") {
		t.Fatalf("izin: %+v", r)
	}
	code, body = 200, `<html>nope</html>`
	if r = run(`,"queue":"123456789012/isler","region":"eu-central-1"`); r.Up || !strings.Contains(r.Message, "SQS API") {
		t.Fatalf("html: %+v", r)
	}
	code = 0
	// Yanlış bölge ile imza tutmaz: kimlik hatası.
	if r = run(`,"queue":"123456789012/isler","region":"eu-west-1"`); r.Up || !strings.Contains(r.Message, "InvalidClientTokenId") {
		t.Fatalf("imza: %+v", r)
	}

	for _, bad := range []string{
		`{"queue":"","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"queue":"12345/isler","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"queue":"123456789012/is ler","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"queue":"https://example.com/a/b/c","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"queue":"123456789012/isler","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"queue":"123456789012/isler","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x","max_messages":-1}`,
		`{"queue":"123456789012/isler","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x","api_url":"https://h/yol"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçersiz kabul edildi: %s", bad)
		}
	}
	n, _ := ch.Normalize(json.RawMessage(`{"queue":"https://sqs.us-east-1.amazonaws.com/123456789012/a","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`))
	if got := ch.Target(n); got != "a (us-east-1)" {
		t.Fatalf("target: %s", got)
	}
}
