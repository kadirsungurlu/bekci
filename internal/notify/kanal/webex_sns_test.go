package kanal

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestWebex(t *testing.T) {
	c, srv := newCapture(t)
	old := webexAPI
	webexAPI = srv.URL + "/v1/messages"
	defer func() { webexAPI = old }()

	cfg := map[string]any{"bot_token": "Bearer tok123", "room_id": "Y2lzY29zcGFyazovL3VzL1JPT00v"}
	if err := send(t, "webex", cfg, downEvent); err != nil {
		t.Fatal(err)
	}
	if c.headers.Get("Authorization") != "Bearer tok123" {
		t.Errorf("yetki başlığı yanlış: %q", c.headers.Get("Authorization"))
	}
	var body map[string]any
	json.Unmarshal([]byte(c.body), &body)
	md, _ := body["markdown"].(string)
	if body["roomId"] != "Y2lzY29zcGFyazovL3VzL1JPT00v" || !strings.HasPrefix(md, "**") {
		t.Errorf("gövde yanlış: %v", body)
	}
	for _, bad := range []string{`{"bot_token":"","room_id":"r"}`, `{"bot_token":"t","room_id":""}`, `{"bot_token":"t","room_id":"a/b"}`} {
		p, _ := Get("webex")
		if _, err := p.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("%s reddedilmeliydi", bad)
		}
	}
}

// AWS belgesindeki SigV4 örneği (IAM ListUsers, 2015-08-30).
func TestSigV4Vector(t *testing.T) {
	h := map[string]string{
		"content-type": "application/x-www-form-urlencoded; charset=utf-8",
		"host":         "iam.amazonaws.com",
		"x-amz-date":   "20150830T123600Z",
	}
	got := sigV4("GET", "iam.amazonaws.com", "/", "Action=ListUsers&Version=2010-05-08", h, nil,
		"us-east-1", "iam", "AKIDEXAMPLE", "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY", "20150830T123600Z")
	want := "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20150830/us-east-1/iam/aws4_request, SignedHeaders=content-type;host;x-amz-date, Signature=5d672d79c15b13162d9279b0855cfba6789a8edb4c82c400e06b5924a6f2b5d7"
	if got != want {
		t.Errorf("imza yanlış:\n%s\n%s", got, want)
	}
}

func TestSNS(t *testing.T) {
	c, srv := newCapture(t)
	oldE, oldN := snsEndpoint, snsNow
	var region string
	snsEndpoint = func(r string) string { region = r; return srv.URL + "/" }
	snsNow = func() time.Time { return time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC) }
	defer func() { snsEndpoint, snsNow = oldE, oldN }()

	cfg := map[string]any{"topic_arn": "arn:aws:sns:eu-central-1:123456789012:bekci", "access_key": "AKIA1", "secret_key": "s3cr3t"}
	if err := send(t, "sns", cfg, downEvent); err != nil {
		t.Fatal(err)
	}
	if region != "eu-central-1" {
		t.Errorf("bölge ARN'den alınmadı: %q", region)
	}
	auth := c.headers.Get("Authorization")
	if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=AKIA1/20261217/eu-central-1/sns/aws4_request, SignedHeaders=content-type;host;x-amz-date, Signature=") {
		t.Errorf("yetki başlığı yanlış: %s", auth)
	}
	if c.headers.Get("X-Amz-Date") != "20261217T100000Z" {
		t.Errorf("tarih başlığı yanlış")
	}
	f, _ := url.ParseQuery(c.body)
	if f.Get("Action") != "Publish" || f.Get("TopicArn") != "arn:aws:sns:eu-central-1:123456789012:bekci" || f.Get("Message") == "" {
		t.Errorf("form yanlış: %v", f)
	}
	if s := f.Get("Subject"); s == "" || len(s) > 100 || strings.ContainsAny(s, "\n") {
		t.Errorf("konu yanlış: %q", s)
	}
	for _, r := range f.Get("Subject") {
		if r < 0x20 || r >= 0x7f {
			t.Errorf("konuda ASCII dışı: %q", f.Get("Subject"))
		}
	}

	p, _ := Get("sns")
	for _, bad := range []string{
		`{"topic_arn":"","access_key":"a","secret_key":"b"}`,
		`{"topic_arn":"arn:aws:sqs:eu-central-1:123456789012:x","access_key":"a","secret_key":"b"}`,
		`{"topic_arn":"arn:aws:sns:eu-central-1:123456789012:x","access_key":"","secret_key":"b"}`,
		`{"topic_arn":"arn:aws:sns:eu-central-1:123456789012:x","region":"evil.com/","access_key":"a","secret_key":"b"}`,
	} {
		if _, err := p.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("%s reddedilmeliydi", bad)
		}
	}
	if s := snsSubject("Çalışmıyor: İzmir şubesi\nyeni"); s != "Calismiyor: Izmir subesi yeni" {
		t.Errorf("konu sadeleştirme: %q", s)
	}
}
