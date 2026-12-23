package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestSageMakerRef(t *testing.T) {
	cases := []struct{ in, name, region string }{
		{"siparis-tahmin", "siparis-tahmin", ""},
		{"arn:aws:sagemaker:eu-central-1:123456789012:endpoint/siparis-tahmin", "siparis-tahmin", "eu-central-1"},
		{"https://eu-west-1.console.aws.amazon.com/sagemaker/home?region=eu-west-1#/endpoints/siparis-tahmin", "siparis-tahmin", "eu-west-1"},
		{"https://us-east-2.console.aws.amazon.com/sagemaker/home#/endpoints/model-a/details", "model-a", "us-east-2"},
	}
	for _, c := range cases {
		n, r, ok := smRef(c.in)
		if !ok || n != c.name || r != c.region {
			t.Fatalf("%s: %q %q %v", c.in, n, r, ok)
		}
	}
	for _, bad := range []string{"-x", "a_b", "https://example.com/#/endpoints/x", "arn:aws:sagemaker:eu-central-1:1:endpoint/x", "x y", strings.Repeat("a", 64)} {
		if _, _, ok := smRef(bad); ok {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
	if _, err := (sageMakerChecker{}).Normalize(json.RawMessage(`{"endpoint":"siparis","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"g"}`)); err == nil {
		t.Fatal("bölgesiz ad reddedilmeli")
	}
}

func TestSageMakerCheck(t *testing.T) {
	var body, gotBody string
	code := 0
	errType := ""
	h := func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 512)
		n, _ := r.Body.Read(b)
		gotBody = string(b[:n])
		if r.Method != http.MethodPost || r.Header.Get("X-Amz-Target") != "SageMaker.DescribeEndpoint" || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/sagemaker/aws4_request") {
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
	ch := sageMakerChecker{}
	run := func() Result {
		cfg := `{"endpoint":"arn:aws:sagemaker:eu-central-1:123456789012:endpoint/siparis-tahmin","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize: %v", err)
		}
		if tg := ch.Target(n); tg != "SageMaker siparis-tahmin (eu-central-1)" {
			t.Fatalf("hedef: %s", tg)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }
	info := func(st, extra string) string {
		return `{"EndpointName":"siparis-tahmin","EndpointStatus":"` + st + `"` + extra + `}`
	}

	body = info("InService", `,"ProductionVariants":[{"VariantName":"AllTraffic","CurrentInstanceCount":2,"DesiredInstanceCount":2}]`)
	r := run()
	if !r.Up || r.Message != "SageMaker: siparis-tahmin uç noktası hizmette (1 varyant)" || gotBody != `{"EndpointName":"siparis-tahmin"}` {
		t.Fatalf("hizmette: %+v %s", r, gotBody)
	}
	if en(r) != "SageMaker: endpoint siparis-tahmin is in service (1 variants)" {
		t.Fatalf("en: %s", en(r))
	}

	body = info("InService", `,"ProductionVariants":[{"VariantName":"A","CurrentInstanceCount":1,"DesiredInstanceCount":3},{"VariantName":"S"}]`)
	if r = run(); !r.Up || r.Message != "SageMaker: siparis-tahmin uç noktası hizmette, eksik örnek: A 1/3" {
		t.Fatalf("eksik: %+v", r)
	}
	body = info("InService", `,"ProductionVariants":[{"VariantName":"B","CurrentInstanceCount":0,"DesiredInstanceCount":2}]`)
	if r = run(); r.Up || r.Message != "SageMaker: siparis-tahmin uç noktasının B varyantında çalışan örnek yok (0/2)" {
		t.Fatalf("örneksiz: %+v", r)
	}

	body = info("Failed", `,"FailureReason":"Image not found\nmore"`)
	r = run()
	if r.Up || r.Message != "SageMaker: siparis-tahmin uç noktası Failed durumunda: Image not found" {
		t.Fatalf("başarısız: %+v", r)
	}
	if en(r) != "SageMaker: endpoint siparis-tahmin is in state Failed: Image not found" {
		t.Fatalf("en: %s", en(r))
	}
	body = info("OutOfService", "")
	if r = run(); r.Up || r.Message != "SageMaker: siparis-tahmin uç noktası OutOfService durumunda" {
		t.Fatalf("hizmet dışı: %+v", r)
	}
	body = info("Updating", "")
	if r = run(); !r.Up || !strings.Contains(r.Message, "güncelleniyor (Updating), bekleniyor") || strings.Contains(en(r), "güncel") {
		t.Fatalf("güncelleme: %+v / %s", r, en(r))
	}

	body, code, errType = `{"__type":"ValidationException","Message":"Could not find endpoint \"siparis-tahmin\"."}`, 400, ""
	if r = run(); r.Up || !strings.Contains(r.Message, "bulunamadı") || strings.Contains(en(r), "bulun") {
		t.Fatalf("yok: %+v / %s", r, en(r))
	}
	body, errType = `{}`, "AccessDeniedException"
	if r = run(); r.Up || !strings.Contains(r.Message, "sagemaker:DescribeEndpoint") {
		t.Fatalf("izin: %+v", r)
	}
	body, code, errType = `<html>`, 200, ""
	if r = run(); r.Up || !strings.Contains(r.Message, "SageMaker API") {
		t.Fatalf("yabancı: %+v", r)
	}
}

func TestSageMakerVerdictTransientMax(t *testing.T) {
	c := SageMakerConfig{Endpoint: "siparis", TransientMaxMin: 30}
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	e := smEndpoint{EndpointName: "siparis", EndpointStatus: "Creating"}
	if up, m := smVerdict(e, c, now.Add(-10*time.Minute), now); !up {
		t.Fatalf("kısa: %s", m)
	}
	up, m := smVerdict(e, c, now.Add(-45*time.Minute), now)
	if up || m != "SageMaker: siparis uç noktası 45 dakikadır Creating durumunda (oluşturuluyor)" {
		t.Fatalf("uzun: %v %s", up, m)
	}
	if en := i18n.Message("en", m); en != "SageMaker: endpoint siparis has been in a transitional state for 45 minutes: Creating (being created)" {
		t.Fatalf("en: %s", en)
	}
}
