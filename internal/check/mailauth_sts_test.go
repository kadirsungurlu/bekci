package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMailAuthMtaStsTlsRpt(t *testing.T) {
	policies := map[string]string{
		"ok.test":      "version: STSv1\r\nmode: enforce\r\nmx: mx.ok.test\r\nmx: *.backup.test\r\nmax_age: 604800\r\n",
		"testing.test": "version: STSv1\nmode: testing\nmx: mx.testing.test\nmax_age: 86400\n",
		"nomatch.test": "version: STSv1\nmode: enforce\nmx: *.other.test\nmax_age: 86400\n",
		"badver.test":  "version: STSv2\nmode: enforce\nmx: mx.badver.test\nmax_age: 86400\n",
	}
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.URL.Query().Get("h")
		switch host {
		case "html.test":
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<html>"))
			return
		case "redir.test":
			http.Redirect(w, r, "/x", http.StatusFound)
			return
		}
		p, ok := policies[host]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte(p))
	}))
	defer ts.Close()
	oldURL, oldTr := mtaStsURL, mtaStsTransport
	mtaStsURL = func(h string) string { return ts.URL + "/.well-known/mta-sts.txt?h=" + h }
	mtaStsTransport = ts.Client().Transport
	defer func() { mtaStsURL, mtaStsTransport = oldURL, oldTr }()

	txt := map[string][]string{}
	mx := map[string]string{}
	for _, d := range []string{"ok", "testing", "nomatch", "badver", "html", "redir", "nopol", "noid", "rpt"} {
		h := d + ".test"
		txt[h] = []string{"v=spf1 -all"}
		txt["_dmarc."+h] = []string{"v=DMARC1; p=reject"}
		txt["_mta-sts."+h] = []string{"v=STSv1; id=20261218T1"}
		mx[h] = "mx." + h
	}
	txt["_mta-sts.noid.test"] = []string{"v=STSv1; id=bad-id!"}
	txt["_smtp._tls.ok.test"] = []string{"v=TLSRPTv1; rua=mailto:tls@ok.test,https://r.ok.test/x"}
	txt["_smtp._tls.rpt.test"] = []string{"v=TLSRPTv1; rua=ftp://x"}
	mx["ok.test"] = "a.backup.test"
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
		{"enforce + joker mx + tlsrpt", map[string]any{"host": "ok.test", "mta_sts": true, "tls_rpt": true, "sts_enforce": true}, true, "MTA-STS mode=enforce; TLS-RPT"},
		{"testing kabul", map[string]any{"host": "testing.test", "mta_sts": true}, true, "MTA-STS mode=testing"},
		{"testing enforce ister", map[string]any{"host": "testing.test", "mta_sts": true, "sts_enforce": true}, false, "MTA-STS mode=testing (enforce değil)"},
		{"mx uymuyor", map[string]any{"host": "nomatch.test", "mta_sts": true}, false, "MX MTA-STS politikasına uymuyor: mx.nomatch.test"},
		{"sürüm", map[string]any{"host": "badver.test", "mta_sts": true}, false, "MTA-STS politikasında version: STSv1 yok"},
		{"html", map[string]any{"host": "html.test", "mta_sts": true}, false, "MTA-STS politikası text/plain değil"},
		{"yönlendirme", map[string]any{"host": "redir.test", "mta_sts": true}, false, "MTA-STS politikası HTTP 302"},
		{"politika yok", map[string]any{"host": "nopol.test", "mta_sts": true}, false, "MTA-STS politikası HTTP 404"},
		{"id", map[string]any{"host": "noid.test", "mta_sts": true}, false, "MTA-STS kaydında id geçersiz"},
		{"kayıt yok", map[string]any{"host": "ok.test", "mta_sts": false, "tls_rpt": true}, true, "TLS-RPT"},
		{"tlsrpt yok", map[string]any{"host": "testing.test", "tls_rpt": true}, false, "TLS-RPT kaydı yok"},
		{"tlsrpt rua", map[string]any{"host": "rpt.test", "tls_rpt": true}, false, "TLS-RPT rua geçersiz"},
	}
	for _, c := range cases {
		r := run(c.cfg)
		if r.Up != c.up || !strings.Contains(r.Message, c.want) {
			t.Errorf("%s: up=%v msg=%q; beklenen up=%v %q", c.name, r.Up, r.Message, c.up, c.want)
		}
	}
}

func TestMtaStsMatch(t *testing.T) {
	for _, c := range []struct {
		p, h string
		want bool
	}{
		{"mx.a.test", "mx.a.test", true},
		{"*.a.test", "mx.a.test", true},
		{"*.a.test", "x.mx.a.test", false},
		{"*.a.test", "a.test", false},
		{"mx.a.test", "mx2.a.test", false},
	} {
		if got := mtaStsMatch(c.p, c.h); got != c.want {
			t.Errorf("%s ~ %s = %v", c.p, c.h, got)
		}
	}
	if _, err := parseMtaStsPolicy("version: STSv1\nmode: enforce\nmax_age: 99999999999\nmx: a.test\n"); err == nil {
		t.Error("max_age sınırı")
	}
	if p, err := parseMtaStsPolicy("version: STSv1\nmode: none\nmax_age: 86400\n"); err != nil || p.Mode != "none" {
		t.Errorf("none mx'siz kabul: %v", err)
	}
}
