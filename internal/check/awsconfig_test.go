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

func TestAWSConfigCheck(t *testing.T) {
	var pages []string
	var bodies []string
	code, errBody := 0, ""
	h := func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-amz-json-1.1" || r.Header.Get("X-Amz-Target") != "StarlingDoveService.DescribeComplianceByConfigRule" || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/config/aws4_request") {
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"UnrecognizedClientException"}`))
			return
		}
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(errBody))
			return
		}
		i := 0
		if strings.Contains(string(b), `"NextToken":"t1"`) {
			i = 1
		}
		w.Write([]byte(pages[i]))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	ch := awsConfigChecker{}
	run := func(extra string) Result {
		bodies = nil
		cfg := `{"region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"` + extra + `}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize: %v", err)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }
	rule := func(n, typ string, cnt int, capx bool) string {
		cc := ""
		if cnt > 0 {
			cc = `,"ComplianceContributorCount":{"CappedCount":` + itoa(cnt) + `,"CapExceeded":` + map[bool]string{true: "true", false: "false"}[capx] + `}`
		}
		return `{"ConfigRuleName":"` + n + `","Compliance":{"ComplianceType":"` + typ + `"` + cc + `}}`
	}

	// Tümü, iki sayfa.
	pages = []string{
		`{"ComplianceByConfigRules":[` + rule("s3-public", "COMPLIANT", 0, false) + `],"NextToken":"t1"}`,
		`{"ComplianceByConfigRules":[` + rule("ebs-encrypted", "COMPLIANT", 0, false) + `,` + rule("na-rule", "NOT_APPLICABLE", 0, false) + `]}`,
	}
	r := run("")
	if !r.Up || r.Message != "AWS Config: 3 kuralın tümü uyumlu" || len(bodies) != 2 {
		t.Fatalf("tümü: %+v %v", r, bodies)
	}
	if e := en(r); e != "AWS Config: all 3 rules compliant" {
		t.Fatalf("en: %s", e)
	}
	// Uyumsuz kural düşürür, kaynak sayısı iletide.
	pages = []string{`{"ComplianceByConfigRules":[` + rule("s3-public", "NON_COMPLIANT", 100, true) + `,` + rule("ebs-encrypted", "COMPLIANT", 0, false) + `,` + rule("iam-mfa", "INSUFFICIENT_DATA", 0, false) + `]}`}
	if r = run(""); r.Up || !strings.Contains(r.Message, "1/3 kural uyumsuz: s3-public (100+)") {
		t.Fatalf("uyumsuz: %+v", r)
	}
	if e := en(r); !strings.Contains(e, "1/3 rules non-compliant: s3-public (100+)") {
		t.Fatalf("en: %s", e)
	}
	// Sınır içinde başarılı; veri yetersiz notu.
	if r = run(`,"max_noncompliant":1`); !r.Up || !strings.Contains(r.Message, "(sınır 1): s3-public (100+); veri yetersiz: iam-mfa") {
		t.Fatalf("sınır: %+v", r)
	}
	// insufficient_down veri yetersizi uyumsuz sayar.
	if r = run(`,"max_noncompliant":1,"insufficient_down":true`); r.Up || !strings.Contains(r.Message, "2/3 kural uyumsuz") {
		t.Fatalf("insufficient_down: %+v", r)
	}
	// Önek süzgeci tümünü çeker, yereldeki süzer.
	if r = run(`,"rules":"ebs-*"`); !r.Up || r.Message != "AWS Config: ebs-encrypted kuralı uyumlu" || strings.Contains(bodies[0], "ConfigRuleNames") {
		t.Fatalf("önek: %+v %v", r, bodies)
	}
	if e := en(r); e != "AWS Config: rule ebs-encrypted compliant" {
		t.Fatalf("en: %s", e)
	}
	if r = run(`,"rules":"yok-*"`); r.Up || !strings.Contains(r.Message, "süzgece uyan kural yok") {
		t.Fatalf("önek boş: %+v", r)
	}
	// Adlı kural istekte gider; yanıtta yoksa düşer.
	if r = run(`,"rules":"ebs-encrypted\nkayip"`); r.Up || !strings.Contains(r.Message, "bulunamadı: kayip") || !strings.Contains(bodies[0], `"ConfigRuleNames":["ebs-encrypted","kayip"]`) {
		t.Fatalf("adlı: %+v %v", r, bodies)
	}
	// Konsol adresi adı ve bölgeyi verir.
	n, err := ch.Normalize(json.RawMessage(`{"rules":"https://eu-central-1.console.aws.amazon.com/config/home?region=eu-central-1#/rules/details?configRuleName=s3-public","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`))
	if err != nil || !strings.Contains(string(n), `"rules":"s3-public"`) || !strings.Contains(string(n), `"region":"eu-central-1"`) {
		t.Fatalf("konsol: %s %v", n, err)
	}
	// Bulunamayan kural hatası.
	code, errBody = 400, `{"__type":"com.amazonaws.starlingdove#NoSuchConfigRuleException","message":"x"}`
	if r = run(`,"rules":"kayip"`); r.Up || !strings.Contains(r.Message, "bulunamadı: kayip") {
		t.Fatalf("NoSuch: %+v", r)
	}
	code, errBody = 400, `{"__type":"AccessDeniedException"}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "config:DescribeComplianceByConfigRule") || strings.Contains(r.Message, "gizli") {
		t.Fatalf("erişim: %+v", r)
	}
	code = 0
	pages = []string{`{"ComplianceByConfigRules":[]}`}
	if r = run(""); r.Up || !strings.Contains(r.Message, "bölgesinde kural yok") {
		t.Fatalf("boş: %+v", r)
	}
	// Doğrulama hataları.
	for _, bad := range []string{
		`{"region":"x","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"region":"eu-central-1","rules":"kötü ad","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"region":"eu-central-1","max_noncompliant":-1,"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"region":"eu-central-1","rules":"https://example.com/x","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçmeliydi: %s", bad)
		}
	}
}
