package check

import (
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/miekg/dns"
)

// sahte çözücü: kayıtlar ad -> A değeri; "servfail." ile biten adlar SERVFAIL.
func fakeRBLResolver(t *testing.T, recs map[string]string, mx map[string]string) (string, int) {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &dns.Server{PacketConn: pc, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, r *dns.Msg) {
		m := new(dns.Msg)
		m.SetReply(r)
		q := r.Question[0]
		name := strings.TrimSuffix(q.Name, ".")
		switch {
		case strings.HasSuffix(name, "servfail.test"):
			m.Rcode = dns.RcodeServerFailure
		case q.Qtype == dns.TypeMX && mx[name] != "":
			rr, _ := dns.NewRR(q.Name + " 60 IN MX 10 " + mx[name] + ".")
			m.Answer = append(m.Answer, rr)
		case q.Qtype == dns.TypeA && recs[name] != "":
			rr, _ := dns.NewRR(q.Name + " 60 IN A " + recs[name])
			m.Answer = append(m.Answer, rr)
		default:
			m.Rcode = dns.RcodeNameError
		}
		w.WriteMsg(m)
	})}
	go srv.ActivateAndServe()
	t.Cleanup(func() { srv.Shutdown() })
	a := pc.LocalAddr().(*net.UDPAddr)
	return a.IP.String(), a.Port
}

func runRBL(t *testing.T, cfg map[string]any) Result {
	t.Helper()
	raw, _ := json.Marshal(cfg)
	norm, err := rblChecker{}.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return rblChecker{}.Check(ctx, norm)
}

func TestRBL(t *testing.T) {
	host, port := fakeRBLResolver(t, map[string]string{
		"2.0.0.127.bl.test":   "127.0.0.2",       // listede
		"2.0.0.127.zen.test":  "127.255.255.254", // Spamhaus hata kodu
		"example.test":        "192.0.2.10",
		"mx.example.test":     "192.0.2.20",
		"20.2.0.192.bl.test":  "127.0.0.4",
		"10.2.0.192.bl.test":  "",
		"10.2.0.192.zen.test": "",
	}, map[string]string{"example.test": "mx.example.test"})
	base := func(h, lists string) map[string]any {
		return map[string]any{"host": h, "lists": lists, "server": host, "port": port}
	}

	r := runRBL(t, base("127.0.0.2", "bl.test, zen.test\nok.test"))
	if r.Up || !strings.Contains(r.Message, "127.0.0.2: bl.test") || strings.Contains(r.Message, "zen.test") {
		t.Fatalf("listede beklendi: up=%v %q", r.Up, r.Message)
	}
	assertEnglish(t, r.Message)

	// Alan adı: A + MX IP'leri; MX IP'si listede.
	r = runRBL(t, base("example.test", "bl.test"))
	if r.Up || !strings.Contains(r.Message, "192.0.2.20: bl.test") || strings.Contains(r.Message, "192.0.2.10") {
		t.Fatalf("MX listede beklendi: up=%v %q", r.Up, r.Message)
	}

	// Temiz IP; bir liste hata kodu, biri SERVFAIL -> up, sorgulanamayan anılır.
	r = runRBL(t, base("127.0.0.3", "bl.test\nzen.test\nx.servfail.test"))
	if !r.Up || !strings.Contains(r.Message, "sorgulanamayan: x.servfail.test") {
		t.Fatalf("temiz beklendi: up=%v %q", r.Up, r.Message)
	}
	assertEnglish(t, r.Message)
	r = runRBL(t, base("127.0.0.2", "zen.test"))
	if r.Up || !strings.Contains(r.Message, "Hiçbir liste") {
		t.Fatalf("hepsi sorgulanamadı beklendi: up=%v %q", r.Up, r.Message)
	}
	assertEnglish(t, r.Message)

	// A/MX yok.
	r = runRBL(t, base("yok.test", "bl.test"))
	if r.Up || !strings.Contains(r.Message, "A ya da MX") {
		t.Fatalf("kayıt yok beklendi: %q", r.Message)
	}
	assertEnglish(t, r.Message)
}

func TestRBLNormalize(t *testing.T) {
	bad := []map[string]any{
		{},
		{"host": "http://x.com/"},
		{"host": "1.2.3.4", "lists": "nodot"},
		{"host": "1.2.3.4", "port": 70000},
	}
	for _, c := range bad {
		raw, _ := json.Marshal(c)
		if _, err := (rblChecker{}).Normalize(raw); err == nil {
			t.Errorf("hata beklendi: %v", c)
		} else if en := i18n.Error(i18n.EN, err.Error()); trLetters.MatchString(en) {
			t.Errorf("çevrilmedi: %q", en)
		}
	}
	raw, _ := json.Marshal(map[string]any{"host": "Mail.Example.com.", "lists": "A.test; b.test,a.test"})
	out, err := rblChecker{}.Normalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	var c RBLConfig
	json.Unmarshal(out, &c)
	if c.Host != "Mail.Example.com" || c.Lists != "a.test\nb.test" || c.Port != 53 {
		t.Fatalf("normalize: %+v", c)
	}
	if got := (rblChecker{}).Target(out); got != "Mail.Example.com (2 RBL)" {
		t.Fatalf("target %q", got)
	}
	raw, _ = json.Marshal(map[string]any{"host": "::1"})
	out, _ = rblChecker{}.Normalize(raw)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if r := (rblChecker{}).Check(ctx, out); r.Up || !strings.Contains(r.Message, "IPv4") {
		t.Fatalf("ipv6 red beklendi: %q", r.Message)
	}
}
