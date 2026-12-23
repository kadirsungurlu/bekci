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

const mqTestID = "b-1234abcd-56ef-78ab-90cd-1234567890ab"

func TestAmazonMQRef(t *testing.T) {
	cases := []struct{ in, id, region string }{
		{mqTestID, mqTestID, ""},
		{"B-1234ABCD-56EF-78AB-90CD-1234567890AB", mqTestID, ""},
		{"arn:aws:mq:eu-central-1:123456789012:broker:siparis:" + mqTestID, mqTestID, "eu-central-1"},
		{"https://eu-west-1.console.aws.amazon.com/amazon-mq/home?region=eu-west-1#/brokers/details?id=" + mqTestID, mqTestID, "eu-west-1"},
		{"https://us-east-2.console.aws.amazon.com/amazon-mq/home#/brokers/details?id=" + mqTestID, mqTestID, "us-east-2"},
	}
	for _, c := range cases {
		id, r, ok := mqRef(c.in)
		if !ok || id != c.id || r != c.region {
			t.Fatalf("%s: %q %q %v", c.in, id, r, ok)
		}
	}
	for _, bad := range []string{"siparis", "b-123", "https://example.com/?id=" + mqTestID, "arn:aws:mq:eu-central-1:1:broker:x:" + mqTestID, "x " + mqTestID} {
		if _, _, ok := mqRef(bad); ok {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
	ch := amazonMQChecker{}
	if _, err := ch.Normalize(json.RawMessage(`{"broker":"` + mqTestID + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"g"}`)); err == nil {
		t.Fatal("bölgesiz kimlik reddedilmeli")
	}
}

func TestAmazonMQCheck(t *testing.T) {
	var body, rawPath string
	code := 0
	errType := ""
	h := func(w http.ResponseWriter, r *http.Request) {
		rawPath = r.URL.EscapedPath()
		if r.Method != http.MethodGet || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/mq/aws4_request") {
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
	ch := amazonMQChecker{}
	run := func() Result {
		cfg := `{"broker":"arn:aws:mq:eu-central-1:123456789012:broker:siparis:` + mqTestID + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize: %v", err)
		}
		if tg := ch.Target(n); tg != "Amazon MQ "+mqTestID+" (eu-central-1)" {
			t.Fatalf("hedef: %s", tg)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }
	info := func(st, extra string) string {
		return `{"brokerId":"` + mqTestID + `","brokerName":"siparis","brokerState":"` + st + `","engineType":"RABBITMQ","engineVersion":"3.13"` + extra + `}`
	}

	body = info("RUNNING", "")
	r := run()
	if !r.Up || r.Message != "Amazon MQ: siparis aracı çalışıyor (RABBITMQ 3.13)" || rawPath != "/v1/brokers/"+mqTestID {
		t.Fatalf("çalışıyor: %+v %s", r, rawPath)
	}
	if en(r) != "Amazon MQ: broker siparis is running (RABBITMQ 3.13)" {
		t.Fatalf("en: %s", en(r))
	}

	body = info("RUNNING", `,"actionsRequired":[{"actionRequiredCode":"INVALID_KMS_KEY","actionRequiredInfo":"Key disabled\nmore"}]`)
	if r = run(); !r.Up || r.Message != "Amazon MQ: siparis aracı çalışıyor, istenen eylem: INVALID_KMS_KEY: Key disabled" {
		t.Fatalf("eylemli çalışma: %+v", r)
	}

	body = info("CRITICAL_ACTION_REQUIRED", `,"actionsRequired":[{"actionRequiredCode":"RABBITMQ_MEMORY_ALARM","actionRequiredInfo":"Memory alarm"},{"actionRequiredCode":"B"},{"actionRequiredCode":"C"},{"actionRequiredCode":"D"}]`)
	r = run()
	if r.Up || r.Message != "Amazon MQ: siparis aracı CRITICAL_ACTION_REQUIRED durumunda, istenen eylem: RABBITMQ_MEMORY_ALARM: Memory alarm; B; C; +1" {
		t.Fatalf("kritik: %+v", r)
	}
	if en(r) != "Amazon MQ: broker siparis is in state CRITICAL_ACTION_REQUIRED, action required: RABBITMQ_MEMORY_ALARM: Memory alarm; B; C; +1" {
		t.Fatalf("en: %s", en(r))
	}

	body = info("REBOOT_IN_PROGRESS", "")
	if r = run(); !r.Up || !strings.Contains(r.Message, "yeniden başlatılıyor (REBOOT_IN_PROGRESS), bekleniyor") || strings.Contains(en(r), "başlat") {
		t.Fatalf("yeniden başlatma: %+v / %s", r, en(r))
	}
	body = info("REPLICA", "")
	if r = run(); !r.Up || strings.Contains(en(r), "yedek") {
		t.Fatalf("yedek: %+v / %s", r, en(r))
	}
	body = info("DELETION_IN_PROGRESS", "")
	if r = run(); r.Up || r.Message != "Amazon MQ: siparis aracı DELETION_IN_PROGRESS durumunda" {
		t.Fatalf("siliniyor: %+v", r)
	}

	body, code, errType = `{"message":"Broker not found"}`, 404, "NotFoundException"
	if r = run(); r.Up || !strings.Contains(r.Message, "bulunamadı") || strings.Contains(en(r), "bulun") {
		t.Fatalf("yok: %+v / %s", r, en(r))
	}
	errType, code = "ForbiddenException", 403
	if r = run(); r.Up || !strings.Contains(r.Message, "mq:DescribeBroker") {
		t.Fatalf("izin: %+v", r)
	}
	body, code, errType = `<html>`, 200, ""
	if r = run(); r.Up || !strings.Contains(r.Message, "Amazon MQ API") {
		t.Fatalf("yabancı: %+v", r)
	}
}

func TestAmazonMQVerdictTransientMax(t *testing.T) {
	c := AmazonMQConfig{Broker: mqTestID, TransientMaxMin: 30}
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	b := mqBroker{BrokerName: "siparis", BrokerState: "REBOOT_IN_PROGRESS"}
	if up, m := mqVerdict(b, c, now.Add(-10*time.Minute), now); !up {
		t.Fatalf("kısa: %s", m)
	}
	up, m := mqVerdict(b, c, now.Add(-45*time.Minute), now)
	if up || m != "Amazon MQ: siparis aracı 45 dakikadır REBOOT_IN_PROGRESS durumunda (yeniden başlatılıyor)" {
		t.Fatalf("uzun: %v %s", up, m)
	}
	if e := i18n.Message("en", m); e != "Amazon MQ: broker siparis has been in a transitional state for 45 minutes: REBOOT_IN_PROGRESS (restarting)" {
		t.Fatalf("en: %s", e)
	}
}
