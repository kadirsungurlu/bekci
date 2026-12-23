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

const mskTestARN = "arn:aws:kafka:eu-central-1:123456789012:cluster/olaylar/0a1b2c3d-1111-2222-3333-444455556666-3"

func TestMSKCheck(t *testing.T) {
	var body, rawPath string
	code := 0
	errType := ""
	h := func(w http.ResponseWriter, r *http.Request) {
		rawPath = r.URL.EscapedPath()
		if r.Method != http.MethodGet || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/kafka/aws4_request") {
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
	ch := mskChecker{}
	run := func(extra string) Result {
		cfg := `{"cluster":"` + mskTestARN + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"` + extra + `}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }
	info := func(st, extra string) string {
		return `{"clusterInfo":{"clusterArn":"` + mskTestARN + `","clusterName":"olaylar","clusterType":"PROVISIONED","state":"` + st + `","currentVersion":"K3AEGXETSR30VB"` + extra + `}}`
	}

	body = info("ACTIVE", "")
	r := run("")
	if !r.Up || r.Message != "MSK: olaylar kümesi etkin (sürüm K3AEGXETSR30VB)" {
		t.Fatalf("etkin: %+v", r)
	}
	if want := "/api/v2/clusters/arn%3Aaws%3Akafka%3Aeu-central-1%3A123456789012%3Acluster%2Folaylar%2F0a1b2c3d-1111-2222-3333-444455556666-3"; rawPath != want {
		t.Fatalf("yol: %s", rawPath)
	}
	if en(r) != "MSK: cluster olaylar is active (version K3AEGXETSR30VB)" {
		t.Fatalf("en: %s", en(r))
	}

	body = info("HEALING", "")
	r = run("")
	if !r.Up || !strings.Contains(r.Message, "kendini onarıyor (HEALING), bekleniyor") || strings.Contains(en(r), "onar") {
		t.Fatalf("onarım: %+v / %s", r, en(r))
	}

	body = info("FAILED", `,"stateInfo":{"code":"InsufficientCapacity","message":"Not enough capacity\nsecond line"}`)
	r = run("")
	if r.Up || r.Message != "MSK: olaylar kümesi FAILED durumunda (InsufficientCapacity: Not enough capacity)" {
		t.Fatalf("başarısız: %+v", r)
	}
	if en(r) != "MSK: cluster olaylar is in state FAILED (InsufficientCapacity: Not enough capacity)" {
		t.Fatalf("en: %s", en(r))
	}

	body = info("DELETING", "")
	if r = run(""); r.Up || r.Message != "MSK: olaylar kümesi DELETING durumunda" {
		t.Fatalf("siliniyor: %+v", r)
	}

	body, code, errType = `{"message":"Cluster not found"}`, 404, "NotFoundException:http://internal.amazon.com/coral/com.amazonaws.kafka/"
	if r = run(""); r.Up || !strings.Contains(r.Message, "bulunamadı") || strings.Contains(en(r), "bulun") {
		t.Fatalf("yok: %+v / %s", r, en(r))
	}
	errType = "ForbiddenException"
	code = 403
	if r = run(""); r.Up || !strings.Contains(r.Message, "kafka:DescribeClusterV2") {
		t.Fatalf("izin: %+v", r)
	}
	errType = "UnauthorizedException"
	code = 401
	if r = run(""); r.Up || !strings.Contains(r.Message, "kimlik bilgisi reddedildi") {
		t.Fatalf("kimlik: %+v", r)
	}
	body, code, errType = `<html>`, 200, ""
	if r = run(""); r.Up || !strings.Contains(r.Message, "MSK API") {
		t.Fatalf("yabancı: %+v", r)
	}
}

func TestMSKVerdictTransientMax(t *testing.T) {
	c := MSKConfig{Cluster: mskTestARN, TransientMaxMin: 30}
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	k := mskCluster{ClusterName: "olaylar", State: "MAINTENANCE"}
	if up, m := mskVerdict(k, c, now.Add(-10*time.Minute), now); !up {
		t.Fatalf("kısa bakım düşürmemeli: %s", m)
	}
	up, m := mskVerdict(k, c, now.Add(-45*time.Minute), now)
	if up || m != "MSK: olaylar kümesi 45 dakikadır MAINTENANCE durumunda (bakımda)" {
		t.Fatalf("uzun bakım: %v %s", up, m)
	}
	if en := i18n.Message("en", m); en != "MSK: cluster olaylar has been in a transitional state for 45 minutes: MAINTENANCE (in maintenance)" {
		t.Fatalf("en: %s", en)
	}
	c.TransientMaxMin = 0
	if up, _ := mskVerdict(k, c, now.Add(-45*time.Hour), now); !up {
		t.Fatal("sınır yokken düşürmemeli")
	}

	var clk = &mskClock{m: map[string]mskSeen{}}
	t0 := clk.mark("a", "HEALING", true, now)
	if t1 := clk.mark("a", "HEALING", true, now.Add(time.Minute)); !t1.Equal(t0) {
		t.Fatal("aynı durumda ilk an korunmalı")
	}
	if t2 := clk.mark("a", "UPDATING", true, now.Add(2*time.Minute)); !t2.Equal(now.Add(2 * time.Minute)) {
		t.Fatal("durum değişince yeniden başlamalı")
	}
	if !clk.mark("a", "ACTIVE", false, now).IsZero() || len(clk.m) != 0 {
		t.Fatal("etkin olunca silinmeli")
	}
}

func TestMSKNormalize(t *testing.T) {
	ch := mskChecker{}
	bad := []string{
		`{"cluster":"","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"cluster":"olaylar","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"cluster":"x ` + mskTestARN + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x"}`,
		`{"cluster":"` + mskTestARN + `","access_key":"bad","secret_key":"x"}`,
		`{"cluster":"` + mskTestARN + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":""}`,
		`{"cluster":"` + mskTestARN + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x","transient_max_min":-1}`,
		`{"cluster":"` + mskTestARN + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"x","api_url":"https://h/yol"}`,
	}
	for _, b := range bad {
		if _, err := ch.Normalize(json.RawMessage(b)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", b)
		}
	}
	console := "https://eu-central-1.console.aws.amazon.com/msk/home?region=eu-central-1#/cluster/" +
		strings.NewReplacer(":", "%3A", "/", "%2F").Replace(mskTestARN) + "/view?tabId=details"
	n, err := ch.Normalize(json.RawMessage(`{"cluster":"` + console + `","access_key":" AKIAIOSFODNN7EXAMPLE ","secret_key":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c MSKConfig
	json.Unmarshal(n, &c)
	if c.Cluster != mskTestARN || c.AccessKey != "AKIAIOSFODNN7EXAMPLE" {
		t.Fatalf("konsol adresi: %+v", c)
	}
	if got := ch.Target(n); got != "MSK olaylar" {
		t.Fatalf("hedef: %s", got)
	}
}
