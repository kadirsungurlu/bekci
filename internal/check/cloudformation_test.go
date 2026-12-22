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

func TestCloudFormationCheck(t *testing.T) {
	var stacks, body, lastQuery, lastTok string
	code := 0
	h := func(w http.ResponseWriter, r *http.Request) {
		lastQuery = r.URL.RawQuery
		auth := r.Header.Get("Authorization")
		lastTok = r.Header.Get("X-Amz-Security-Token")
		if r.Method != http.MethodGet || !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/") ||
			!strings.Contains(auth, "/eu-central-1/cloudformation/aws4_request") {
			w.WriteHeader(403)
			w.Write([]byte(`<ErrorResponse><Error><Type>Sender</Type><Code>SignatureDoesNotMatch</Code><Message>x</Message></Error></ErrorResponse>`))
			return
		}
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		w.Write([]byte(`<DescribeStacksResponse xmlns="http://cloudformation.amazonaws.com/doc/2010-05-15/"><DescribeStacksResult><Stacks>` +
			stacks + `</Stacks></DescribeStacksResult><ResponseMetadata><RequestId>1</RequestId></ResponseMetadata></DescribeStacksResponse>`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	stack := func(status, reason, drift string) string {
		return `<member><StackName>web-prod</StackName><StackId>arn:aws:cloudformation:eu-central-1:123456789012:stack/web-prod/1b2c3d4e-0000-1111-2222-333344445555</StackId><StackStatus>` +
			status + `</StackStatus><StackStatusReason>` + reason + `</StackStatusReason><DriftInformation><StackDriftStatus>` + drift +
			`</StackDriftStatus></DriftInformation></member>`
	}
	ch := cloudFormationChecker{}
	run := func(cfg string) Result {
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	base := `{"stack":"web-prod","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli/anahtar+x","api_url":"` + srv.URL + `"`
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	stacks = stack("UPDATE_COMPLETE", "", "IN_SYNC")
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "web-prod sağlıklı (UPDATE_COMPLETE)") || !strings.Contains(lastQuery, "Action=DescribeStacks") ||
		!strings.Contains(lastQuery, "StackName=web-prod") || !strings.Contains(lastQuery, "Version=2010-05-15") || lastTok != "" {
		t.Fatalf("ok: %+v %s", r, lastQuery)
	}
	if !strings.Contains(en(r), "web-prod is healthy (UPDATE_COMPLETE)") {
		t.Fatalf("ok EN: %s", en(r))
	}
	// Başarısız + oturum belirteci + ARN ile sorgu.
	stacks = stack("UPDATE_ROLLBACK_FAILED", "The following resource(s) failed to update: [Bucket].\nikinci", "")
	arn := "arn:aws:cloudformation:eu-central-1:123456789012:stack/web-prod/1b2c3d4e-0000-1111-2222-333344445555"
	r = run(strings.Replace(base, `"web-prod","region":"eu-central-1"`, `"`+arn+`","region":""`, 1) + `,"session_token":"FQoGZXIvYXdzE"}`)
	if r.Up || !strings.Contains(en(r), "web-prod failed (UPDATE_ROLLBACK_FAILED): The following resource(s) failed to update: [Bucket].") ||
		strings.Contains(r.Message, "ikinci") || lastTok != "FQoGZXIvYXdzE" || !strings.Contains(lastQuery, "StackName=arn%3Aaws%3Acloudformation") {
		t.Fatalf("failed: %+v %s %s", r, en(r), lastQuery)
	}
	// Oluşturma geri alındı.
	stacks = stack("ROLLBACK_COMPLETE", "Resource creation cancelled", "")
	if r = run(base + `}`); r.Up || !strings.Contains(en(r), "could not be created, rolled back (ROLLBACK_COMPLETE): Resource creation cancelled") {
		t.Fatalf("rollback: %+v %s", r, en(r))
	}
	// Güncelleme geri alındı: kapalıyken uyarı, açıkken düşer.
	stacks = stack("UPDATE_ROLLBACK_COMPLETE", "x", "DRIFTED")
	if r = run(base + `}`); !r.Up || !strings.Contains(en(r), "last update was rolled back, treated as a warning (UPDATE_ROLLBACK_COMPLETE)") {
		t.Fatalf("urb: %+v %s", r, en(r))
	}
	if r = run(base + `,"rollback_down":true}`); r.Up || !strings.Contains(en(r), "last update failed, rolled back (UPDATE_ROLLBACK_COMPLETE): x") {
		t.Fatalf("urb down: %+v %s", r, en(r))
	}
	// Süren işlem beklenir; sapma.
	stacks = stack("UPDATE_IN_PROGRESS", "User Initiated", "")
	if r = run(base + `,"rollback_down":true}`); !r.Up || !strings.Contains(en(r), "operation in progress (UPDATE_IN_PROGRESS)") {
		t.Fatalf("progress: %+v %s", r, en(r))
	}
	stacks = stack("CREATE_COMPLETE", "", "DRIFTED")
	if r = run(base + `}`); !r.Up || !strings.Contains(en(r), "is healthy (CREATE_COMPLETE), resources drifted from the template (DRIFTED)") {
		t.Fatalf("drift up: %+v %s", r, en(r))
	}
	if r = run(base + `,"drift_down":true}`); r.Up || !strings.Contains(en(r), "resources drifted from the template (DRIFTED), status CREATE_COMPLETE") {
		t.Fatalf("drift down: %+v %s", r, en(r))
	}
	stacks = stack("CREATE_FAILED", "", "")
	if r = run(base + `}`); r.Up || !strings.Contains(en(r), "web-prod failed (CREATE_FAILED)") {
		t.Fatalf("noreason: %+v %s", r, en(r))
	}
	stacks = stack("DELETE_COMPLETE", "", "")
	if r = run(base + `}`); r.Up || !strings.Contains(en(r), "stack web-prod was deleted") {
		t.Fatalf("deleted: %+v %s", r, en(r))
	}
	// Hatalar.
	for _, tc := range []struct {
		code       int
		body, want string
	}{
		{400, `<ErrorResponse><Error><Type>Sender</Type><Code>ValidationError</Code><Message>Stack with id web-prod does not exist</Message></Error></ErrorResponse>`, "stack web-prod not found in region eu-central-1"},
		{403, `<ErrorResponse><Error><Code>AccessDenied</Code><Message>x</Message></Error></ErrorResponse>`, "cloudformation:DescribeStacks permission"},
		{400, `<ErrorResponse><Error><Code>Throttling</Code><Message>Rate exceeded</Message></Error></ErrorResponse>`, "rate limit exceeded"},
		{302, ``, "returned a redirect (HTTP 302)"},
		{500, `<html>x</html>`, "does not look like the CloudFormation API (HTTP 500)"},
	} {
		code, body = tc.code, tc.body
		if r = run(base + `}`); r.Up || !strings.Contains(en(r), tc.want) {
			t.Fatalf("hata %d: %+v %s", tc.code, r, en(r))
		}
	}
	code = 0
	stacks = stack("CREATE_COMPLETE", "", "")
	if r = run(strings.Replace(base, "AKIAIOSFODNN7EXAMPLE", "AKIAIOSFODNN7EXAMPLF", 1) + `}`); r.Up || !strings.Contains(en(r), "credentials rejected (SignatureDoesNotMatch)") {
		t.Fatalf("imza: %+v %s", r, en(r))
	}
}

func TestCloudFormationNormalize(t *testing.T) {
	ch := cloudFormationChecker{}
	keys := `,"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"}`
	var c CloudFormationConfig
	n, err := ch.Normalize(json.RawMessage(`{"stack":"https://eu-west-1.console.aws.amazon.com/cloudformation/home?region=eu-west-1#/stacks/stackinfo?filteringText=&stackId=arn%3Aaws%3Acloudformation%3Aeu-west-1%3A123456789012%3Astack%2Fapi%2F1b2c3d4e-0000-1111-2222-333344445555"` + keys))
	if err != nil {
		t.Fatal(err)
	}
	json.Unmarshal(n, &c)
	if c.Region != "eu-west-1" || !strings.HasSuffix(c.Stack, ":stack/api/1b2c3d4e-0000-1111-2222-333344445555") || ch.Target(n) != "api (eu-west-1)" {
		t.Fatalf("adres: %+v %s", c, ch.Target(n))
	}
	n, err = ch.Normalize(json.RawMessage(`{"stack":"arn:aws:cloudformation:us-east-2:123456789012:stack/x/1b2c3d4e-0000-1111-2222-333344445555"` + keys))
	json.Unmarshal(n, &c)
	if err != nil || c.Region != "us-east-2" {
		t.Fatalf("arn: %v %+v", err, c)
	}
	for _, bad := range []string{
		`{"stack":"1abc","region":"eu-central-1"` + keys,
		`{"stack":"web_prod","region":"eu-central-1"` + keys,
		`{"stack":"web-prod","region":"europe"` + keys,
		`{"stack":"https://console.aws.amazon.com/cloudformation/home#/stacks","region":"eu-central-1"` + keys,
		`{"stack":"web-prod","region":"eu-central-1","access_key":"x","secret_key":"s"}`,
		`{"stack":"web-prod","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":""}`,
		`{"stack":"web-prod","region":"eu-central-1","api_url":"https://x/yol"` + keys,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçmeliydi değil: %s", bad)
		}
	}
	if cfnEndpoint("cn-north-1") != "https://cloudformation.cn-north-1.amazonaws.com.cn" {
		t.Fatal("cn")
	}
}
