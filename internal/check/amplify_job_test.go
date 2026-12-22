package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

// AWS SigV4 test takımı: get-vanilla-query-order-key-case (sıralı sorgu) ve
// get-vanilla (S3 dışı yol kodlaması) bilinen imzaları.
func TestAWSSignV4Vectors(t *testing.T) {
	now := time.Date(2015, 8, 30, 12, 36, 0, 0, time.UTC)
	for _, tc := range []struct{ url, sig string }{
		{"https://example.amazonaws.com/", "5fa00fa31553b73ebf1942676e86291e8372ff2a2260956d9b8aae1d763fbf31"},
		{"https://example.amazonaws.com/?Param2=value2&Param1=value1", "b97d918cfa904a5beff61c982a1b6f458b799221646efd99d3219ec94cdf2500"},
	} {
		req, _ := http.NewRequest(http.MethodGet, tc.url, nil)
		awsSignV4(req, nil, "us-east-1", "service", "AKIDEXAMPLE", "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY", "", now)
		want := "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20150830/us-east-1/service/aws4_request, SignedHeaders=host;x-amz-date, Signature=" + tc.sig
		if got := req.Header.Get("Authorization"); got != want {
			t.Fatalf("%s:\n%s\n%s", tc.url, got, want)
		}
	}
	if got := awsURIEncode("/apps/d1/branches/feature%2Fx/jobs", false); got != "/apps/d1/branches/feature%252Fx/jobs" {
		t.Fatalf("yol: %s", got)
	}
}

