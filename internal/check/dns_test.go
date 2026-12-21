package check

import (
	"context"
	"encoding/json"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/miekg/dns"
)

// dnsTestServer verilen işleyiciyle UDP DNS sunucusu açar.
func dnsTestServer(t *testing.T, addr string, h dns.HandlerFunc) string {
	t.Helper()
	pc, err := net.ListenPacket("udp", addr)
	if err != nil {
		t.Skipf("dinlenemedi %s: %v", addr, err)
	}
	srv := &dns.Server{PacketConn: pc, Handler: h}
	go srv.ActivateAndServe()
	t.Cleanup(func() { srv.Shutdown() })
	return pc.LocalAddr().String()
}

func dnsAnswer(w dns.ResponseWriter, r *dns.Msg, ad bool, rrs ...string) {
	m := new(dns.Msg)
	m.SetReply(r)
	m.AuthenticatedData = ad
	for _, s := range rrs {
		rr, _ := dns.NewRR(s)
		m.Answer = append(m.Answer, rr)
	}
	w.WriteMsg(m)
}

func TestDNSSECAndAllNS(t *testing.T) {
	// Yetkili sunucular: 127.0.0.2 ve 127.0.0.3 aynı portta.
	// Değerler test gövdesinde değişir, DNS sunucusu goroutine'inde okunur: UDP üzerinden
	// geçen sıra yarış denetleyicisine görünmez, atomik tutulur.
	auth2, auth3 := dnsVal("1.2.3.4"), dnsVal("1.2.3.4")
	authH := func(val *atomic.Value) dns.HandlerFunc {
		return func(w dns.ResponseWriter, r *dns.Msg) {
			if r.RecursionDesired {
				t.Errorf("yetkili sunucuya RD ile soruldu")
			}
			dnsAnswer(w, r, false, "www.example.test. 60 IN A "+val.Load().(string))
		}
	}
	a2 := dnsTestServer(t, "127.0.0.2:0", authH(auth2))
	_, port, _ := net.SplitHostPort(a2)
	dnsTestServer(t, "127.0.0.3:"+port, authH(auth3))
	old := dnsNSPort
	dnsNSPort, _ = strconv.Atoi(port)
	t.Cleanup(func() { dnsNSPort = old })

	var ad atomic.Bool
	ad.Store(true)
	res := dnsTestServer(t, "127.0.0.1:0", func(w dns.ResponseWriter, r *dns.Msg) {
		q := r.Question[0]
		switch {
		case q.Qtype == dns.TypeNS && q.Name == "example.test.":
			dnsAnswer(w, r, false, "example.test. 60 IN NS ns2.example.test.", "example.test. 60 IN NS ns1.example.test.")
		case q.Qtype == dns.TypeNS:
			dnsAnswer(w, r, false)
		case q.Name == "ns1.example.test." && q.Qtype == dns.TypeA:
			dnsAnswer(w, r, false, "ns1.example.test. 60 IN A 127.0.0.2")
		case q.Name == "ns2.example.test." && q.Qtype == dns.TypeA:
			dnsAnswer(w, r, false, "ns2.example.test. 60 IN A 127.0.0.3")
		case q.Name == "www.example.test.":
			opt := r.IsEdns0()
			dnsAnswer(w, r, ad.Load() && opt != nil && opt.Do(), "www.example.test. 60 IN A 1.2.3.4")
		default:
			dnsAnswer(w, r, false)
		}
	})
	host, rport, _ := net.SplitHostPort(res)
	run := func(c DNSConfig) Result {
		c.Host, c.Server, c.RecordType = "www.example.test", host, "A"
		c.Port, _ = strconv.Atoi(rport)
		raw, _ := json.Marshal(c)
		norm, err := dnsChecker{}.Normalize(raw)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return dnsChecker{}.Check(ctx, norm)
	}

	if r := run(DNSConfig{DNSSEC: true}); !r.Up {
		t.Fatalf("dnssec AD var, up beklenirdi: %s", r.Message)
	}
	ad.Store(false)
	if r := run(DNSConfig{DNSSEC: true}); r.Up || !strings.Contains(r.Message, "DNSSEC") {
		t.Fatalf("AD yok, down beklenirdi: %+v", r)
	}
	if r := run(DNSConfig{}); !r.Up {
		t.Fatalf("dnssec kapalı, up beklenirdi: %s", r.Message)
	}
	if r := run(DNSConfig{AllNS: true}); !r.Up {
		t.Fatalf("aynı yanıt, up beklenirdi: %s", r.Message)
	}
	auth3.Store("5.6.7.8")
	r := run(DNSConfig{AllNS: true})
	if r.Up || !strings.Contains(r.Message, "farklı") || !strings.Contains(r.Message, "ns2.example.test = 5.6.7.8") {
		t.Fatalf("farklı yanıt, down beklenirdi: %+v", r)
	}
}

