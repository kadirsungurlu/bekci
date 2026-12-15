package check

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestIPFamilyNormalize(t *testing.T) {
	for _, typ := range []string{"tcp", "tlscert", "ping", "http"} {
		c, _ := Get(typ)
		base := map[string]any{"host": "127.0.0.1", "port": 443}
		switch typ {
		case "http":
			base = map[string]any{"url": "http://127.0.0.1/"}
		case "ping":
			base = map[string]any{"host": "127.0.0.1"}
		}
		for in, want := range map[string]string{"auto": "", "": "", "4": "4", "IPv6": "6"} {
			base["ip_family"] = in
			raw, _ := json.Marshal(base)
			n, err := c.Normalize(raw)
			if err != nil {
				t.Fatalf("%s %q: %v", typ, in, err)
			}
			var got struct {
				F *string `json:"ip_family"`
			}
			json.Unmarshal(n, &got)
			if (want == "" && got.F != nil) || (want != "" && (got.F == nil || *got.F != want)) {
				t.Errorf("%s %q: kayıt %s", typ, in, n)
			}
		}
		base["ip_family"] = "5"
		raw, _ := json.Marshal(base)
		if _, err := c.Normalize(raw); err == nil {
			t.Errorf("%s: geçersiz sürüm kabul edildi", typ)
		}
	}
	if en := i18n.Error(i18n.EN, "IP sürümü auto, 4 ya da 6 olmalı"); trLetters.MatchString(en) {
		t.Errorf("çevrilemedi: %q", en)
	}
}

// localhost hem 127.0.0.1 hem ::1'e çözülür; dinleyici yalnız 127.0.0.1'de.
func TestIPFamilyTCPHTTP(t *testing.T) {
	if addrs, _ := net.LookupHost("localhost"); !strings.Contains(strings.Join(addrs, " "), "::1") {
		t.Skip("localhost ::1'e çözülmüyor")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.Listener.Close()
	srv.Listener = ln
	srv.Start()
	defer srv.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	url := fmt.Sprintf("http://localhost:%d/", port)

	if r := run(t, "tcp", map[string]any{"host": "localhost", "port": port, "ip_family": "4"}); !r.Up {
		t.Errorf("tcp v4: %+v", r)
	}
	if r := run(t, "tcp", map[string]any{"host": "localhost", "port": port, "ip_family": "6"}); r.Up {
		t.Errorf("tcp v6 yalnız ::1 denemeliydi: %+v", r)
	}
	if r := run(t, "http", map[string]any{"url": url, "ip_family": "4"}); !r.Up {
		t.Errorf("http v4: %+v", r)
	}
	if r := run(t, "http", map[string]any{"url": url, "ip_family": "6"}); r.Up {
		t.Errorf("http v6 yalnız ::1 denemeliydi: %+v", r)
	}
	if r := run(t, "tcp", map[string]any{"host": "127.0.0.1", "port": port, "ip_family": "6"}); r.Up {
		t.Errorf("IPv4 adresi v6 zorlamada bağlanmamalı: %+v", r)
	}
}