func TestAmplifyJobCheck(t *testing.T) {
	var list, body, lastPath, lastAuth, lastTok string
	code := 0
	errType := ""
	h := func(w http.ResponseWriter, r *http.Request) {
		lastPath = r.URL.EscapedPath() + "?" + r.URL.RawQuery
		lastAuth = r.Header.Get("Authorization")
		lastTok = r.Header.Get("X-Amz-Security-Token")
		if r.Method != http.MethodGet || !strings.HasPrefix(lastAuth, "AWS4-HMAC-SHA256 Credential=AKIAIOSFODNN7EXAMPLE/") ||
			!strings.Contains(lastAuth, "/eu-central-1/amplify/aws4_request") {
			w.Header().Set("X-Amzn-Errortype", "InvalidSignatureException:http://internal.amazon.com/coral/com.amazon.coral.service/")
			w.WriteHeader(403)
			w.Write([]byte(`{"message":"x"}`))
			return
		}
		if errType != "" {
			w.Header().Set("X-Amzn-Errortype", errType)
		}
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		w.Write([]byte(`{"jobSummaries":[` + list + `]}`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	now := time.Now()
	job := func(id, st, msg string, ago time.Duration) string {
		ts := float64(now.Add(-ago).UnixMilli()) / 1000
		end := fmt.Sprintf(`,"endTime":%.3f`, ts+30)
		if st == "RUNNING" || st == "PENDING" {
			end = ""
		}
		m, _ := json.Marshal(msg)
		return fmt.Sprintf(`{"jobId":"%s","status":"%s","startTime":%.3f%s,"commitMessage":%s,"jobType":"WEB_HOOK"}`, id, st, ts, end, m)
	}
	ch := amplifyJobChecker{}
	run := func(cfg string) Result {
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	base := `{"app":"d1a2b3c4d5","branch":"main","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli/anahtar+x","api_url":"` + srv.URL + `"`
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	// Süren geçilir, SUCCEED başarılı; yol ve sorgu, imza başlıkları.
	list = job("12", "RUNNING", "", time.Minute) + "," + job("11", "SUCCEED", "Fix", time.Hour)
	r := run(base + `}`)
	if !r.Up || !strings.Contains(r.Message, "#11 başarılı") || lastPath != "/apps/d1a2b3c4d5/branches/main/jobs?maxResults=20" ||
		!strings.Contains(lastAuth, "SignedHeaders=host;x-amz-date,") || lastTok != "" {
		t.Fatalf("succeed: %+v %s %s", r, lastPath, lastAuth)
	}
	if !strings.Contains(en(r), "job #11 succeeded") {
		t.Fatalf("succeed EN: %s", en(r))
	}
	// Ters sıra gelse de en yeni esas alınır; FAILED + commit ilk satırı; oturum belirteci imzada.
	list = job("10", "SUCCEED", "", 2*time.Hour) + "," + job("13", "FAILED", "Kır\nayrıntı", time.Minute)
	r = run(base + `,"session_token":"FQoGZXIvYXdzE"}`)
	if r.Up || !strings.Contains(r.Message, "#13 başarısız") || !strings.Contains(r.Message, ": Kır") || strings.Contains(r.Message, "ayrıntı") ||
		!strings.Contains(en(r), "job #13 failed") || lastTok != "FQoGZXIvYXdzE" || !strings.Contains(lastAuth, "x-amz-security-token") {
		t.Fatalf("failed: %+v %s %s", r, en(r), lastAuth)
	}
	// İletisiz FAILED.
	list = job("14", "FAILED", "", time.Minute)
	if r = run(base + `}`); r.Up || strings.HasSuffix(r.Message, ": ") || !strings.Contains(en(r), "job #14 failed") {
		t.Fatalf("failed iletisiz: %+v", r)
	}
	// Dal adında /.
	list = job("1", "SUCCEED", "", time.Minute)
	if r = run(strings.Replace(base, `"main"`, `"feature/x"`, 1) + `}`); !r.Up || lastPath != "/apps/d1a2b3c4d5/branches/feature%2Fx/jobs?maxResults=20" {
		t.Fatalf("dal: %+v %s", r, lastPath)
	}
	// CANCELLED kapalıyken geçilir, açıkken düşer.
	list = job("16", "CANCELLED", "", time.Minute) + "," + job("15", "SUCCEED", "", time.Hour)
	if r = run(base + `}`); !r.Up || !strings.Contains(r.Message, "#15") {
		t.Fatalf("cancelled geçilmeli: %+v", r)
	}
	if r = run(base + `,"cancelled_down":true}`); r.Up || !strings.Contains(en(r), "job #16 was cancelled") {
		t.Fatalf("cancelled_down: %+v %s", r, en(r))
	}
	// Bayat.
	list = job("17", "SUCCEED", "", 3*time.Hour)
	if r = run(base + `,"max_age_h":1}`); r.Up || !strings.Contains(en(r), "at most 1 h") {
		t.Fatalf("bayat: %+v %s", r, en(r))
	}
	// Biten yok / boş.
	for _, l := range []string{job("18", "PENDING", "", time.Minute), ""} {
		list = l
		if r = run(base + `}`); r.Up || !strings.Contains(en(r), "no finished job") {
			t.Fatalf("biten yok %q: %+v", l, r)
		}
	}
	// Yanlış bölge -> imza reddi.
	if r = run(strings.Replace(base, "eu-central-1", "us-east-1", 1) + `}`); r.Up || !strings.Contains(en(r), "InvalidSignatureException") {
		t.Fatalf("imza: %+v %s", r, en(r))
	}
	// HTTP ve gövde hataları.
	for _, tc := range []struct {
		code      int
		typ, body string
		want      string
	}{
		{404, "NotFoundException:x", `{"message":"x"}`, "not found in region"},
		{404, "", `{}`, "not found in region"},
		{403, "AccessDeniedException", `{}`, "amplify:ListJobs"},
		{401, "UnauthorizedException", `{}`, "credentials rejected (UnauthorizedException)"},
		{429, "LimitExceededException", `{}`, "rate limit"},
		{302, "", ` `, "redirect"},
		{500, "", `{"jobSummaries":[]}`, "does not look like"},
	} {
		code, errType, body = tc.code, tc.typ, tc.body
		if r = run(base + `}`); r.Up || !strings.Contains(en(r), tc.want) {
			t.Fatalf("%d %s: %+v %s", tc.code, tc.typ, r, en(r))
		}
	}
	code, errType = 0, ""
	for _, b := range []string{`<html></html>`, `{}`} {
		srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(b)) })
		if r = run(base + `}`); r.Up || !strings.Contains(en(r), "does not look like") {
			t.Fatalf("gövde %s: %+v %s", b, r, en(r))
		}
	}
}

func TestAmplifyJobNormalize(t *testing.T) {
	ch := amplifyJobChecker{}
	keys := `,"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"s"`
	for _, tc := range []struct{ in, app, branch, region string }{
		{`{"app":"D1A2B3","branch":"main","region":"EU-West-1"` + keys + `}`, "d1a2b3", "main", "eu-west-1"},
		{`{"app":"https://eu-central-1.console.aws.amazon.com/amplify/apps/d1a2b3c4/branches/dev/deployments"` + keys + `}`, "d1a2b3c4", "dev", "eu-central-1"},
		{`{"app":"https://console.aws.amazon.com/amplify/home?region=us-east-2#/d9x8y7/prod"` + keys + `}`, "d9x8y7", "prod", "us-east-2"},
		{`{"app":"https://eu-central-1.console.aws.amazon.com/amplify/apps/d1a2b3c4/branches/feature%2Fx/deployments","region":"eu-west-3"` + keys + `}`, "d1a2b3c4", "feature/x", "eu-west-3"},
		{`{"app":"https://eu-central-1.console.aws.amazon.com/amplify/apps/d1a2b3c4/overview","branch":"main"` + keys + `}`, "d1a2b3c4", "main", "eu-central-1"},
	} {
		out, err := ch.Normalize(json.RawMessage(tc.in))
		if err != nil {
			t.Fatalf("%s: %v", tc.in, err)
		}
		var c AmplifyJobConfig
		json.Unmarshal(out, &c)
		if c.App != tc.app || c.Branch != tc.branch || c.Region != tc.region {
			t.Fatalf("%s: %+v", tc.in, c)
		}
		if g := ch.Target(out); g != tc.app+"/"+tc.branch+" ("+tc.region+")" {
			t.Fatalf("target %s", g)
		}
	}
	for _, in := range []string{
		`{"app":"x1","branch":"main","region":"eu-west-1"` + keys + `}`,
		`{"app":"https://example.com/foo","branch":"main","region":"eu-west-1"` + keys + `}`,
		`{"app":"d1a2b3","region":"eu-west-1"` + keys + `}`,
		`{"app":"d1a2b3","branch":"a b","region":"eu-west-1"` + keys + `}`,
		`{"app":"d1a2b3","branch":"main","region":"avrupa"` + keys + `}`,
		`{"app":"d1a2b3","branch":"main","region":"eu-west-1","access_key":"akia","secret_key":"s"}`,
		`{"app":"d1a2b3","branch":"main","region":"eu-west-1","access_key":"AKIAIOSFODNN7EXAMPLE"}`,
		`{"app":"d1a2b3","branch":"main","region":"eu-west-1"` + keys + `,"max_age_h":-1}`,
		`{"app":"d1a2b3","branch":"main","region":"eu-west-1"` + keys + `,"api_url":"ftp://x"}`,
		`{"app":"d1a2b3","branch":"main","region":"eu-west-1"` + keys + `,"api_url":"https://x/yol"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(in)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", in)
		}
	}
}