// ÜRÜN-42: change_alert yanıt kümesinin sıra bağımsız özetini üretir.
func TestDNSChangeAlert(t *testing.T) {
	var mu sync.Mutex
	vals := []string{"1.2.3.4", "5.6.7.8"}
	set := func(v ...string) { mu.Lock(); vals = v; mu.Unlock() }
	srv := dnsTestServer(t, "127.0.0.1:0", func(w dns.ResponseWriter, r *dns.Msg) {
		mu.Lock()
		defer mu.Unlock()
		rrs := make([]string, 0, len(vals))
		for _, v := range vals {
			rrs = append(rrs, "www.example.test. 60 IN A "+v)
		}
		dnsAnswer(w, r, false, rrs...)
	})
	host, port, _ := net.SplitHostPort(srv)
	p, _ := strconv.Atoi(port)
	run := func(alert bool) Result {
		cfg, _ := json.Marshal(DNSConfig{Host: "www.example.test", Server: host, Port: p, RecordType: "A", ChangeAlert: alert})
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return dnsChecker{}.Check(ctx, cfg)
	}
	if r := run(false); !r.Up || r.Content != nil {
		t.Fatalf("kapalıyken özet olmamalı: %+v", r)
	}
	a := run(true)
	if !a.Up || a.Content == nil || a.Content.Mode != "dns:A www.example.test" || a.Content.Excerpt != "1.2.3.4, 5.6.7.8" {
		t.Fatalf("özet: %+v", a.Content)
	}
	set("5.6.7.8", "1.2.3.4") // sıra değişimi değişiklik değildir
	if b := run(true); b.Content.Hash != a.Content.Hash {
		t.Fatalf("sıra değişince özet değişmemeli")
	}
	set("1.2.3.4", "9.9.9.9")
	if c := run(true); c.Content.Hash == a.Content.Hash || c.Content.Excerpt != "1.2.3.4, 9.9.9.9" {
		t.Fatalf("değer değişince özet değişmeli: %+v", c.Content)
	}
}

// ÜRÜN-99: yayılım denetimi ek çözümleyicilerin yanıtını ana sunucuyla karşılaştırır.
func TestDNSResolvers(t *testing.T) {
	ans := func(val *atomic.Value) dns.HandlerFunc {
		return func(w dns.ResponseWriter, r *dns.Msg) {
			dnsAnswer(w, r, false, "www.example.test. 60 IN A "+val.Load().(string))
		}
	}
	mainVal, r1, r2 := dnsVal("1.2.3.4"), dnsVal("1.2.3.4"), dnsVal("1.2.3.4")
	main := dnsTestServer(t, "127.0.0.1:0", ans(mainVal))
	a1 := dnsTestServer(t, "127.0.0.1:0", ans(r1))
	a2 := dnsTestServer(t, "127.0.0.1:0", ans(r2))
	host, port, _ := net.SplitHostPort(main)
	run := func(expected string, rs ...string) Result {
		c := DNSConfig{Host: "www.example.test", Server: host, RecordType: "A", Expected: expected, Resolvers: rs}
		c.Port, _ = strconv.Atoi(port)
		raw, _ := json.Marshal(c)
		norm, err := dnsChecker{}.Normalize(raw)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return dnsChecker{}.Check(ctx, norm)
	}
	if r := run("", a1, a2); !r.Up {
		t.Fatalf("aynı yanıt, up beklenirdi: %s", r.Message)
	}
	r2.Store("5.6.7.8")
	r := run("", a1, a2)
	if r.Up || !strings.Contains(r.Message, "1/2") || !strings.Contains(r.Message, a2+" = 5.6.7.8") {
		t.Fatalf("farklı yanıt, down beklenirdi: %+v", r)
	}
	// Beklenen değer doluysa küme eşitliği değil içerik aranır.
	mainVal.Store("1.2.3.4")
	if r := run("1.2.3", a1); !r.Up {
		t.Fatalf("beklenen var, up beklenirdi: %s", r.Message)
	}
	if r := run("1.2.3", a1, a2); r.Up {
		t.Fatalf("a2 beklenen değeri içermiyor, down beklenirdi")
	}
	// Normalize: yineleme atılır, sınır ve geçersiz biçim.
	raw, _ := json.Marshal(DNSConfig{Host: "x.test", Resolvers: []string{" 1.1.1.1 ", "1.1.1.1", "", "[::1]:5353"}})
	norm, err := dnsChecker{}.Normalize(raw)
	if err != nil || DNSConfigOf(norm).Resolvers[1] != "[::1]:5353" || len(DNSConfigOf(norm).Resolvers) != 2 {
		t.Fatalf("normalize: %v %s", err, norm)
	}
	for _, bad := range [][]string{{"1.1.1.1:0"}, {"a b"}, {"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"}} {
		raw, _ := json.Marshal(DNSConfig{Host: "x.test", Resolvers: bad})
		if _, err := (dnsChecker{}).Normalize(raw); err == nil {
			t.Fatalf("geçersiz kabul edildi: %v", bad)
		}
	}
}

func dnsVal(s string) *atomic.Value {
	v := new(atomic.Value)
	v.Store(s)
	return v
}
