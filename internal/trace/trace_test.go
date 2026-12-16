package trace

import (
	"context"
	"net"
	"runtime"
	"testing"
)

func TestAssemble(t *testing.T) {
	dst := net.ParseIP("192.0.2.9")
	hops := []Hop{{TTL: 3}, {TTL: 1, IP: "10.0.0.1", Ms: 1}, {TTL: 2, IP: "10.0.0.2"}, {TTL: 4, IP: "192.0.2.9"}, {TTL: 5, IP: "192.0.2.9"}}
	r := assemble(dst, 443, hops)
	if !r.Reached || len(r.Hops) != 4 || !r.Hops[3].Reached || r.Hops[0].TTL != 1 {
		t.Fatalf("varış: %+v", r)
	}
	// Ulaşılamadı: son yanıtlıdan sonra tek * kalır.
	hops = []Hop{{TTL: 1, IP: "10.0.0.1"}, {TTL: 2, IP: "10.0.0.2"}, {TTL: 3}, {TTL: 4}, {TTL: 5}}
	r = assemble(dst, 443, hops)
	if r.Reached || len(r.Hops) != 3 || r.Hops[2].IP != "" {
		t.Fatalf("kesik: %+v", r)
	}
	// Yönlendirici reddi: orada durur.
	hops = []Hop{{TTL: 1, IP: "10.0.0.1"}, {TTL: 2, IP: "10.0.0.2", Unreachable: true}, {TTL: 3, IP: "10.0.0.2", Unreachable: true}}
	r = assemble(dst, 443, hops)
	if r.Reached || len(r.Hops) != 2 {
		t.Fatalf("ret: %+v", r)
	}
}

func TestRunLoopback(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("yalnız linux")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	r, err := Run(context.Background(), "127.0.0.1", port)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Reached || len(r.Hops) != 1 || r.Hops[0].IP != "127.0.0.1" {
		t.Fatalf("loopback: %+v", r)
	}
	// Kapalı port (RST) da varıştır.
	ln.Close()
	r, err = Run(context.Background(), "127.0.0.1", port)
	if err != nil || !r.Reached || len(r.Hops) != 1 {
		t.Fatalf("kapalı port: %+v %v", r, err)
	}
	if _, err := Run(context.Background(), "ad", 80); err == nil {
		t.Fatal("geçersiz hedef kabul edildi")
	}
}
