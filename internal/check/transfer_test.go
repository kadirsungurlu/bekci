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

const trID = "s-0123456789abcdef0"

func TestTransferRef(t *testing.T) {
	cases := []struct{ in, id, region string }{
		{"S-0123456789ABCDEF0", trID, ""},
		{"arn:aws:transfer:eu-central-1:123456789012:server/" + trID, trID, "eu-central-1"},
		{"https://eu-west-1.console.aws.amazon.com/transfer/home?region=eu-west-1#/servers/" + trID, trID, "eu-west-1"},
	}
	for _, c := range cases {
		id, r, ok := transferRef(c.in)
		if !ok || id != c.id || r != c.region {
			t.Fatalf("%s: %q %q %v", c.in, id, r, ok)
		}
	}
	for _, bad := range []string{"s-123", "sunucu", "arn:aws:transfer:eu-central-1:1:server/" + trID, "https://example.com/#/servers/" + trID} {
		if _, _, ok := transferRef(bad); ok {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
	if _, err := (transferChecker{}).Normalize(json.RawMessage(`{"server":"` + trID + `","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"g"}`)); err == nil {
		t.Fatal("bölgesiz kimlik reddedilmeli")
	}
}

func TestTransferVerdict(t *testing.T) {
	now := time.Now()
	c := TransferConfig{Server: trID}
	sv := func(st string) transferServer { return transferServer{ServerId: trID, State: st} }
	cases := []struct {
		st  string
		ok  bool
		has string
	}{
		{"ONLINE", true, "çevrimiçi"},
		{"OFFLINE", false, "çevrimdışı"},
		{"START_FAILED", false, "başlatılamadı"},
		{"STOP_FAILED", false, "durdurulamadı"},
		{"STARTING", true, "bekleniyor"},
		{"GARIP", false, "GARIP durumunda"},
	}
	for _, k := range cases {
		ok, msg := transferVerdict(sv(k.st), c, time.Time{}, now)
		if ok != k.ok || !strings.Contains(msg, k.has) {
			t.Fatalf("%s: %v %s", k.st, ok, msg)
		}
	}
	c.OfflineOK = true
	if ok, _ := transferVerdict(sv("OFFLINE"), c, time.Time{}, now); !ok {
		t.Fatal("offline_ok çevrimdışını geçirmeli")
	}
	if ok, _ := transferVerdict(sv("START_FAILED"), c, time.Time{}, now); ok {
		t.Fatal("START_FAILED offline_ok ile de düşmeli")
	}
	c.TransientMaxMin = 10
	if ok, msg := transferVerdict(sv("STOPPING"), c, now.Add(-15*time.Minute), now); ok || !strings.Contains(msg, "15 dakikadır STOPPING") {
		t.Fatalf("geçici sınır: %v %s", ok, msg)
	}
}

func TestTransferCheck(t *testing.T) {
	var body, gotBody string
	code := 0
	h := func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 512)
		n, _ := r.Body.Read(b)
		gotBody = string(b[:n])
		if r.Method != http.MethodPost || r.Header.Get("X-Amz-Target") != "TransferService.DescribeServer" || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/transfer/aws4_request") {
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
	ch := transferChecker{}
	run := func(server string) Result {
		cfg := `{"server":"` + server + `","region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize: %v", err)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	body = `{"Server":{"ServerId":"` + trID + `","State":"ONLINE","Protocols":["SFTP","FTPS"],"Tags":[{"Key":"Name","Value":"dosya"}]}}`
	r := run(trID)
	want := "Transfer Family: " + trID + " (dosya) [SFTP, FTPS] sunucusu çevrimiçi"
	if !r.Up || r.Message != want || gotBody != `{"ServerId":"`+trID+`"}` {
		t.Fatalf("çevrimiçi: %+v %s", r, gotBody)
	}
	if en(r) != "Transfer Family: server "+trID+" (dosya) [SFTP, FTPS] is online" {
		t.Fatalf("en: %s", en(r))
	}
	if ch.Target(json.RawMessage(`{"server":"`+trID+`","region":"eu-central-1"}`)) != "Transfer "+trID+" (eu-central-1)" {
		t.Fatal("hedef")
	}
	body = `{"Server":{"ServerId":"` + trID + `","State":"START_FAILED"}}`
	if r = run(trID); r.Up || en(r) != "Transfer Family: server "+trID+" failed to start (START_FAILED)" {
		t.Fatalf("start_failed: %+v %s", r, en(r))
	}
	code, body = 400, `{"__type":"ResourceNotFoundException","Message":"Unknown server"}`
	if r = run(trID); r.Up || en(r) != "Transfer Family: server "+trID+" was not found in region eu-central-1" {
		t.Fatalf("bulunamadı: %+v %s", r, en(r))
	}
	code, body = 400, `{"__type":"AccessDeniedException"}`
	if r = run(trID); r.Up || !strings.Contains(r.Message, "transfer:DescribeServer") {
		t.Fatalf("erişim: %+v", r)
	}
	code, body = 0, `<html></html>`
	if r = run(trID); r.Up || !strings.Contains(r.Message, "gibi görünmüyor") {
		t.Fatalf("html: %+v", r)
	}
}
