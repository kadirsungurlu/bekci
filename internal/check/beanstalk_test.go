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

func TestBeanstalkCheck(t *testing.T) {
	var envs, body, lastQuery, lastAuth, lastTok string
	code := 0
	h := func(w http.ResponseWriter, r *http.Request) {
		lastQuery = r.URL.RawQuery
		lastAuth = r.Header.Get("Authorization")
		lastTok = r.Header.Get("X-Amz-Security-Token")
		if r.Method != http.MethodGet || !strings.HasPrefix(lastAuth, "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/") ||
			!strings.Contains(lastAuth, "/eu-central-1/elasticbeanstalk/aws4_request") {
			w.WriteHeader(403)
			w.Write([]byte(`<ErrorResponse><Error><Type>Sender</Type><Code>SignatureDoesNotMatch</Code><Message>x</Message></Error></ErrorResponse>`))
			return
		}
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		w.Write([]byte(`<DescribeEnvironmentsResponse xmlns="http://elasticbeanstalk.amazonaws.com/docs/2010-12-01/"><DescribeEnvironmentsResult><Environments>` +
			envs + `</Environments></DescribeEnvironmentsResult><ResponseMetadata><RequestId>1</RequestId></ResponseMetadata></DescribeEnvironmentsResponse>`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	env := func(status, health, hs string) string {
		return `<member><EnvironmentName>web-prod</EnvironmentName><EnvironmentId>e-abcde12345</EnvironmentId><Status>` + status +
			`</Status><Health>` + health + `</Health><HealthStatus>` + hs + `</HealthStatus><VersionLabel>v12</VersionLabel></member>`
	}
	ch := beanstalkChecker{}
	run := func(cfg string) Result {
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	base := `{"environment":"web-prod","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli/anahtar+x","api_url":"` + srv.URL + `"`
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	// Green; sorgu ve imza.
	envs = env("Ready", "Green", "Ok")
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "web-prod sağlıklı (Ok), durum Ready, v12") ||
		!strings.Contains(lastQuery, "Action=DescribeEnvironments") || !strings.Contains(lastQuery, "EnvironmentNames.member.1=web-prod") ||
		!strings.Contains(lastQuery, "Version=2010-12-01") || lastTok != "" {
		t.Fatalf("green: %+v %s", r, lastQuery)
	}
	if !strings.Contains(en(r), "web-prod is healthy (Ok), status Ready, v12") {
		t.Fatalf("green EN: %s", en(r))
	}
	// Red + oturum belirteci; kimlikle sorgu, uygulama adı.
	envs = env("Ready", "Red", "Severe")
	r = run(strings.Replace(base, `"web-prod"`, `"E-ABCDE12345","application":"My App"`, 1) + `,"session_token":"FQoGZXIvYXdzE"}`)
	if r.Up || !strings.Contains(en(r), "health red (Severe)") || lastTok != "FQoGZXIvYXdzE" ||
		!strings.Contains(lastQuery, "EnvironmentIds.member.1=e-abcde12345") || !strings.Contains(lastQuery, "ApplicationName=My%20App") {
		t.Fatalf("red: %+v %s %s", r, en(r), lastQuery)
	}
	// Yellow: kapalıyken uyarılı başarılı, açıkken düşer.
	envs = env("Ready", "Yellow", "Warning")
	if r = run(base + `}`); !r.Up || !strings.Contains(en(r), "health yellow (Warning), treated as a warning") {
		t.Fatalf("yellow: %+v %s", r, en(r))
	}
	if r = run(base + `,"yellow_down":true}`); r.Up || !strings.Contains(en(r), "health yellow (Warning), status Ready") {
		t.Fatalf("yellow_down: %+v %s", r, en(r))
	}
	// Grey güncellenirken başarılı.
	envs = env("Updating", "Grey", "")
	if r = run(base + `}`); !r.Up || !strings.Contains(en(r), "no health data (Grey), status Updating") {
		t.Fatalf("grey: %+v %s", r, en(r))
	}
	// Sonlandırılan: canlı olan esas alınır; yalnız sonlandırılan varsa düşer.
	envs = env("Terminated", "Grey", "") + env("Ready", "Green", "Ok")
	if r = run(base + `}`); !r.Up {
		t.Fatalf("canlı ortam seçilmeli: %+v", r)
	}
	envs = env("Terminating", "Grey", "")
	if r = run(base + `}`); r.Up || !strings.Contains(en(r), "was terminated (Terminating)") {
		t.Fatalf("terminated: %+v %s", r, en(r))
	}
	// Bulunamadı.
	envs = ""
	if r = run(base + `}`); r.Up || !strings.Contains(en(r), "not found in region eu-central-1") {
		t.Fatalf("yok: %+v %s", r, en(r))
	}
	// Yanlış bölge -> imza reddi.
	if r = run(strings.Replace(base, "eu-central-1", "us-east-1", 1) + `}`); r.Up || !strings.Contains(en(r), "credentials rejected (SignatureDoesNotMatch)") {
		t.Fatalf("imza: %+v %s", r, en(r))
	}
	errX := func(c string) string { return `<ErrorResponse><Error><Code>` + c + `</Code></Error></ErrorResponse>` }
	for _, tc := range []struct {
		code       int
		body, want string
	}{
		{403, errX("InvalidClientTokenId"), "credentials rejected (InvalidClientTokenId)"},
		{403, errX("AccessDenied"), "elasticbeanstalk:DescribeEnvironments"},
		{403, ``, "elasticbeanstalk:DescribeEnvironments"},
		{400, errX("Throttling"), "rate limit"},
		{302, ``, "redirect"},
		{500, errX("InternalFailure"), "does not look like"},
	} {
		code, body = tc.code, tc.body
		if r = run(base + `}`); r.Up || !strings.Contains(en(r), tc.want) {
			t.Fatalf("%d %s: %+v %s", tc.code, tc.body, r, en(r))
		}
	}
	code = 0
	for _, b := range []string{`<html></html>`, `{}`, `<DescribeEnvironmentsResponse/>`} {
		srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(b)) })
		if r = run(base + `}`); r.Up || !strings.Contains(en(r), "does not look like") {
			t.Fatalf("gövde %s: %+v %s", b, r, en(r))
		}
	}
}

