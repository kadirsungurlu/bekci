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

func TestSESCheck(t *testing.T) {
	var body, path string
	code := 0
	errType := ""
	h := func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if r.Method != http.MethodGet || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/ses/aws4_request") {
			w.WriteHeader(400)
			return
		}
		if errType != "" {
			w.Header().Set("X-Amzn-Errortype", errType)
		}
		if code != 0 {
			w.WriteHeader(code)
		}
		w.Write([]byte(body))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	ch := sesChecker{}
	run := func(extra string) Result {
		cfg := `{"region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"` + extra + `}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }
	acct := func(sending bool, st string, prod bool, sent, max string) string {
		s := "false"
		if sending {
			s = "true"
		}
		p := "false"
		if prod {
			p = "true"
		}
		return `{"SendingEnabled":` + s + `,"EnforcementStatus":"` + st + `","ProductionAccessEnabled":` + p + `,"SendQuota":{"Max24HourSend":` + max + `,"MaxSendRate":14.0,"SentLast24Hours":` + sent + `}}`
	}

	body = acct(true, "HEALTHY", true, "12.0", "50000.0")
	r := run("")
	if !r.Up || r.Message != "SES: eu-central-1 bölgesinde gönderim açık, son 24 saatte 12 / 50000 ileti" || path != "/v2/email/account" {
		t.Fatalf("sağlıklı: %+v %s", r, path)
	}
	if e := en(r); e != "SES: sending is enabled in region eu-central-1, 12 / 50000 messages in the last 24 hours" {
		t.Fatalf("en: %s", e)
	}
	body = acct(true, "PROBATION", false, "3", "200")
	if r = run(""); r.Up || !strings.Contains(r.Message, "gözetimde (PROBATION)") {
		t.Fatalf("gözetim: %+v", r)
	}
	if e := en(r); !strings.Contains(e, "on probation") {
		t.Fatalf("en: %s", e)
	}
	if r = run(`,"probation_ok":true`); !r.Up || !strings.HasSuffix(r.Message, "; hesap gözetimde (PROBATION), korumalı alanda (sandbox)") {
		t.Fatalf("gözetim seçimli: %+v", r)
	}
	if e := en(r); !strings.HasSuffix(e, "; the account is on probation (PROBATION), in the sandbox") {
		t.Fatalf("en: %s", e)
	}
	body = acct(false, "SHUTDOWN", true, "0", "50000")
	if r = run(""); r.Up || r.Message != "SES: eu-central-1 bölgesinde gönderim duraklatılmış (yaptırım durumu SHUTDOWN)" {
		t.Fatalf("duraklatılmış: %+v", r)
	}
	if e := en(r); e != "SES: sending is paused in region eu-central-1 (enforcement status SHUTDOWN)" {
		t.Fatalf("en: %s", e)
	}
	body = acct(false, "HEALTHY", true, "0", "50000")
	if r = run(""); r.Up || r.Message != "SES: eu-central-1 bölgesinde gönderim duraklatılmış" {
		t.Fatalf("elle duraklatılmış: %+v", r)
	}
	body = acct(true, "SHUTDOWN", true, "0", "50000")
	if r = run(""); r.Up || !strings.Contains(r.Message, "SHUTDOWN") {
		t.Fatalf("kapatılmış: %+v", r)
	}
	body = acct(true, "HEALTHY", true, "191", "200")
	if r = run(""); r.Up || r.Message != "SES: eu-central-1 bölgesinde günlük kotanın %95 kadarı kullanıldı (191 / 200 ileti)" {
		t.Fatalf("kota: %+v", r)
	}
	if e := en(r); e != "SES: in region eu-central-1, 95% of the daily quota is used (191 / 200 messages)" {
		t.Fatalf("en: %s", e)
	}
	if r = run(`,"quota_pct":99`); !r.Up {
		t.Fatalf("kota 99: %+v", r)
	}
	body = `{"SendingEnabled":true,"EnforcementStatus":"HEALTHY","ProductionAccessEnabled":true}`
	if r = run(""); !r.Up || r.Message != "SES: eu-central-1 bölgesinde gönderim açık" {
		t.Fatalf("kota yok: %+v", r)
	}
	code, errType, body = 403, "AccessDeniedException:http://internal.amazon.com/", `{"message":"no"}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "ses:GetAccount") {
		t.Fatalf("erişim: %+v", r)
	}
	errType = "UnrecognizedClientException"
	if r = run(""); r.Up || !strings.Contains(r.Message, "kimlik bilgisi reddedildi (UnrecognizedClientException)") {
		t.Fatalf("kimlik: %+v", r)
	}
	code, errType, body = 429, "", ""
	if r = run(""); r.Up || !strings.Contains(r.Message, "istek sınırı") {
		t.Fatalf("sınır: %+v", r)
	}
	code, body = 0, "<html>merhaba</html>"
	if r = run(""); r.Up || !strings.Contains(r.Message, "SES API'si gibi görünmüyor") {
		t.Fatalf("html: %+v", r)
	}
	if got := ch.Target(json.RawMessage(`{"region":"eu-central-1"}`)); got != "SES eu-central-1" {
		t.Fatalf("target: %s", got)
	}
}

func TestSESNormalize(t *testing.T) {
	ch := sesChecker{}
	bad := []string{
		`{"region":"avrupa","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"region":"eu-central-1","access_key":"kisa","secret_key":"x"}`,
		`{"region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":""}`,
		`{"region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x","quota_pct":101}`,
		`{"region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x","api_url":"https://h/yol"}`,
	}
	for _, b := range bad {
		if _, err := ch.Normalize(json.RawMessage(b)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", b)
		}
	}
	n, err := ch.Normalize(json.RawMessage(`{"region":" EU-WEST-1 ","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x","api_url":"https://vpce.example/"}`))
	if err != nil || !strings.Contains(string(n), `"region":"eu-west-1"`) || !strings.Contains(string(n), `"api_url":"https://vpce.example"`) {
		t.Fatalf("normalize: %s %v", n, err)
	}
}
