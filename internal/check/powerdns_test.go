package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPowerDNSNormalize(t *testing.T) {
	n, err := (powerdnsChecker{}).Normalize(json.RawMessage(`{"url":" https://ns1.example.com:8081/ ","api_key":" k "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c PowerDNSConfig
	json.Unmarshal(n, &c)
	if c.URL != "https://ns1.example.com:8081" || c.ServerID != "localhost" || c.APIKey != "k" {
		t.Errorf("%+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x/api/v1"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x?a=1"}`, `{"url":"http://x","server_id":"a/b"}`, `{"url":"http://x","max_servfail_pct":101}`,
		`{"url":"http://x","max_latency_ms":-1}`}
	for _, s := range bad {
		if _, err := (powerdnsChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func pdnsAuthBody(udp, servfail, latency int) string {
	return fmt.Sprintf(`[{"name":"udp-queries","type":"StatisticItem","value":"%d"},{"name":"tcp-queries","type":"StatisticItem","value":"0"},
{"name":"servfail-packets","type":"StatisticItem","value":"%d"},{"name":"latency","type":"StatisticItem","value":"%d"},
{"name":"uptime","type":"StatisticItem","value":"100"},{"name":"response-by-qtype","type":"MapStatisticItem","value":[{"name":"A","value":"5"}]}]`, udp, servfail, latency)
}

func TestPowerDNSParseRecursor(t *testing.T) {
	s, ok := pdnsParse([]byte(`[{"name":"questions","type":"StatisticItem","value":"200"},{"name":"servfail-answers","type":"StatisticItem","value":"10"},{"name":"qa-latency","type":"StatisticItem","value":"2500"},{"name":"uptime","type":"StatisticItem","value":"5"}]`))
	if !ok || !s.Recursor || s.Counters.Queries != 200 || s.Counters.Servfail != 10 || s.LatencyUs != 2500 {
		t.Fatalf("%+v %v", s, ok)
	}
	r := pdnsVerdict(PowerDNSConfig{MaxServfailPct: 4}, s, nil, 1)
	if r.Up || !strings.Contains(r.Message, "Recursor: açılıştan beri SERVFAIL %5.00") {
		t.Errorf("%+v", r)
	}
	r = pdnsVerdict(PowerDNSConfig{MaxLatencyMs: 2}, s, nil, 1)
	if r.Up || !strings.Contains(r.Message, "ortalama yanıt 2.5 ms") {
		t.Errorf("%+v", r)
	}
	if _, ok := pdnsParse([]byte(`{"error":"x"}`)); ok {
		t.Error("geçersiz yanıt kabul edildi")
	}
}

func TestPowerDNSCheck(t *testing.T) {
	body := pdnsAuthBody(1000, 1, 300)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "k" {
			w.WriteHeader(401)
			return
		}
		if r.URL.Path != "/api/v1/servers/localhost/statistics" {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte(body))
	}))
	defer srv.Close()
	ck := func(cfg string) Result {
		n, err := (powerdnsChecker{}).Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return (powerdnsChecker{}).Check(context.Background(), n)
	}
	cfg := `{"url":"` + srv.URL + `","api_key":"k","max_servfail_pct":5}`
	r := ck(cfg)
	if !r.Up || r.Message != "PowerDNS Authoritative: 1000 sorgu; SERVFAIL %0.10; ortalama yanıt 0.3 ms" {
		t.Errorf("%+v", r)
	}
	// İkinci denetim: 100 yeni sorgunun 10'u SERVFAIL -> %10 > %5.
	body = pdnsAuthBody(1100, 11, 300)
	r = ck(cfg)
	if r.Up || !strings.Contains(r.Message, "son denetimden beri SERVFAIL %10.00") || !strings.Contains(r.Message, "10/100") {
		t.Errorf("%+v", r)
	}
	// Sayaç sıfırlanırsa (yeniden başlatma) açılıştan beri toplam kullanılır.
	body = pdnsAuthBody(50, 0, 300)
	r = ck(cfg)
	if !r.Up || !strings.HasPrefix(r.Message, "PowerDNS Authoritative: 50 sorgu") {
		t.Errorf("%+v", r)
	}
	r = ck(`{"url":"` + srv.URL + `","api_key":"yanlis"}`)
	if r.Up || !strings.Contains(r.Message, "401") {
		t.Errorf("%+v", r)
	}
	r = ck(`{"url":"` + srv.URL + `","api_key":"k","server_id":"yok"}`)
	if r.Up || !strings.Contains(r.Message, "bulunamadı: yok") {
		t.Errorf("%+v", r)
	}
}
