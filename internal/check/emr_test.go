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

func TestEMRRef(t *testing.T) {
	cases := []struct{ in, id, region string }{
		{"j-2AXXXXXXGAPLF", "j-2AXXXXXXGAPLF", ""},
		{"arn:aws:elasticmapreduce:eu-central-1:123456789012:cluster/j-2AXXXXXXGAPLF", "j-2AXXXXXXGAPLF", "eu-central-1"},
		{"https://eu-west-1.console.aws.amazon.com/emr/home?region=eu-west-1#/clusterDetails/j-1K48XXXXXXHCB", "j-1K48XXXXXXHCB", "eu-west-1"},
		{"https://us-east-2.console.aws.amazon.com/emr/home#/clusters/j-1K48XXXXXXHCB/steps", "j-1K48XXXXXXHCB", "us-east-2"},
	}
	for _, c := range cases {
		id, r, ok := emrRef(c.in)
		if !ok || id != c.id || r != c.region {
			t.Fatalf("%s: %q %q %v", c.in, id, r, ok)
		}
	}
	for _, bad := range []string{"j-abc", "x-2AXXXXXXGAPLF", "https://example.com/#/clusters/j-2AXXXXXXGAPLF", "arn:aws:elasticmapreduce:eu-central-1:1:cluster/j-2AXXXXXXGAPLF", "j-2AXX XXXXGAPLF"} {
		if _, _, ok := emrRef(bad); ok {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
	if _, err := (emrChecker{}).Normalize(json.RawMessage(`{"cluster":"j-2AXXXXXXGAPLF","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"g"}`)); err == nil {
		t.Fatal("bölgesiz kimlik reddedilmeli")
	}
}

func TestEMRCheck(t *testing.T) {
	var body, gotBody string
	code := 0
	terminatedOK := false
	h := func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 512)
		n, _ := r.Body.Read(b)
		gotBody = string(b[:n])
		if r.Method != http.MethodPost || r.Header.Get("X-Amz-Target") != "ElasticMapReduce.DescribeCluster" || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/elasticmapreduce/aws4_request") {
			w.WriteHeader(400)
			return
		}
		if code != 0 {
			w.WriteHeader(code)
		}
		w.Write([]byte(body))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	ch := emrChecker{}
	run := func() Result {
		extra := ""
		if terminatedOK {
			extra = `,"terminated_ok":true`
		}
		cfg := `{"cluster":"arn:aws:elasticmapreduce:eu-central-1:123456789012:cluster/j-2AXXXXXXGAPLF","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"` + extra + `}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize: %v", err)
		}
		if tg := ch.Target(n); tg != "EMR j-2AXXXXXXGAPLF (eu-central-1)" {
			t.Fatalf("hedef: %s", tg)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }
	info := func(st, rcode, msg string) string {
		return `{"Cluster":{"Id":"j-2AXXXXXXGAPLF","Name":"etl","Status":{"State":"` + st + `","StateChangeReason":{"Code":"` + rcode + `","Message":"` + msg + `"}}}}`
	}

	body = info("WAITING", "", "Cluster ready")
	r := run()
	if !r.Up || r.Message != "EMR: etl (j-2AXXXXXXGAPLF) kümesi çalışıyor (WAITING)" || gotBody != `{"ClusterId":"j-2AXXXXXXGAPLF"}` {
		t.Fatalf("çalışıyor: %+v %s", r, gotBody)
	}
	if en(r) != "EMR: cluster etl (j-2AXXXXXXGAPLF) is running (WAITING)" {
		t.Fatalf("en: %s", en(r))
	}

	body = info("TERMINATED_WITH_ERRORS", "BOOTSTRAP_FAILURE", `On the master instance, bootstrap action 1 returned a non-zero return code\nx`)
	r = run()
	if r.Up || r.Message != "EMR: etl (j-2AXXXXXXGAPLF) kümesi TERMINATED_WITH_ERRORS durumunda: BOOTSTRAP_FAILURE: On the master instance, bootstrap action 1 returned a non-zero return code" {
		t.Fatalf("hatalı: %+v", r)
	}
	if !strings.HasPrefix(en(r), "EMR: cluster etl (j-2AXXXXXXGAPLF) is in state TERMINATED_WITH_ERRORS: BOOTSTRAP_FAILURE") {
		t.Fatalf("en: %s", en(r))
	}

	body = info("TERMINATED", "USER_REQUEST", "Terminated by user request")
	if r = run(); r.Up || !strings.Contains(r.Message, "TERMINATED durumunda: USER_REQUEST") {
		t.Fatalf("kapalı: %+v", r)
	}
	terminatedOK = true
	if r = run(); !r.Up || !strings.Contains(r.Message, "kapanış hata sayılmıyor") || strings.Contains(en(r), "sayılmıyor") {
		t.Fatalf("kapalı seçimli: %+v / %s", r, en(r))
	}
	body = info("TERMINATED", "INSTANCE_FAILURE", "Master instance failed")
	if r = run(); r.Up {
		t.Fatalf("hatalı kapanış seçimle geçmemeli: %+v", r)
	}
	terminatedOK = false

	body = info("BOOTSTRAPPING", "", "")
	if r = run(); !r.Up || !strings.Contains(r.Message, "(BOOTSTRAPPING), bekleniyor") || strings.Contains(en(r), "bekleniyor") {
		t.Fatalf("önyükleme: %+v / %s", r, en(r))
	}

	body, code = `{"__type":"InvalidRequestException","Message":"Cluster id 'j-2AXXXXXXGAPLF' is not valid."}`, 400
	if r = run(); r.Up || !strings.Contains(r.Message, "bulunamadı") || strings.Contains(en(r), "bulun") {
		t.Fatalf("yok: %+v / %s", r, en(r))
	}
	body = `{"__type":"AccessDeniedException","Message":"no"}`
	if r = run(); r.Up || !strings.Contains(r.Message, "elasticmapreduce:DescribeCluster") || strings.Contains(en(r), "izni") {
		t.Fatalf("izin: %+v", r)
	}
	body, code = `<html>`, 200
	if r = run(); r.Up || !strings.Contains(r.Message, "EMR API") || strings.Contains(en(r), "görün") {
		t.Fatalf("yabancı: %+v", r)
	}
}

func TestEMRVerdictTransientMax(t *testing.T) {
	c := EMRConfig{Cluster: "j-2AXXXXXXGAPLF", TransientMaxMin: 30}
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	var k emrCluster
	k.Status.State = "STARTING"
	if up, m := emrVerdict(k, c, now.Add(-10*time.Minute), now); !up {
		t.Fatalf("kısa: %s", m)
	}
	up, m := emrVerdict(k, c, now.Add(-45*time.Minute), now)
	if up || m != "EMR: j-2AXXXXXXGAPLF kümesi 45 dakikadır STARTING durumunda (başlatılıyor)" {
		t.Fatalf("uzun: %v %s", up, m)
	}
	if en := i18n.Message("en", m); strings.Contains(en, "dakika") || strings.Contains(en, "başlat") {
		t.Fatalf("en: %s", en)
	}
}
