package metrics

import "testing"

func TestParseTCPCurrEstab(t *testing.T) {
	b := []byte("Ip: Forwarding DefaultTTL\nIp: 1 64\nTcp: RtoAlgorithm RtoMin RtoMax MaxConn ActiveOpens PassiveOpens AttemptFails EstabResets CurrEstab InSegs OutSegs RetransSegs InErrs OutRsts InCsumErrors\nTcp: 1 200 120000 -1 100 50 3 4 1234 1000 900 10 0 5 0\nUdp: InDatagrams\nUdp: 1\n")
	if v, ok := parseTCPCurrEstab(b); !ok || v != 1234 {
		t.Fatalf("CurrEstab = %d %v", v, ok)
	}
	if _, ok := parseTCPCurrEstab([]byte("Tcp: A B\nTcp: 1 2\n")); ok {
		t.Fatal("CurrEstab yokken ok")
	}
	if _, ok := parseTCPCurrEstab(nil); ok {
		t.Fatal("boşta ok")
	}
}

func TestParseSockstatTW(t *testing.T) {
	b := []byte("sockets: used 300\nTCP: inuse 25 orphan 1 tw 4321 alloc 40 mem 12\nUDP: inuse 3 mem 2\n")
	if v, ok := parseSockstatTW(b); !ok || v != 4321 {
		t.Fatalf("tw = %d %v", v, ok)
	}
	if _, ok := parseSockstatTW([]byte("TCP: inuse 1 orphan 0\n")); ok {
		t.Fatal("tw yokken ok")
	}
	if _, ok := parseSockstatTW([]byte("TCP: inuse 1 tw x\n")); ok {
		t.Fatal("sayı değilken ok")
	}
}
