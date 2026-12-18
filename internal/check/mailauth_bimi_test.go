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

func TestMailAuthBimi(t *testing.T) {
	const tiny = `<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" version="1.2" baseProfile='tiny-ps'><title>x</title></svg>`
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/logo.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			w.Write([]byte(tiny))
		case "/full.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`))
		case "/big.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			w.Write([]byte(tiny + strings.Repeat(" ", bimiMaxSVG)))
		case "/png":
			w.Header().Set("Content-Type", "image/png")
			w.Write([]byte("\x89PNG"))
		case "/vmc.pem":
			w.Header().Set("Content-Type", "application/pem-certificate-chain")
			w.Write([]byte("-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n"))
		case "/redir":
			http.Redirect(w, r, "http://example.test/x", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	old := bimiTransport
	bimiTransport = ts.Client().Transport
	defer func() { bimiTransport = old }()

	txt := map[string][]string{}
	mx := map[string]string{}
	recs := map[string]string{
		"ok":     "l=" + ts.URL + "/logo.svg",
		"vmc":    "l=" + ts.URL + "/logo.svg; a=" + ts.URL + "/vmc.pem",
		"badvmc": "l=" + ts.URL + "/logo.svg; a=" + ts.URL + "/logo.svg",
		"full":   "l=" + ts.URL + "/full.svg",
		"big":    "l=" + ts.URL + "/big.svg",
		"png":    "l=" + ts.URL + "/png",
		"http":   "l=http://x.test/logo.svg",
		"redir":  "l=" + ts.URL + "/redir",
		"nologo": "l=",
		"none":   "",
		"weak":   "l=" + ts.URL + "/logo.svg",
	}
	for d, r := range recs {
		h := d + ".test"
		txt[h] = []string{"v=spf1 -all"}
		txt["_dmarc."+h] = []string{"v=DMARC1; p=reject"}
		if d != "none" {
			txt["default._bimi."+h] = []string{"v=BIMI1; " + r}
		}
		mx[h] = "mx." + h
	}
	txt["_dmarc.weak.test"] = []string{"v=DMARC1; p=none"}
	txt["marka._bimi.none.test"] = []string{"v=BIMI1; l=" + ts.URL + "/logo.svg"}
	host, port := fakeMailAuthResolver(t, txt, mx)
	run := func(cfg map[string]any) Result {
		t.Helper()
		cfg["server"], cfg["port"], cfg["bimi"] = host, port, true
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
		{"tiny-ps", map[string]any{"host": "ok.test"}, true, "; BIMI"},
		{"vmc", map[string]any{"host": "vmc.test", "bimi_vmc": true}, true, "BIMI + VMC"},
		{"vmc zorunlu", map[string]any{"host": "ok.test", "bimi_vmc": true}, false, "BIMI kaydında VMC (a=) yok"},
		{"vmc pem değil", map[string]any{"host": "badvmc.test"}, false, "BIMI VMC PEM sertifika değil"},
		{"tiny değil", map[string]any{"host": "full.test"}, false, "BIMI logosu SVG Tiny PS değil"},
		{"büyük", map[string]any{"host": "big.test"}, false, "BIMI logosu 32 KB sınırını aşıyor"},
		{"png", map[string]any{"host": "png.test"}, false, "BIMI logosu SVG değil"},
		{"http", map[string]any{"host": "http.test"}, false, "BIMI logosu https değil"},
		{"yönlendirme http", map[string]any{"host": "redir.test"}, false, "BIMI logosu HTTP 302"},
		{"logo yok", map[string]any{"host": "nologo.test"}, false, "BIMI kaydında logo (l=) yok"},
		{"kayıt yok", map[string]any{"host": "none.test"}, false, "BIMI kaydı yok"},
		{"seçici", map[string]any{"host": "none.test", "bimi_selector": "Marka"}, true, "; BIMI"},
		{"dmarc none", map[string]any{"host": "weak.test"}, false, "BIMI için DMARC p=quarantine ya da reject gerekir"},
	}
	for _, c := range cases {
		r := run(c.cfg)
		if r.Up != c.up || !strings.Contains(r.Message, c.want) {
			t.Errorf("%s: up=%v msg=%q; beklenen up=%v %q", c.name, r.Up, r.Message, c.up, c.want)
		}
	}
	for _, s := range []string{"a.b", "x/y", "a b"} {
		raw, _ := json.Marshal(map[string]any{"host": "ok.test", "bimi_selector": s})
		if _, err := (mailAuthChecker{}).Normalize(raw); err == nil {
			t.Errorf("seçici %q kabul edildi", s)
		}
	}
}
