package check

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestFirehoseCheck(t *testing.T) {
	var desc, body, gotBody string
	code := 0
	h := func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-amz-json-1.1" || r.Header.Get("X-Amz-Target") != "Firehose_20150804.DescribeDeliveryStream" || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/firehose/aws4_request") {
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"UnrecognizedClientException"}`))
			return
		}
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		w.Write([]byte(`{"DeliveryStreamDescription":` + desc + `}`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	ch := firehoseChecker{}
	run := func(extra string) Result {
		cfg := `{"stream":"arn:aws:firehose:eu-central-1:123456789012:deliverystream/olay-akisi","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"` + extra + `}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize: %v", err)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	desc = `{"DeliveryStreamName":"olay-akisi","DeliveryStreamStatus":"ACTIVE","DeliveryStreamType":"DirectPut","Destinations":[{"DestinationId":"destinationId-000000000001"}]}`
	r := run("")
	if !r.Up || !strings.Contains(r.Message, "olay-akisi akışı etkin (DirectPut, 1 hedef)") || !strings.Contains(gotBody, `"DeliveryStreamName":"olay-akisi"`) {
		t.Fatalf("etkin: %+v %s", r, gotBody)
	}
	if e := en(r); !strings.Contains(e, "stream olay-akisi is active (DirectPut, 1 destinations)") {
		t.Fatalf("en: %s", e)
	}
	desc = `{"DeliveryStreamName":"olay-akisi","DeliveryStreamStatus":"CREATING_FAILED","FailureDescription":{"Type":"INVALID_KMS_KEY","Details":"Anahtar bulunamadı\nikinci satır"}}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "CREATING_FAILED durumunda: INVALID_KMS_KEY: Anahtar bulunamadı") || strings.Contains(r.Message, "ikinci") {
		t.Fatalf("başarısız: %+v", r)
	}
	if e := en(r); !strings.Contains(e, "is in state CREATING_FAILED: INVALID_KMS_KEY") {
		t.Fatalf("en: %s", e)
	}
	desc = `{"DeliveryStreamName":"olay-akisi","DeliveryStreamStatus":"DELETING"}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "DELETING durumunda") {
		t.Fatalf("siliniyor: %+v", r)
	}
	desc = `{"DeliveryStreamName":"olay-akisi","DeliveryStreamStatus":"ACTIVE","DeliveryStreamEncryptionConfiguration":{"Status":"ENABLING_FAILED","FailureDescription":{"Type":"KMS_ACCESS_DENIED","Details":"izin yok"}}}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "şifrelemesi ENABLING_FAILED durumunda: KMS_ACCESS_DENIED: izin yok") {
		t.Fatalf("şifreleme: %+v", r)
	}
	if e := en(r); !strings.Contains(e, "encryption of stream olay-akisi is in state ENABLING_FAILED") {
		t.Fatalf("en: %s", e)
	}
	desc = `{"DeliveryStreamName":"olay-akisi","DeliveryStreamStatus":"ACTIVE","DeliveryStreamEncryptionConfiguration":{"Status":"ENABLING"}}`
	if r = run(""); !r.Up || !strings.Contains(r.Message, "şifreleme açılıyor") {
		t.Fatalf("şifreleme açılıyor: %+v", r)
	}
	desc = `{"DeliveryStreamName":"olay-akisi","DeliveryStreamStatus":"CREATING"}`
	if r = run(`,"transient_max_min":5`); !r.Up || !strings.Contains(r.Message, "oluşturuluyor, bekleniyor") {
		t.Fatalf("oluşturuluyor: %+v", r)
	}
	code, body = 400, `{"__type":"ResourceNotFoundException","message":"not found"}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "olay-akisi akışı eu-central-1 bölgesinde bulunamadı") {
		t.Fatalf("bulunamadı: %+v", r)
	}
	if e := en(r); !strings.Contains(e, "was not found in region eu-central-1") {
		t.Fatalf("en: %s", e)
	}
	body = `{"__type":"AccessDeniedException"}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "firehose:DescribeDeliveryStream") {
		t.Fatalf("erişim: %+v", r)
	}
	code, body = 302, ""
	if r = run(""); r.Up || !strings.Contains(r.Message, "yönlendirme") {
		t.Fatalf("yönlendirme: %+v", r)
	}
	code, body = 500, "<html>"
	if r = run(""); r.Up || !strings.Contains(r.Message, "Firehose API'si gibi görünmüyor (HTTP 500)") {
		t.Fatalf("yabancı: %+v", r)
	}
	code, desc = 0, `{}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "HTTP 200") {
		t.Fatalf("boş: %+v", r)
	}
}

func TestFirehoseVerdictTransient(t *testing.T) {
	now := time.Now()
	c := FirehoseConfig{Stream: "a", TransientMaxMin: 10}
	s := fhStream{DeliveryStreamStatus: "CREATING"}
	if up, m := fhVerdict(s, c, now.Add(-11*time.Minute), now); up || !strings.Contains(m, "11 dakikadır oluşturuluyor") {
		t.Fatalf("uzun: %v %s", up, m)
	}
	if e := i18n.Message("en", "Firehose: a akışı 11 dakikadır oluşturuluyor"); !strings.Contains(e, "has been creating for 11 minutes") {
		t.Fatalf("en: %s", e)
	}
	if up, _ := fhVerdict(s, c, now.Add(-3*time.Minute), now); !up {
		t.Fatal("kısa düşmemeli")
	}
}

func TestFirehoseNormalize(t *testing.T) {
	ch := firehoseChecker{}
	base := `,"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli"}`
	ok := map[string][2]string{
		`{"stream":"olay-akisi","region":"eu-west-1"`:                                                                          {"olay-akisi", "eu-west-1"},
		`{"stream":"arn:aws:firehose:us-east-1:123456789012:deliverystream/a.b_c"`:                                             {"a.b_c", "us-east-1"},
		`{"stream":"https://eu-central-1.console.aws.amazon.com/firehose/home?region=eu-central-1#/details/akis-1/monitoring"`: {"akis-1", "eu-central-1"},
		`{"stream":"https://console.aws.amazon.com/firehose/home?region=ap-south-1#/details/akis-2"`:                           {"akis-2", "ap-south-1"},
	}
	for in, want := range ok {
		n, err := ch.Normalize(json.RawMessage(in + base))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c FirehoseConfig
		json.Unmarshal(n, &c)
		if c.Stream != want[0] || c.Region != want[1] {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	bad := []string{
		`{"stream":""`,
		`{"stream":"olay akisi","region":"eu-west-1"`,
		`{"stream":"olay"`,
		`{"stream":"arn:aws:kinesis:us-east-1:123456789012:stream/a"`,
		`{"stream":"https://example.com/#/details/a","region":"eu-west-1"`,
		`{"stream":"a","region":"eu-west-1","transient_max_min":20000`,
		`{"stream":"a","region":"eu-west-1","api_url":"https://x/yol"`,
	}
	for _, in := range bad {
		if _, err := ch.Normalize(json.RawMessage(in + base)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", in)
		}
	}
	if got := ch.Target(json.RawMessage(`{"stream":"a","region":"eu-west-1"}`)); got != "Firehose a (eu-west-1)" {
		t.Fatal(got)
	}
}
