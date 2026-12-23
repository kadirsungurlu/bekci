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

const elbTestARN = "arn:aws:elasticloadbalancing:eu-central-1:123456789012:targetgroup/web/0123456789abcdef"

func TestELBTargetsCheck(t *testing.T) {
	var members, body, query string
	code := 0
	h := func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		if r.Method != http.MethodGet || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/elasticloadbalancing/aws4_request") {
			w.WriteHeader(403)
			w.Write([]byte(`<ErrorResponse><Error><Type>Sender</Type><Code>InvalidClientTokenId</Code></Error></ErrorResponse>`))
			return
		}
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		w.Write([]byte(`<DescribeTargetHealthResponse xmlns="http://elasticloadbalancing.amazonaws.com/doc/2015-12-01/"><DescribeTargetHealthResult><TargetHealthDescriptions>` +
			members + `</TargetHealthDescriptions></DescribeTargetHealthResult></DescribeTargetHealthResponse>`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	ch := elbChecker{}
	run := func(extra string) Result {
		cfg := `{"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"` + extra + `}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }
	m := func(id, port, state, reason, desc string) string {
		s := `<member><Target><Id>` + id + `</Id>`
		if port != "" {
			s += `<Port>` + port + `</Port>`
		}
		s += `</Target><TargetHealth><State>` + state + `</State>`
		if reason != "" {
			s += `<Reason>` + reason + `</Reason><Description>` + desc + `</Description>`
		}
		return s + `</TargetHealth></member>`
	}
	tg := `,"target_group":"` + elbTestARN + `"`

	members = m("i-1", "80", "healthy", "", "") + m("i-2", "80", "healthy", "", "")
	r := run(tg)
	if !r.Up || r.Message != "ELB: web hedef grubunda 2/2 hedef sağlıklı" || !strings.Contains(query, "Action=DescribeTargetHealth") ||
		!strings.Contains(query, "TargetGroupArn=arn%3Aaws%3Aelasticloadbalancing") {
		t.Fatalf("ok: %+v %s", r, query)
	}
	if en(r) != "ELB: 2/2 targets healthy in target group web" {
		t.Fatalf("ok EN: %s", en(r))
	}

	members = m("i-1", "80", "healthy", "", "") + m("i-2", "80", "unhealthy", "Target.ResponseCodeMismatch", "Health checks failed with these codes: [502]")
	r = run(tg)
	if r.Up || r.Message != "ELB: web hedef grubunda 1 hedef sağlıksız: i-2:80 (Target.ResponseCodeMismatch Health checks failed with these codes: [502])" {
		t.Fatalf("unhealthy: %+v", r)
	}
	if en(r) != "ELB: 1 target(s) unhealthy in target group web: i-2:80 (Target.ResponseCodeMismatch Health checks failed with these codes: [502])" {
		t.Fatalf("unhealthy EN: %s", en(r))
	}
	if r = run(tg + `,"unhealthy_ok":true`); !r.Up || r.Message != "ELB: web hedef grubunda 1/2 hedef sağlıklı; sağlıksız 1, kaydolan 0, boşaltılan 0, kullanılmayan 0" {
		t.Fatalf("unhealthy_ok: %+v", r)
	}
	if en(r) != "ELB: 1/2 targets healthy in target group web; unhealthy 1, registering 0, draining 0, unused 0" {
		t.Fatalf("unhealthy_ok EN: %s", en(r))
	}
	if r = run(tg + `,"unhealthy_ok":true,"min_healthy":2`); r.Up || !strings.HasPrefix(r.Message, "ELB: web hedef grubunda 1/2 hedef sağlıklı (en az 2); sağlıksız: i-2:80") {
		t.Fatalf("min_healthy: %+v", r)
	}

	members = m("10.0.0.5", "443", "initial", "Elb.RegistrationInProgress", "Target registration is in progress")
	if r = run(tg); !r.Up || r.Message != "ELB: web hedef grubunda 1 hedef kaydoluyor, 0 sağlıklı" {
		t.Fatalf("initial: %+v", r)
	}
	members = m("i-1", "80", "unused", "Target.InvalidState", "Target is in the stopped state") + m("i-2", "80", "draining", "Target.DeregistrationInProgress", "x")
	if r = run(tg); r.Up || r.Message != "ELB: web hedef grubunda 0/2 hedef sağlıklı (en az 1); kullanılmayan 1, boşaltılan 1" {
		t.Fatalf("unused: %+v", r)
	}
	members = m("arn:aws:lambda:eu-central-1:123456789012:function:isle", "", "unavailable", "Target.HealthCheckDisabled", "Health checks are disabled")
	if r = run(tg); !r.Up || r.Message != "ELB: web hedef grubunda 1/1 hedef sağlıklı" {
		t.Fatalf("lambda: %+v", r)
	}
	members = ""
	if r = run(tg); r.Up || r.Message != "ELB: web hedef grubunda kayıtlı hedef yok" {
		t.Fatalf("empty: %+v", r)
	}
	if en(r) != "ELB: no targets registered in target group web" {
		t.Fatalf("empty EN: %s", en(r))
	}

	// Konsol adresi.
	console := `https://eu-central-1.console.aws.amazon.com/ec2/home?region=eu-central-1#TargetGroup:targetGroupArn=` + strings.ReplaceAll(elbTestARN, ":", "%3A")
	members = m("i-1", "80", "healthy", "", "")
	if r = run(`,"target_group":"` + console + `"`); !r.Up {
		t.Fatalf("console: %+v", r)
	}

	code, body = 400, `<ErrorResponse><Error><Type>Sender</Type><Code>TargetGroupNotFound</Code><Message>x</Message></Error></ErrorResponse>`
	if r = run(tg); r.Up || r.Message != "ELB: web hedef grubu eu-central-1 bölgesinde bulunamadı" {
		t.Fatalf("notfound: %+v", r)
	}
	code, body = 403, `<ErrorResponse><Error><Code>AccessDenied</Code></Error></ErrorResponse>`
	if r = run(tg); r.Up || !strings.Contains(r.Message, "elasticloadbalancing:DescribeTargetHealth") {
		t.Fatalf("denied: %+v", r)
	}
	code = 0

	for _, bad := range []string{
		`{"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"target_group":"web","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"target_group":"arn:aws:elasticloadbalancing:eu-central-1:123456789012:loadbalancer/app/x/0123456789abcdef","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"target_group":"` + elbTestARN + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x","min_healthy":-1}`,
		`{"target_group":"` + elbTestARN + `","access_key":"bad","secret_key":"x"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçersiz kabul edildi: %s", bad)
		}
	}
	n, _ := ch.Normalize(json.RawMessage(`{"target_group":"` + elbTestARN + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`))
	if got := ch.Target(n); got != "web (eu-central-1)" {
		t.Fatalf("target: %s", got)
	}
}
