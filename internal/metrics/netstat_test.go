package metrics

import (
	"context"
	"testing"
	"time"
)

func TestParseConntrackStat(t *testing.T) {
	b := []byte("entries  clashres found new invalid ignore delete chainlength insert insert_failed drop early_drop icmp_error  expect_new expect_create expect_delete search_restart\n000003e8  00000000 00000000 00000000 00000004 00000a1f 00000000 00000000 00000000 00000000 00000000 00000000 00000000  00000000 00000000 00000000 00000000\n000003e8  00000000 00000000 00000000 00000000 00000000 00000000 00000000 00000000 00000000 00000000 00000000 00000000  00000000 00000000 00000000 00000000\n")
	if v, ok := parseConntrackStat(b); !ok || v != 1000 {
		t.Fatalf("entries %v %v", v, ok)
	}
	if _, ok := parseConntrackStat([]byte("entries\n")); ok {
		t.Fatal("veri satırı yokken ok olmamalı")
	}
}

func TestParseTCPSnmp(t *testing.T) {
	b := []byte("Ip: Forwarding DefaultTTL\nIp: 1 64\nTcp: RtoAlgorithm RtoMin RtoMax MaxConn ActiveOpens PassiveOpens AttemptFails EstabResets CurrEstab InSegs OutSegs RetransSegs InErrs OutRsts InCsumErrors\nTcp: 1 200 120000 -1 10 20 0 1 5 5000 4000 12 0 3 0\nUdp: InDatagrams\nUdp: 1\n")
	out, re, ok := parseTCPSnmp(b)
	if !ok || out != 4000 || re != 12 {
		t.Fatalf("out %d re %d ok %v", out, re, ok)
	}
	if p, ok := retransPct(4000, 12, 5000, 62); !ok || p != 5 {
		t.Fatalf("oran %v %v", p, ok)
	}
	if _, ok := retransPct(4000, 12, 100, 1); ok {
		t.Fatal("geri giden sayaçta ok olmamalı")
	}
	if p, ok := retransPct(4000, 12, 4000, 12); !ok || p != 0 {
		t.Fatalf("trafiksiz %v %v", p, ok)
	}
}

type netSource struct {
	*fakeSource
	ct, ctMax, out, re uint64
	ctOK               bool
}

func (s *netSource) netStat() (uint64, uint64, bool, uint64, uint64, bool) {
	return s.ct, s.ctMax, s.ctOK, s.out, s.re, true
}

// ÜRÜN-110: conntrack doluluğu her örnekte, yeniden iletim iki okuma farkından.
func TestCollectNetStat(t *testing.T) {
	clk := newClock()
	src := &netSource{fakeSource: &fakeSource{host: Host{Hostname: "h", Threads: 2}, cpuTotal: 1000, cpuBusy: 100}, ct: 300, ctMax: 1000, ctOK: true, out: 1000, re: 5}
	c := newCollector(testOpts(clk), src, "")
	c.Collect(context.Background())
	clk.add(10 * time.Second)
	src.cpuTotal, src.out, src.re = 1400, 3000, 45
	s, ok := c.Collect(context.Background())
	if !ok || s.Stats.ConntrackPct == nil || s.Stats.Conntrack == nil || s.Stats.TCPRetrans == nil {
		t.Fatalf("alanlar bekleniyordu: %+v", s.Stats)
	}
	if *s.Stats.ConntrackPct != 30 || *s.Stats.Conntrack != 300 || *s.Stats.TCPRetrans != 2 {
		t.Fatalf("ct %v n %v re %v", *s.Stats.ConntrackPct, *s.Stats.Conntrack, *s.Stats.TCPRetrans)
	}
	src.ctOK = false
	clk.add(10 * time.Second)
	src.cpuTotal = 1800
	if s, _ := c.Collect(context.Background()); s.Stats.ConntrackPct != nil {
		t.Fatal("conntrack yokken alan boş olmalı")
	}
}

// ÜRÜN-115: arayüz başına hata/düşürme hızının en kötüsü; sayaç okunamayan
// kaynakta (eski ya da sahte) alan boş kalır, geri giden sayaç sıfır sayılır.
func TestCollectNetErrors(t *testing.T) {
	clk := newClock()
	src := &fakeSource{host: Host{Hostname: "h", Threads: 2}, cpuTotal: 1000, cpuBusy: 100,
		net: map[string]ioCounter{"eth0": {A: 1, B: 1}}}
	c := newCollector(testOpts(clk), src, "")
	c.Collect(context.Background())
	clk.add(10 * time.Second)
	src.cpuTotal = 1400
	if s, ok := c.Collect(context.Background()); !ok || s.Stats.NetErrPS != nil || s.Stats.NetDropPS != nil {
		t.Fatalf("sayaçsız kaynakta alan boş olmalı: %+v", s.Stats)
	}
	src.net = map[string]ioCounter{
		"eth0": {E: 100, D: 1000, ED: true},
		"eth1": {E: 10, D: 5000, ED: true},
	}
	clk.add(10 * time.Second)
	src.cpuTotal = 1800
	c.Collect(context.Background())
	src.net = map[string]ioCounter{
		"eth0": {E: 300, D: 1100, ED: true}, // 20/sn hata, 10/sn düşürme
		"eth1": {E: 15, D: 3000, ED: true},  // 0,5/sn hata, geri giden düşürme
	}
	clk.add(10 * time.Second)
	src.cpuTotal = 2200
	s, _ := c.Collect(context.Background())
	if s.Stats.NetErrPS == nil || *s.Stats.NetErrPS != 20 || *s.Stats.NetDropPS != 10 {
		t.Fatalf("hata/düşürme: %v %v", s.Stats.NetErrPS, s.Stats.NetDropPS)
	}
}
