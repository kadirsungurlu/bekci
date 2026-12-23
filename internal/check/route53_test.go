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

const r53TestID = "abcdef12-3456-7890-abcd-ef1234567890"

func TestRoute53HealthCheck(t *testing.T) {
	var obs, body, path string
	code := 0
	h := func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		if r.Method != http.MethodGet || !strings.Contains(r.Header.Get("Authorization"), "/us-east-1/route53/aws4_request") {
			w.WriteHeader(403)
			w.Write([]byte(`<ErrorResponse><Error><Type>Sender</Type><Code>InvalidClientTokenId</Code></Error></ErrorResponse>`))
			return
		}
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		w.Write([]byte(`<?xml version="1.0"?><GetHealthCheckStatusResponse xmlns="https://route53.amazonaws.com/doc/2013-04-01/"><HealthCheckObservations>` +
			obs + `</HealthCheckObservations></GetHealthCheckStatusResponse>`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	ch := r53Checker{}
	run := func(extra string) Result {
		cfg := `{"health_check":"` + r53TestID + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"` + extra + `}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }
	o := func(region, status string) string {
		return `<HealthCheckObservation><Region>` + region + `</Region><IPAddress>1.2.3.4</IPAddress><StatusReport><Status>` + status + `</Status><CheckedTime>2026-12-23T04:00:00Z</CheckedTime></StatusReport></HealthCheckObservation>`
	}
	ok := "Success: HTTP Status Code 200, OK"
	fail := "Failure: Connection timed out. The endpoint or the internet connection is down."

	obs = o("us-east-1", ok) + o("eu-west-1", ok) + o("ap-southeast-1", ok)
	r := run("")
	if !r.Up || !strings.Contains(r.Message, "3 denetleyicinin tümü başarılı") || path != "/2013-04-01/healthcheck/"+r53TestID+"/status" {
		t.Fatalf("tümü başarılı: %+v %s", r, path)
	}
	if e := en(r); !strings.Contains(e, "all 3 checkers") {
		t.Fatalf("en: %s", e)
	}

	obs = o("us-east-1", ok) + o("eu-west-1", fail) + o("ap-southeast-1", ok)
	r = run("")
	if !r.Up || !strings.Contains(r.Message, "1/3") || !strings.Contains(r.Message, "eu-west-1: Connection timed out") {
		t.Fatalf("sınır altı: %+v", r)
	}
	r = run(`,"fail_pct":20,"name":"web"`)
	if r.Up || !strings.Contains(r.Message, "web sağlık denetiminde 1/3 denetleyici başarısız (eu-west-1") {
		t.Fatalf("oran 20: %+v", r)
	}
	if e := en(r); !strings.Contains(e, "1/3 checkers failing") {
		t.Fatalf("en: %s", e)
	}

	obs = o("us-east-1", fail) + o("eu-west-1", fail) + o("ap-southeast-1", ok)
	if r = run(""); r.Up {
		t.Fatalf("çoğunluk başarısız: %+v", r)
	}

	obs = ""
	if r = run(""); r.Up || !strings.Contains(r.Message, "gözlemi yok") {
		t.Fatalf("gözlem yok: %+v", r)
	}

	code, body = 404, `<ErrorResponse><Error><Type>Sender</Type><Code>NoSuchHealthCheck</Code><Message>x</Message></Error></ErrorResponse>`
	if r = run(""); r.Up || !strings.Contains(r.Message, "bulunamadı") {
		t.Fatalf("yok: %+v", r)
	}
	code, body = 400, `<ErrorResponse><Error><Code>InvalidInput</Code></Error></ErrorResponse>`
	if r = run(""); r.Up || !strings.Contains(r.Message, "hesaplanan") {
		t.Fatalf("hesaplanan: %+v", r)
	}
	code, body = 403, `<ErrorResponse><Error><Code>AccessDenied</Code></Error></ErrorResponse>`
	if r = run(""); r.Up || !strings.Contains(r.Message, "route53:GetHealthCheckStatus") {
		t.Fatalf("izin: %+v", r)
	}
	code, body = 302, ``
	if r = run(""); r.Up || !strings.Contains(r.Message, "yönlendirme") {
		t.Fatalf("yönlendirme: %+v", r)
	}
	code, body = 200, `<html>`
	if r = run(""); r.Up || !strings.Contains(r.Message, "gibi görünmüyor") {
		t.Fatalf("html: %+v", r)
	}
}

func TestRoute53HealthNormalize(t *testing.T) {
	ch := r53Checker{}
	base := `"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli"`
	for _, ref := range []string{
		strings.ToUpper(r53TestID),
		"https://us-east-1.console.aws.amazon.com/route53/healthchecks/home#/details/" + r53TestID,
		"https://console.aws.amazon.com/route53/healthchecks/home?region=us-east-1#/details/" + r53TestID,
	} {
		n, err := ch.Normalize(json.RawMessage(`{"health_check":"` + ref + `",` + base + `}`))
		if err != nil {
			t.Fatalf("%s: %v", ref, err)
		}
		var c Route53HealthConfig
		json.Unmarshal(n, &c)
		if c.HealthCheck != r53TestID {
			t.Fatalf("%s -> %s", ref, c.HealthCheck)
		}
		if ch.Target(n) != "Route 53 "+r53TestID {
			t.Fatalf("hedef %s", ch.Target(n))
		}
	}
	for _, bad := range []string{
		`{"health_check":"",` + base + `}`,
		`{"health_check":"web",` + base + `}`,
		`{"health_check":"https://evil.example.com/` + r53TestID + `",` + base + `}`,
		`{"health_check":"` + r53TestID + `","access_key":"x","secret_key":"gizli"}`,
		`{"health_check":"` + r53TestID + `",` + base + `,"fail_pct":100}`,
		`{"health_check":"` + r53TestID + `",` + base + `,"api_url":"https://x/yol"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edildi: %s", bad)
		}
	}
}
