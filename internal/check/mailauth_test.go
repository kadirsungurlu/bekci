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

// sahte çözücü: txt ad -> kayıtlar, mx ad -> MX hedefleri.
func fakeMailAuthResolver(t *testing.T, txt map[string][]string, mx map[string]string) (string, int) {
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
		case q.Qtype == dns.TypeTXT && txt[name] != nil:
			for _, v := range txt[name] {
				m.Answer = append(m.Answer, &dns.TXT{Hdr: dns.RR_Header{Name: q.Name, Rrtype: dns.TypeTXT, Class: dns.ClassINET, Ttl: 60}, Txt: []string{v}})
			}
		case q.Qtype == dns.TypeMX && mx[name] != "":
			rr, _ := dns.NewRR(q.Name + " 60 IN MX 10 " + mx[name] + ".")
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

func TestMailAuth(t *testing.T) {
	txt := map[string][]string{
		"ok.test":                {"google-site-verification=x", "v=spf1 include:_spf.prov.test mx -all"},
		"_spf.prov.test":         {"v=spf1 ip4:192.0.2.0/24 include:_n.prov.test ~all"},
		"_n.prov.test":           {"v=spf1 a ip6:2001:db8::/32 ~all"},
		"_dmarc.ok.test":         {"v=DMARC1; p=reject; rua=mailto:d@ok.test"},
		"s1._domainkey.ok.test":  {"v=DKIM1; k=rsa; p=MIGfMA0"},
		"old._domainkey.ok.test": {"v=DKIM1; p="},
		"none.test":              {"v=spf1 +all"},
		"_dmarc.none.test":       {"v=DMARC1; p=none"},
		"two.test":               {"v=spf1 -all", "v=spf1 mx -all"},
		"many.test":              {"v=spf1 include:i1.test include:i2.test include:i3.test include:i4.test include:i5.test include:i6.test -all"},
		"loop.test":              {"v=spf1 include:loop2.test -all"},
		"loop2.test":             {"v=spf1 include:loop.test -all"},
		"missing.test":           {"v=spf1 include:nospf.test -all"},
		"_dmarc.many.test":       {"v=DMARC1;p=quarantine"},
	}
	for _, i := range []string{"i1", "i2", "i3", "i4", "i5", "i6"} {
		txt[i+".test"] = []string{"v=spf1 a mx -all"}
	}
	mx := map[string]string{"ok.test": "mx.ok.test", "none.test": "mx.none.test"}
	host, port := fakeMailAuthResolver(t, txt, mx)
	run := func(cfg map[string]any) Result {
		t.Helper()
		cfg["server"], cfg["port"] = host, port
		raw, _ := json.Marshal(cfg)
		norm, err := mailAuthChecker{}.Normalize(raw)
		if err != nil {
			t.Fatalf("normalize: %v", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		r := mailAuthChecker{}.Check(ctx, norm)
		assertEnglish(t, r.Message)
		return r
	}
	cases := []struct {
		name string
		cfg  map[string]any
		up   bool
		want string
	}{
		{"geçerli", map[string]any{"host": "OK.test.", "selectors": "s1"}, true, "SPF geçerli (4 arama); DMARC p=reject; DKIM 1 seçici; MX 1"},
		{"iptal dkim + yok", map[string]any{"host": "ok.test", "selectors": "old, yok"}, false, "DKIM anahtarı iptal edilmiş: old; DKIM kaydı yok: yok"},
		{"+all, p=none kabul", map[string]any{"host": "none.test"}, false, "SPF +all herkese izin veriyor"},
		{"p=none çalışmıyor", map[string]any{"host": "none.test", "dmarc_none": true}, false, "DMARC p=none (koruma yok)"},
		{"iki spf, dmarc yok, mx yok", map[string]any{"host": "two.test"}, false, "Birden çok SPF kaydı (2); DMARC kaydı yok; MX kaydı yok"},
		{"10 arama sınırı", map[string]any{"host": "many.test", "no_mx": true}, false, "SPF 10 DNS arama sınırını aşıyor (18)"},
		{"döngü", map[string]any{"host": "loop.test", "no_mx": true}, false, "SPF include döngüsü: loop.test"},
		{"include spfsiz", map[string]any{"host": "missing.test", "no_mx": true}, false, "SPF include alan adında SPF kaydı yok: nospf.test"},
		{"hiç kayıt yok", map[string]any{"host": "bos.test"}, false, "SPF kaydı yok; DMARC kaydı yok; MX kaydı yok"},
	}
	for _, c := range cases {
		r := run(c.cfg)
		if r.Up != c.up || !strings.Contains(r.Message, c.want) {
			t.Errorf("%s: up=%v msg=%q; beklenen up=%v %q", c.name, r.Up, r.Message, c.up, c.want)
		}
	}
	if i18n.Message(i18n.EN, "SPF kaydı yok; DMARC p=none") != "No SPF record; DMARC p=none" {
		t.Errorf("en: %q", i18n.Message(i18n.EN, "SPF kaydı yok; DMARC p=none"))
	}
}

func TestMailAuthNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"host":"localhost"}`, `{"host":"a b.test"}`, `{"host":"x.test","selectors":"a/b"}`, `{"host":"x.test","port":70000}`} {
		if _, err := (mailAuthChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edilmemeliydi: %s", bad)
		}
	}
}
