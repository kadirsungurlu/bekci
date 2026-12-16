package check

import (
	"encoding/json"
	"testing"
)

func TestPingNormalizeLimits(t *testing.T) {
	ok := []string{`{"host":"a","max_loss_pct":50,"max_ms":200}`, `{"host":"a"}`}
	for _, s := range ok {
		if _, err := (pingChecker{}).Normalize(json.RawMessage(s)); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	bad := []string{`{"host":"a","max_loss_pct":100}`, `{"host":"a","max_loss_pct":-1}`, `{"host":"a","max_ms":60001}`}
	for _, s := range bad {
		if _, err := (pingChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Fatalf("%s: hata bekleniyordu", s)
		}
	}
}

func TestPingVerdict(t *testing.T) {
	cases := []struct {
		c    PingConfig
		ms   int64
		loss float64
		up   bool
	}{
		{PingConfig{}, 500, 66, true},                 // sınır yok: eski davranış
		{PingConfig{MaxLossPct: 50}, 10, 66.7, false}, // kayıp aşıldı
		{PingConfig{MaxLossPct: 50}, 10, 33.3, true},  // kayıp sınırda değil
		{PingConfig{MaxMs: 100}, 150, 0, false},       // gidiş-dönüş aşıldı
		{PingConfig{MaxMs: 100}, 100, 0, true},        // eşit: geçer
		{PingConfig{MaxLossPct: 10, MaxMs: 100}, 50, 0, true},
	}
	for i, tc := range cases {
		r := pingVerdict(tc.c, tc.ms, tc.loss, "x")
		if r.Up != tc.up {
			t.Fatalf("%d: up=%v beklenen %v (%s)", i, r.Up, tc.up, r.Message)
		}
		if r.PingMs != tc.ms {
			t.Fatalf("%d: ping %d", i, r.PingMs)
		}
	}
}
