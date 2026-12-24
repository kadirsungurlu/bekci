package check

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/miekg/dns"
)

// Çözücü engellenen listeye düz NXDOMAIN dönerse (8.8.8.8 + Spamhaus) liste
// "temiz" sayılmaz: 127.0.0.2'yi listelemeyen liste sorgulanamadı sayılır.
func TestRBLTestKaydi(t *testing.T) {
	host, port := fakeRBLResolver(t, map[string]string{
		"2.0.0.127.bl.test":    "127.0.0.2",
		"4.3.2.1.sessiz2.test": "127.0.0.2", // test kaydı yok ama gerçek bulgu var
	}, nil)
	run := func(h, lists string) Result {
		return runRBL(t, map[string]any{"host": h, "lists": lists, "server": host, "port": port})
	}
	r := run("1.2.3.4", "sessiz.test")
	if r.Up || !strings.Contains(r.Message, "Hiçbir liste sorgulanamadı") {
		t.Fatalf("engellenen tek liste: %+v", r)
	}
	r = run("1.2.3.4", "sessiz.test, bl.test")
	if !r.Up || r.Message != "Listede değil (1 IP, 1 liste); sorgulanamayan: sessiz.test" {
		t.Fatalf("biri engelli: %+v", r)
	}
	r = run("1.2.3.4", "sessiz2.test, bl.test")
	if r.Up || !strings.Contains(r.Message, "1.2.3.4: sessiz2.test") {
		t.Fatalf("gerçek bulgu geçerli kalmalı: %+v", r)
	}
}

// Tek UDP paketinin kaybı sonucu bozmaz.
func TestDNSYenidenDener(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var n atomic.Int32
	srv := &dns.Server{PacketConn: pc, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, r *dns.Msg) {
		if n.Add(1) == 1 {
			return // ilk paket kaybolur
		}
		m := new(dns.Msg)
		m.SetReply(r)
		rr, _ := dns.NewRR(r.Question[0].Name + " 60 IN A 192.0.2.1")
		m.Answer = append(m.Answer, rr)
		w.WriteMsg(m)
	})}
	go srv.ActivateAndServe()
	defer srv.Shutdown()
	rrs, err := rblQuery{addr: pc.LocalAddr().String(), timeout: 10e9}.ask(t.Context(), "a.test", dns.TypeA)
	if err != nil || len(rrs) != 1 || n.Load() != 2 {
		t.Fatalf("rrs=%v err=%v n=%d", rrs, err, n.Load())
	}
}

func TestMailAuthKurulusDmarc(t *testing.T) {
	txt := map[string][]string{
		"posta.ornek.com":        {"v=spf1 include:_s.ornek.com -all redirect=yok.ornek.com"},
		"_s.ornek.com":           {"v=spf1 ip4:192.0.2.1 -all"},
		"_dmarc.ornek.com":       {"v=DMARC1; p=reject"},
		"alt.sp.com":             {"v=spf1 -all"},
		"_dmarc.sp.com":          {"v=DMARC1; p=reject; sp=none"},
		"yok.kayitsiz.com":       {"v=spf1 -all"},
		"kendi.ornek.com":        {"v=spf1 -all"},
		"_dmarc.kendi.ornek.com": {"v=DMARC1; p=quarantine"},
	}
	host, port := fakeMailAuthResolver(t, txt, nil)
	for _, tc := range []struct {
		host string
		none bool
		up   bool
		want string
	}{
		{"posta.ornek.com", false, true, "SPF geçerli (1 arama); DMARC p=reject (ornek.com)"},
		{"alt.sp.com", false, true, "DMARC p=none (sp.com)"},
		{"alt.sp.com", true, false, "DMARC p=none (koruma yok)"},
		{"yok.kayitsiz.com", false, false, "DMARC kaydı yok"},
		{"kendi.ornek.com", false, true, "DMARC p=quarantine"},
	} {
		raw := mustJSON(map[string]any{"host": tc.host, "dmarc_none": tc.none, "no_mx": true, "server": host, "port": port})
		r := mailAuthChecker{}.Check(t.Context(), raw)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s: %+v", tc.host, r)
		}
		assertEnglish(t, r.Message)
	}
}

func TestStatuspageBilesenGrubu(t *testing.T) {
	body := `{"status":{"indicator":"none","description":"ok"},"components":[
	 {"id":"g1","name":"NYC1","status":"operational","group":true},
	 {"id":"g2","name":"FRA1","status":"partial_outage","group":true},
	 {"id":"a","name":"Droplets","status":"operational","group_id":"g1"},
	 {"id":"b","name":"Droplets","status":"partial_outage","group_id":"g2"}]}`
	u := spServer(t, body)
	for comp, want := range map[string]string{
		"droplets":        "Bileşen FRA1 / Droplets: partial_outage",
		"NYC1 / Droplets": "Bileşen Droplets: operational",
		"fra1 / droplets": "Bileşen Droplets: partial_outage",
	} {
		r := spRun(t, map[string]string{"url": u, "component": comp})
		if r.Up != strings.Contains(want, "operational") || !strings.HasPrefix(r.Message, want) {
			t.Errorf("%s: %+v", comp, r)
		}
	}
}

// githubstatus.com -> www.githubstatus.com yönlendirmesi yolu düşürür.
func TestStatuspageYolDusurenYonlendirme(t *testing.T) {
	hedef := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/summary.json" {
			w.Write([]byte("<html>"))
			return
		}
		w.Write([]byte(`{"status":{"indicator":"none","description":"iyi"}}`))
	}))
	defer hedef.Close()
	ilk := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, hedef.URL+"/", http.StatusMovedPermanently)
	}))
	defer ilk.Close()
	if r := spRun(t, map[string]string{"url": ilk.URL}); !r.Up {
		t.Fatalf("%+v", r)
	}
}

func TestStatuspageAdres(t *testing.T) {
	const s = "/api/v2/summary.json"
	for in, want := range map[string]string{
		"https://d.com/history?page=2":       "https://d.com" + s,
		"https://d.com/incidents/ab12#x":     "https://d.com" + s,
		"https://d.com/uptime":               "https://d.com" + s,
		"https://d.com/api/v2":               "https://d.com" + s,
		"https://b.com/durum/history":        "https://b.com/durum/history" + s,
		"https://b.com/durum/ana/gecmis":     "https://b.com/durum/ana" + s,
		"https://b.com/durum/ana" + s + "#a": "https://b.com/durum/ana" + s,
	} {
		if got, err := statuspageURL(in); err != nil || got != want {
			t.Errorf("%s: %q %v", in, got, err)
		}
	}
}
