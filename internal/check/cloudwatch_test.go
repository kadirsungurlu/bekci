package check

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestCloudWatchCheck(t *testing.T) {
	var metric, composite, body string
	var queries []string
	code := 0
	pages := map[string]string{} // NextToken -> sonraki sayfanın metrik alarmları
	h := func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		queries = append(queries, string(b))
		form, _ := url.ParseQuery(string(b))
		auth := r.Header.Get("Authorization")
		if r.Method != http.MethodPost || r.URL.Path != "/" || r.URL.RawQuery != "" || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded; charset=utf-8" || !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/") ||
			!strings.Contains(auth, "/eu-central-1/monitoring/aws4_request") {
			w.WriteHeader(403)
			w.Write([]byte(`<ErrorResponse><Error><Type>Sender</Type><Code>SignatureDoesNotMatch</Code><Message>x</Message></Error></ErrorResponse>`))
			return
		}
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		m, next := metric, ""
		if tok := form.Get("NextToken"); tok != "" {
			m = pages[tok]
		} else if len(pages) > 0 {
			next = "<NextToken>p2</NextToken>"
		}
		w.Write([]byte(`<DescribeAlarmsResponse xmlns="http://monitoring.amazonaws.com/doc/2010-08-01/"><DescribeAlarmsResult><MetricAlarms>` +
			m + `</MetricAlarms><CompositeAlarms>` + composite + `</CompositeAlarms>` + next + `</DescribeAlarmsResult></DescribeAlarmsResponse>`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	alarm := func(name, state, reason string) string {
		return `<member><AlarmName>` + name + `</AlarmName><StateValue>` + state + `</StateValue><StateReason>` + reason + `</StateReason></member>`
	}
	ch := cloudWatchChecker{}
	run := func(extra string) Result {
		cfg := `{"region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli/anahtar+x","api_url":"` + srv.URL + `"` + extra + `}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		queries = nil
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	metric = alarm("api-5xx", "OK", "fine")
	r := run(`,"alarms":"api-5xx"`)
	if !r.Up || r.Message != "CloudWatch: api-5xx OK" || !strings.Contains(queries[0], "Action=DescribeAlarms") ||
		!strings.Contains(queries[0], "AlarmNames.member.1=api-5xx") || !strings.Contains(queries[0], "AlarmTypes.member.2=CompositeAlarm") {
		t.Fatalf("ok: %+v %v", r, queries)
	}

	metric = alarm("api-5xx", "ALARM", "Threshold Crossed: 1 datapoint [12.0] was greater than the threshold (5.0).\nsecond line") + alarm("db cpu", "OK", "")
	composite = alarm("site-down", "ALARM", "")
	r = run(`,"alarms":"api-5xx\ndb cpu, site-down"`)
	if r.Up || !strings.Contains(r.Message, "2/3 alarm ALARM durumunda: api-5xx (Threshold Crossed: 1 datapoint [12.0] was greater than the threshold (5.0).); site-down") ||
		strings.Contains(r.Message, "second line") || !strings.Contains(queries[0], "AlarmNames.member.2=db+cpu") {
		t.Fatalf("alarm: %+v %v", r, queries)
	}
	if !strings.HasPrefix(en(r), "CloudWatch: 2/3 alarms in ALARM state: api-5xx") {
		t.Fatalf("alarm EN: %s", en(r))
	}
	composite = ""

	// Bulunamayan ad.
	metric = alarm("api-5xx", "OK", "")
	r = run(`,"alarms":"api-5xx\nyok-alarm"`)
	if r.Up || !strings.Contains(r.Message, "bulunamadı: yok-alarm") || en(r) != "CloudWatch: alarm not found in region eu-central-1: yok-alarm" {
		t.Fatalf("missing: %+v %s", r, en(r))
	}
	metric = ""
	r = run(`,"alarms":"yok"`)
	if r.Up || !strings.Contains(r.Message, "bulunamadı: yok") {
		t.Fatalf("none: %+v", r)
	}

	// INSUFFICIENT_DATA: varsayılan bilgi, seçimli down.
	metric = alarm("a", "OK", "") + alarm("b", "INSUFFICIENT_DATA", "no data")
	r = run(`,"prefix":"prod-"`)
	if !r.Up || r.Message != "CloudWatch: 1 alarm OK, 1 alarmda yeterli veri yok: b" || !strings.Contains(queries[0], "AlarmNamePrefix=prod-") {
		t.Fatalf("insuf: %+v %v", r, queries)
	}
	if en(r) != "CloudWatch: 1 alarms OK, 1 alarms have insufficient data: b" {
		t.Fatalf("insuf EN: %s", en(r))
	}
	r = run(`,"prefix":"prod-","insufficient_down":true`)
	if r.Up || !strings.Contains(r.Message, "1/2 alarmda yeterli veri yok (INSUFFICIENT_DATA): b (no data)") {
		t.Fatalf("insuf down: %+v", r)
	}

	// Önek: boş, sayfalama, 4+ alarm listesi kısaltılır.
	metric = ""
	r = run(`,"prefix":"prod-"`)
	if r.Up || !strings.Contains(r.Message, "prod- önekiyle başlayan alarm eu-central-1 bölgesinde yok") {
		t.Fatalf("prefix empty: %+v", r)
	}
	metric = alarm("a", "ALARM", "") + alarm("b", "ALARM", "")
	pages["p2"] = alarm("c", "ALARM", "") + alarm("d", "ALARM", "") + alarm("e", "OK", "")
	r = run(`,"prefix":"prod-"`)
	if r.Up || r.Message != "CloudWatch: 4/5 alarm ALARM durumunda: a; b; c; +1" || len(queries) != 2 || !strings.Contains(queries[1], "NextToken=p2") {
		t.Fatalf("pages: %+v %v", r, queries)
	}
	delete(pages, "p2")
	metric = alarm("a", "OK", "") + alarm("b", "OK", "")
	r = run(`,"prefix":"prod-"`)
	if !r.Up || en(r) != "CloudWatch: all 2 alarms OK" {
		t.Fatalf("all ok: %+v %s", r, en(r))
	}

	// Hatalar.
	for _, tc := range []struct {
		code       int
		body, want string
	}{
		{403, `<ErrorResponse><Error><Code>AccessDenied</Code></Error></ErrorResponse>`, "cloudwatch:DescribeAlarms izni"},
		{400, `<ErrorResponse><Error><Code>Throttling</Code></Error></ErrorResponse>`, "istek sınırı"},
		{403, `<ErrorResponse><Error><Code>InvalidClientTokenId</Code></Error></ErrorResponse>`, "kimlik bilgisi reddedildi (InvalidClientTokenId)"},
		{302, ``, "yönlendirme döndürdü (HTTP 302)"},
		{500, `<html>`, "CloudWatch API'si gibi görünmüyor (HTTP 500)"},
		{200, `<html>`, "CloudWatch API'si gibi görünmüyor (HTTP 200)"},
	} {
		code, body = tc.code, tc.body
		r = run(`,"alarms":"a"`)
		if r.Up || !strings.Contains(r.Message, tc.want) || strings.Contains(en(r), "ı") {
			t.Fatalf("%d %s: %+v / %s", tc.code, tc.body, r, en(r))
		}
	}
	code = 0
	// İmza reddi (yanlış bölge).
	n, _ := ch.Normalize(json.RawMessage(`{"alarms":"a","region":"us-east-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x","api_url":"` + srv.URL + `"}`))
	if r = ch.Check(context.Background(), n); r.Up || !strings.Contains(r.Message, "SignatureDoesNotMatch") {
		t.Fatalf("sig: %+v", r)
	}
}

func TestCloudWatchNormalize(t *testing.T) {
	ch := cloudWatchChecker{}
	base := `"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"`
	n, err := ch.Normalize(json.RawMessage(`{"alarms":"https://eu-west-1.console.aws.amazon.com/cloudwatch/home?region=eu-west-1#alarmsV2:alarm/api%205xx?~(search~'x)\nb\nb",` + base + `}`))
	if err != nil {
		t.Fatal(err)
	}
	var c CloudWatchConfig
	json.Unmarshal(n, &c)
	if c.Alarms != "api 5xx\nb" || c.Region != "eu-west-1" || ch.Target(n) != "api 5xx +1 (eu-west-1)" {
		t.Fatalf("console: %+v %s", c, ch.Target(n))
	}
	n, _ = ch.Normalize(json.RawMessage(`{"prefix":" prod- ","region":"EU-Central-1",` + base + `}`))
	if ch.Target(n) != "prod-* (eu-central-1)" {
		t.Fatalf("prefix target: %s", ch.Target(n))
	}
	for _, bad := range []string{
		`{"region":"eu-central-1",` + base + `}`,
		`{"alarms":"a","prefix":"p","region":"eu-central-1",` + base + `}`,
		`{"alarms":"a\u0001","region":"eu-central-1",` + base + `}`,
		`{"alarms":"https://console.aws.amazon.com/cloudwatch/home#dashboards","region":"eu-central-1",` + base + `}`,
		`{"alarms":"a","region":"avrupa",` + base + `}`,
		`{"alarms":"a","region":"eu-central-1","access_key":"kisa","secret_key":"x"}`,
		`{"alarms":"a","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":""}`,
		`{"alarms":"a","region":"eu-central-1","api_url":"https://x/yol",` + base + `}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edildi: %s", bad)
		}
	}
	var names []string
	for i := 0; i < 101; i++ {
		names = append(names, "al"+strconv.Itoa(i))
	}
	if _, err := ch.Normalize(json.RawMessage(`{"alarms":"` + strings.Join(names, ",") + `","region":"eu-central-1",` + base + `}`)); err == nil {
		t.Fatal("101 ad kabul edildi")
	}
}
