package engine

import (
	"testing"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/trace"
)

func TestTraceTarget(t *testing.T) {
	cases := []struct {
		name string
		d    *check.Detail
		host string
		port int
	}{
		{"yok", nil, "", 0},
		{"tcp zaman aşımı", &check.Detail{Diag: &check.Diag{Target: "a.example:22", Port: 22, Resolved: []string{"192.0.2.1"}, ErrorClass: check.ClassTimeout}}, "192.0.2.1", 22},
		{"tcp red", &check.Detail{Diag: &check.Diag{Target: "a:22", Port: 22, Resolved: []string{"192.0.2.1"}, ErrorClass: check.ClassRefused}}, "", 0},
		{"ping", &check.Detail{Diag: &check.Diag{Target: "192.0.2.5", ErrorClass: check.ClassTimeout}}, "192.0.2.5", 80},
		{"http zaman aşımı", &check.Detail{Method: "GET", URL: "https://ornek.example/saglik", Error: "Zaman aşımı"}, "ornek.example", 443},
		{"http port", &check.Detail{Method: "GET", URL: "http://192.0.2.7:8080/", Error: "Hedefe ulaşılamıyor"}, "192.0.2.7", 8080},
		{"http 500", &check.Detail{Method: "GET", URL: "https://x.example/", Status: 500}, "", 0},
		{"http tls", &check.Detail{Method: "GET", URL: "https://x.example/", Error: "SSL sertifika hatası: x509: expired"}, "", 0},
	}
	for _, c := range cases {
		h, p := traceTarget(c.d)
		if h != c.host || (h != "" && p != c.port) {
			t.Errorf("%s: %q %d", c.name, h, p)
		}
	}
}

func TestTraceSummary(t *testing.T) {
	r := &trace.Result{IP: "192.0.2.1", Port: 443, Reached: false, Hops: []trace.Hop{{TTL: 1, IP: "10.0.0.1"}, {TTL: 2}}}
	if s := traceSummary(r); s != "192.0.2.1:443: son yanıt veren atlama 10.0.0.1" {
		t.Fatal(s)
	}
}
