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

const acmTestID = "1234abcd-12ab-34cd-56ef-1234567890ab"
const acmTestARN = "arn:aws:acm:eu-central-1:123456789012:certificate/" + acmTestID

func TestACMCheck(t *testing.T) {
	var cert, body, target, gotBody string
	code := 0
	h := func(w http.ResponseWriter, r *http.Request) {
		target = r.Header.Get("X-Amz-Target")
		buf := make([]byte, 1024)
		n, _ := r.Body.Read(buf)
		gotBody = string(buf[:n])
		if r.Method != http.MethodPost || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/acm/aws4_request") {
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"UnrecognizedClientException"}`))
			return
		}
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		w.Write([]byte(`{"Certificate":` + cert + `}`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	ch := acmChecker{}
	run := func(extra string) Result {
		cfg := `{"certificate":"` + acmTestARN + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"` + extra + `}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }
	after := func(d int) string {
		return fmt.Sprint(time.Now().Add(time.Duration(d)*24*time.Hour + time.Hour).Unix())
	}

	cert = `{"DomainName":"ornek.com","Status":"ISSUED","Type":"AMAZON_ISSUED","NotAfter":` + after(80) + `,"InUseBy":["arn:aws:elasticloadbalancing:x"],"RenewalSummary":{"RenewalStatus":"PENDING_AUTO_RENEWAL"}}`
	r := run("")
	if !r.Up || !strings.Contains(r.Message, "ornek.com sertifikası geçerli, bitişine 80 gün var") || !strings.Contains(r.Message, "1 kaynakta") {
		t.Fatalf("geçerli: %+v", r)
	}
	if target != "CertificateManager.DescribeCertificate" || !strings.Contains(gotBody, acmTestARN) {
		t.Fatalf("istek: %s %s", target, gotBody)
	}
	if e := en(r); !strings.Contains(e, "valid, 80 days left") {
		t.Fatalf("en: %s", e)
	}
	cert = `{"DomainName":"ornek.com","Status":"ISSUED","NotAfter":` + after(80) + `}`
	if r = run(""); !r.Up || !strings.Contains(r.Message, "hiçbir kaynakta kullanılmıyor") {
		t.Fatalf("kullanılmıyor: %+v", r)
	}
	cert = `{"DomainName":"ornek.com","Status":"ISSUED","Type":"IMPORTED","NotAfter":` + after(5) + `,"InUseBy":["x"]}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "bitişine 5 gün kaldı") || !strings.Contains(r.Message, "kendiliğinden yenilenmez") {
		t.Fatalf("içe aktarılan: %+v", r)
	}
	if e := en(r); !strings.Contains(e, "5 days left") {
		t.Fatalf("en: %s", e)
	}
	cert = `{"DomainName":"ornek.com","Status":"ISSUED","NotAfter":` + after(20) + `,"InUseBy":["x"]}`
	if r = run(""); !r.Up {
		t.Fatalf("20 gün varsayılan 14: %+v", r)
	}
	if r = run(`,"days":30`); r.Up || !strings.Contains(r.Message, "20 gün kaldı") {
		t.Fatalf("30 gün sınırı: %+v", r)
	}
	cert = `{"DomainName":"ornek.com","Status":"ISSUED","NotAfter":` + after(50) + `,"RenewalSummary":{"RenewalStatus":"PENDING_VALIDATION","RenewalStatusReason":"CAA_ERROR"}}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "yenilemesi PENDING_VALIDATION (CAA_ERROR)") {
		t.Fatalf("yenileme: %+v", r)
	}
	cert = `{"DomainName":"ornek.com","Status":"ISSUED","NotAfter":` + after(50) + `,"RenewalSummary":{"RenewalStatus":"FAILED"}}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "doğrulama kayıtlarını") {
		t.Fatalf("yenileme nedensiz: %+v", r)
	}
	cert = `{"DomainName":"ornek.com","Status":"VALIDATION_TIMED_OUT","FailureReason":"NO_AVAILABLE_CONTACTS"}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "VALIDATION_TIMED_OUT durumunda (NO_AVAILABLE_CONTACTS)") {
		t.Fatalf("zaman aşımı: %+v", r)
	}
	if e := en(r); !strings.Contains(e, "certificate ornek.com is VALIDATION_TIMED_OUT") {
		t.Fatalf("en: %s", e)
	}
	cert = `{"DomainName":"ornek.com","Status":"EXPIRED"}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "EXPIRED durumunda") {
		t.Fatalf("süresi dolmuş: %+v", r)
	}
	cert = `{"DomainName":"ornek.com","Status":"ISSUED"}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "bitiş tarihi okunamadı") {
		t.Fatalf("bitişsiz: %+v", r)
	}

	for _, tc := range []struct {
		code int
		body string
		want string
	}{
		{400, `{"__type":"com.amazonaws.acm#ResourceNotFoundException"}`, "eu-central-1 bölgesinde bulunamadı"},
		{400, `{"__type":"AccessDeniedException"}`, "acm:DescribeCertificate"},
		{400, `{"__type":"ThrottlingException"}`, "istek sınırı"},
		{400, `{"__type":"InvalidArnException"}`, "ARN'si geçersiz"},
		{302, ``, "yönlendirme"},
		{200, `<html>`, "gibi görünmüyor"},
		{200, `{}`, "gibi görünmüyor"},
		{500, `oops`, "gibi görünmüyor"},
	} {
		code, body = tc.code, tc.body
		if r = run(""); r.Up || !strings.Contains(r.Message, tc.want) {
			t.Fatalf("%d %s: %+v", tc.code, tc.body, r)
		}
		if e := en(r); e == r.Message {
			t.Fatalf("çevrilmedi: %s", e)
		}
	}
	code = 0
	// yanlış bölge imzası
	n, _ := ch.Normalize(json.RawMessage(`{"certificate":"arn:aws:acm:us-east-1:123456789012:certificate/` + acmTestID + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"}`))
	if r = ch.Check(context.Background(), n); r.Up || !strings.Contains(r.Message, "kimlik bilgisi reddedildi") {
		t.Fatalf("imza: %+v", r)
	}
}

func TestACMNormalize(t *testing.T) {
	ch := acmChecker{}
	base := `"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli"`
	for _, tc := range []struct{ ref, extra string }{
		{acmTestARN, ""},
		{"https://eu-central-1.console.aws.amazon.com/acm/home?region=eu-central-1#/certificates/" + acmTestID, `,"account":"123456789012"`},
		{"https://console.aws.amazon.com/acm/home?region=eu-central-1#/certificates/" + strings.ToUpper(acmTestID), `,"account":"123456789012"`},
	} {
		n, err := ch.Normalize(json.RawMessage(`{"certificate":"` + tc.ref + `",` + base + tc.extra + `}`))
		if err != nil {
			t.Fatalf("%s: %v", tc.ref, err)
		}
		var c ACMConfig
		json.Unmarshal(n, &c)
		if c.Certificate != acmTestARN || c.Account != "" {
			t.Fatalf("%s -> %+v", tc.ref, c)
		}
		if ch.Target(n) != "ACM "+acmTestID {
			t.Fatalf("hedef %s", ch.Target(n))
		}
	}
	for _, bad := range []string{
		`{"certificate":"",` + base + `}`,
		`{"certificate":"ornek.com",` + base + `}`,
		`{"certificate":"https://eu-central-1.console.aws.amazon.com/acm/home?region=eu-central-1#/certificates/` + acmTestID + `",` + base + `}`,
		`{"certificate":"https://evil.example.com/` + acmTestID + `",` + base + `,"account":"123456789012"}`,
		`{"certificate":"` + acmTestARN + `","access_key":"x","secret_key":"gizli"}`,
		`{"certificate":"` + acmTestARN + `",` + base + `,"days":400}`,
		`{"certificate":"` + acmTestARN + `",` + base + `,"api_url":"https://x/yol"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edildi: %s", bad)
		}
	}
}