func TestBeanstalkNormalize(t *testing.T) {
	ch := beanstalkChecker{}
	keys := `,"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"`
	for _, tc := range []struct{ in, env, app, region string }{
		{`{"environment":"Web-Prod","region":"EU-West-1"` + keys + `}`, "Web-Prod", "", "eu-west-1"},
		{`{"environment":"e-ABCDE12345","region":"eu-west-1"` + keys + `}`, "e-abcde12345", "", "eu-west-1"},
		{`{"environment":"https://eu-central-1.console.aws.amazon.com/elasticbeanstalk/home?region=eu-central-1#/environment/dashboard?environmentId=e-abcde12345"` + keys + `}`, "e-abcde12345", "", "eu-central-1"},
		{`{"environment":"https://console.aws.amazon.com/elasticbeanstalk/home?region=us-east-2#/environment/dashboard?applicationName=shop&environmentId=e-zz99yy88xx"` + keys + `}`, "e-zz99yy88xx", "shop", "us-east-2"},
		{`{"environment":"https://eu-central-1.console.aws.amazon.com/elasticbeanstalk/home#/environment/e-abcde12345/health","region":"eu-west-3"` + keys + `}`, "e-abcde12345", "", "eu-west-3"},
	} {
		out, err := ch.Normalize(json.RawMessage(tc.in))
		if err != nil {
			t.Fatalf("%s: %v", tc.in, err)
		}
		var c BeanstalkConfig
		json.Unmarshal(out, &c)
		if c.Environment != tc.env || c.Application != tc.app || c.Region != tc.region {
			t.Fatalf("%s: %+v", tc.in, c)
		}
		if g := ch.Target(out); g != tc.env+" ("+tc.region+")" {
			t.Fatalf("target %s", g)
		}
	}
	for _, in := range []string{
		`{"environment":"ab","region":"eu-west-1"` + keys + `}`,
		`{"environment":"-web","region":"eu-west-1"` + keys + `}`,
		`{"environment":"https://example.com/foo","region":"eu-west-1"` + keys + `}`,
		`{"environment":"web-prod","region":"avrupa"` + keys + `}`,
		`{"environment":"web-prod","region":"eu-west-1","access_key":"akia","secret_key":"s"}`,
		`{"environment":"web-prod","region":"eu-west-1","access_key":"AKIAIOSFODNN7EXAMPLE"}`,
		`{"environment":"web-prod","region":"eu-west-1"` + keys + `,"api_url":"ftp://x"}`,
		`{"environment":"web-prod","region":"eu-west-1"` + keys + `,"api_url":"https://x/yol"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(in)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", in)
		}
	}
}

// Uç süzgeci yok sayıp başka ortamı döndürürse ortam bulunamadı sayılır (SAĞLAM-77, moto).
func TestBeanstalkVerdictBaskaOrtam(t *testing.T) {
	c := BeanstalkConfig{Environment: "yok-env", Region: "us-east-1"}
	up, m := beanstalkVerdict([]ebEnv{{EnvironmentName: "env1", EnvironmentID: "e-abc1234567", Status: "Ready", Health: "Green"}}, c)
	if up || m != "Elastic Beanstalk: yok-env ortamı us-east-1 bölgesinde bulunamadı" {
		t.Fatalf("%v %s", up, m)
	}
	c.Environment = "e-abc1234567"
	if up, m = beanstalkVerdict([]ebEnv{{EnvironmentName: "env1", EnvironmentID: "e-abc1234567", Status: "Ready", Health: "Green"}}, c); !up {
		t.Fatalf("kimlik: %s", m)
	}
}
