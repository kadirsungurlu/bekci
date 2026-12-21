package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestTailscaleCheck(t *testing.T) {
	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tskey-api-1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/api/v2/tailnet/-/devices" && r.URL.Path != "/api/v2/tailnet/ornek.com/devices" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(body))
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := tailscaleChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return tailscaleChecker{}.Check(context.Background(), raw)
	}
	ts := func(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }
	dev := func(name string, conn bool, seen, exp, extra string) string {
		c := "false"
		if conn {
			c = "true"
		}
		return `{"name":"` + name + `.tail1.ts.net","hostname":"` + name + `","connectedToControl":` + c + `,"lastSeen":"` + seen + `","expires":"` + exp + `"` + extra + `}`
	}
	long := ts(90 * 24 * time.Hour)
	base := `{"url":"` + srv.URL + `/api/v2","api_key":"Bearer tskey-api-1"`
	body = `{"devices":[` + dev("nas", true, ts(0), long, `,"tags":["tag:server"]`) + `,` + dev("tel", false, ts(-2*time.Minute), long, "") + `]}`
	if r := run(base + `}`); !r.Up || r.Message != "Tailscale çalışıyor: 2 cihaz" {
		t.Fatalf("sağlıklı: %+v", r)
	}
	body = `{"devices":[` + dev("nas", false, ts(-time.Hour), long, `,"tags":["tag:server"]`) + `,` + dev("pc", false, ts(-time.Hour), long, "") + `,` + dev("dis", false, ts(-time.Hour), long, `,"isExternal":true`) + `,` + dev("yeni", false, "", "", `,"authorized":false`) + `,` + dev("tel", true, ts(0), long, "") + `]}`
	if r := run(base + `}`); r.Up || r.Message != "Tailscale: 2/3 cihaz çevrimdışı: nas, pc" {
		t.Fatalf("çevrimdışı: %+v", r)
	}
	if r := run(base + `,"max_offline":2}`); !r.Up || r.Message != "Tailscale çalışıyor: 3 cihaz, 2 çevrimdışı" {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(base + `,"tags":"server"}`); r.Up || r.Message != "Tailscale: 1/1 cihaz çevrimdışı: nas" {
		t.Fatalf("etiket: %+v", r)
	}
	if r := run(base + `,"names":"t*"}`); !r.Up || r.Message != "Tailscale çalışıyor: 1 cihaz" {
		t.Fatalf("ad: %+v", r)
	}
	if r := run(base + `,"names":"yok"}`); r.Up || r.Message != "Tailscale: süzgece uyan cihaz yok" {
		t.Fatalf("boş süzgeç: %+v", r)
	}
	body = `{"devices":[` + dev("nas", true, ts(0), ts(48*time.Hour), "") + `,` + dev("pc", true, ts(0), ts(48*time.Hour), `,"keyExpiryDisabled":true`) + `]}`
	if r := run(base + `,"tailnet":"ornek.com"}`); !r.Up || r.Message != "Tailscale çalışıyor: 2 cihaz, 0 çevrimdışı, 1 anahtarın süresi doluyor: nas" {
		t.Fatalf("anahtar: %+v", r)
	}
	if r := run(base + `,"key_down":true}`); r.Up || r.Message != "Tailscale: 1 cihazın anahtar süresi doluyor: nas" {
		t.Fatalf("anahtar kesinti: %+v", r)
	}
	if r := run(base + `,"min_key_days":0,"key_down":true}`); !r.Up {
		t.Fatalf("anahtar kapalı: %+v", r)
	}
	if r := run(base + `,"tailnet":"baska"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("404: %+v", r)
	}
	r := run(`{"url":"` + srv.URL + `","api_key":"tskey-yanlis"}`)
	if r.Up || !strings.Contains(r.Message, "HTTP 401") || strings.Contains(r.Message, "tskey") {
		t.Fatalf("401: %+v", r)
	}
	if en := i18n.Message("en", "Tailscale: 2/3 cihaz çevrimdışı: nas, pc"); en != "Tailscale: 2/3 devices offline: nas, pc" {
		t.Fatalf("çeviri: %q", en)
	}
	raw, _ := tailscaleChecker{}.Normalize(json.RawMessage(`{"api_key":"k"}`))
	var c TailscaleConfig
	json.Unmarshal(raw, &c)
	if c.URL != tailscaleDefaultURL || c.Tailnet != "-" || c.MaxOfflineMin != 10 || c.MinKeyDays != 7 {
		t.Fatalf("varsayılanlar: %+v", c)
	}
	for _, bad := range []string{`{}`, `{"api_key":"a b"}`, `{"api_key":"k","tailnet":"a/b"}`, `{"api_key":"k","url":"ftp://x"}`, `{"api_key":"k","max_offline_min":-1}`} {
		if _, err := (tailscaleChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
}
