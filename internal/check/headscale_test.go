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

func TestHeadscaleCheck(t *testing.T) {
	body, ctype := "", "application/json"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer hskey.1" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte("Unauthorized"))
			return
		}
		if r.URL.Path != "/api/v1/node" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", ctype)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := headscaleChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return headscaleChecker{}.Check(context.Background(), raw)
	}
	past := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	node := func(name, user string, online bool, exp string) string {
		e := `null`
		if exp != "" {
			e = `"` + exp + `"`
		}
		o := "false"
		if online {
			o = "true"
		}
		return `{"id":"1","name":"h-` + name + `","givenName":"` + name + `","user":{"id":"1","name":"` + user + `"},"online":` + o + `,"expiry":` + e + `}`
	}
	base := `{"url":"` + srv.URL + `/api/v1","api_key":"Bearer hskey.1"`
	body = `{"nodes":[` + node("nas", "ev", true, "0001-01-01T00:00:00Z") + `,` + node("tel", "ev", true, "") + `]}`
	if r := run(base + `}`); !r.Up || r.Message != "Headscale çalışıyor: 2 düğüm" {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if en := i18n.Message("en", "Headscale: 2/4 düğüm çevrimdışı: a, b"); en != "Headscale: 2/4 nodes offline: a, b" {
		t.Fatalf("çeviri: %q", en)
	}
	body = `{"nodes":[` + node("nas", "ev", false, "") + `,` + node("pc", "is", false, "") + `,` + node("eski", "ev", false, past) + `,` + node("tel", "ev", true, "") + `]}`
	if r := run(base + `}`); r.Up || r.Message != "Headscale: 2/4 düğüm çevrimdışı: nas, pc" {
		t.Fatalf("çevrimdışı: %+v", r)
	}
	if r := run(base + `,"max_offline":2}`); !r.Up || r.Message != "Headscale çalışıyor: 4 düğüm, 2 çevrimdışı, 1 süresi dolmuş" {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(base + `,"max_offline":2,"expired_down":true}`); r.Up || !strings.Contains(r.Message, "eski (expired)") {
		t.Fatalf("süresi dolmuş: %+v", r)
	}
	if en := i18n.Message("en", "Headscale çalışıyor: 4 düğüm, 2 çevrimdışı, 1 süresi dolmuş"); en != "Headscale running: 4 nodes, 2 offline, 1 expired" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"users":"ev","names":"t*,nas"}`); r.Up || r.Message != "Headscale: 1/2 düğüm çevrimdışı: nas" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(base + `,"names":"yok"}`); r.Up || r.Message != "Headscale: süzgece uyan düğüm yok" {
		t.Fatalf("süzgeç boş: %+v", r)
	}
	body = `{"nodes":[]}`
	if r := run(base + `}`); !r.Up || r.Message != "Headscale çalışıyor: 0 düğüm" {
		t.Fatalf("boş: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","api_key":"yanlis"}`); r.Up || !strings.Contains(r.Message, "reddedildi (HTTP 401)") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("anahtar: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/alt","api_key":"hskey.1"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("404: %+v", r)
	}
	body = `{"x":1}`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("alan yok: %+v", r)
	}
	ctype, body = "text/html", "<html></html>"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("html: %+v", r)
	}
}

func TestHeadscaleNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"url":"ftp://x","api_key":"a"}`, `{"url":"https://x"}`, `{"url":"https://x","api_key":"a b"}`, `{"url":"https://u:p@x","api_key":"a"}`, `{"url":"https://x","api_key":"a","max_offline":-1}`} {
		if _, err := (headscaleChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		}
	}
	raw, err := headscaleChecker{}.Normalize(json.RawMessage(`{"url":" https://hs.ornek.com/api/v1/node ","api_key":"Bearer k.1","names":" a , ,b* ","users":"ev"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c HeadscaleConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://hs.ornek.com" || c.APIKey != "k.1" || c.Names != "a,b*" || c.Users != "ev" {
		t.Fatalf("%+v", c)
	}
	if got := (headscaleChecker{}).Target(raw); got != "hs.ornek.com" {
		t.Fatal(got)
	}
}
