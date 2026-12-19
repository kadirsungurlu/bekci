package check

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

func TestUnboundNormalize(t *testing.T) {
	n, err := (unboundChecker{}).Normalize(json.RawMessage(`{"host":" 10.0.0.53 ","max_servfail_pct":5,"check_exceeded":true}`))
	if err != nil {
		t.Fatal(err)
	}
	var c UnboundConfig
	json.Unmarshal(n, &c)
	if c.Host != "10.0.0.53" || c.Port != 8953 || !c.CheckExceeded {
		t.Fatalf("%+v", c)
	}
	for _, s := range []string{`{"host":""}`, `{"host":"x","port":70000}`, `{"host":"x","max_servfail_pct":101}`, `{"host":"x","max_recursion_ms":-1}`} {
		if _, err := (unboundChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Fatalf("kabul edildi: %s", s)
		}
	}
}

const unboundSample = "thread0.num.queries=90\ntotal.num.queries=100\ntotal.requestlist.exceeded=0\ntotal.recursion.time.avg=0.050000\ntime.up=120.5\nnum.answer.rcode.NOERROR=80\nnum.answer.rcode.SERVFAIL=10\n"

func TestUnboundVerdict(t *testing.T) {
	s, _, ok := unboundParse(strings.Split(unboundSample, "\n"))
	if !ok || s.Queries != 100 || s.Servfail != 10 || !s.HasRcode || s.Up != 120.5 {
		t.Fatalf("%+v", s)
	}
	cfg := UnboundConfig{MaxServfailPct: 5, CheckExceeded: true}
	if r := unboundVerdict(cfg, s, nil, 1); r.Up || !strings.Contains(r.Message, "açılıştan beri SERVFAIL") {
		t.Fatalf("%+v", r)
	}
	prev := s
	cur := s
	cur.Up, cur.Queries, cur.Servfail = 180, 300, 12
	if r := unboundVerdict(cfg, cur, &prev, 1); !r.Up || !strings.Contains(r.Message, "son denetimden beri 200 sorgu") || !strings.Contains(r.Message, "50 ms") {
		t.Fatalf("%+v", r)
	}
	ex := cur
	ex.Exceeded = 3
	if r := unboundVerdict(cfg, ex, &cur, 1); r.Up || !strings.Contains(r.Message, "3 sorgu istek listesi") {
		t.Fatalf("%+v", r)
	}
	// yeniden başlama: time.up geriler, açılıştan beri toplam
	rs := unboundCounters{Up: 5, Queries: 10, HasRcode: true}
	if r := unboundVerdict(cfg, rs, &cur, 1); !r.Up || strings.Contains(r.Message, "son denetimden") {
		t.Fatalf("%+v", r)
	}
	noext := unboundCounters{Queries: 10}
	if r := unboundVerdict(cfg, noext, nil, 1); r.Up || !strings.Contains(r.Message, "extended-statistics") {
		t.Fatalf("%+v", r)
	}
	if r := unboundVerdict(UnboundConfig{MaxRecursionMs: 20}, s, nil, 1); r.Up || !strings.Contains(r.Message, "özyineleme") {
		t.Fatalf("%+v", r)
	}
	if _, msg, _ := unboundParse([]string{"error unknown command 'x'"}); msg != "unknown command 'x'" {
		t.Fatal(msg)
	}
}

func TestUnboundCheckFake(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			buf := make([]byte, 64)
			n, _ := c.Read(buf)
			if string(buf[:n]) == "UBCT1 stats_noreset\n" {
				c.Write([]byte(unboundSample))
			}
			c.Close()
		}
	}()
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	raw, _ := (unboundChecker{}).Normalize(json.RawMessage(`{"host":"` + host + `","port":` + port + `}`))
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if r := (unboundChecker{}).Check(ctx, raw); !r.Up || !strings.Contains(r.Message, "100 sorgu") {
		t.Fatalf("%+v", r)
	}
}

// Gerçek Unbound: BEKCI_TEST_UNBOUND=127.0.0.1:18953 (control-use-cert: no, extended-statistics: yes).
func TestUnboundReal(t *testing.T) {
	addr := os.Getenv("BEKCI_TEST_UNBOUND")
	if addr == "" {
		t.Skip("BEKCI_TEST_UNBOUND yok")
	}
	host, port, _ := net.SplitHostPort(addr)
	raw, err := (unboundChecker{}).Normalize(json.RawMessage(`{"host":"` + host + `","port":` + port + `,"max_servfail_pct":5,"check_exceeded":true}`))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r := (unboundChecker{}).Check(ctx, raw)
	t.Logf("ilk: %+v", r)
	if !strings.Contains(r.Message, "açılıştan beri") && !strings.Contains(r.Message, "Unbound: ") {
		t.Fatalf("%+v", r)
	}
	// ikinci denetim aradaki farka bakar (arada sorgu yok: 0 sorgu, çalışıyor)
	r = (unboundChecker{}).Check(ctx, raw)
	t.Logf("ikinci: %+v", r)
	if !r.Up || !strings.Contains(r.Message, "son denetimden beri") {
		t.Fatalf("%+v", r)
	}
}
