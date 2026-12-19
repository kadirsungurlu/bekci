package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDNSFilterNormalize(t *testing.T) {
	n, err := (dnsFilterChecker{}).Normalize(json.RawMessage(`{"url":"http://ph.example.com/admin/","product":"pihole","username":"x","password":"p","max_list_age_h":5}`))
	if err != nil {
		t.Fatal(err)
	}
	var c DNSFilterConfig
	json.Unmarshal(n, &c)
	if c.URL != "http://ph.example.com" || c.Username != "" || c.MaxListAgeH != 0 {
		t.Errorf("%+v", c)
	}
	n, _ = (dnsFilterChecker{}).Normalize(json.RawMessage(`{"url":"https://ag.example.com:3000/"}`))
	json.Unmarshal(n, &c)
	if c.Product != "adguard" || c.URL != "https://ag.example.com:3000" {
		t.Errorf("%+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x","product":"bind"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x?a=1"}`, `{"url":"http://x","password":"p"}`, `{"url":"http://x","username":"a","password":"a\nb"}`,
		`{"url":"http://x","check_lists":true,"max_list_age_h":-1}`}
	for _, s := range bad {
		if _, err := (dnsFilterChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestDNSFilterVerdict(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	ok := dnsFilterState{Running: true, Blocking: "enabled", Version: "v1", ListsOn: true, Rules: 100, Lists: 2, Oldest: now.Add(-3 * time.Hour), OldestName: "AdGuard DNS filter"}
	mod := func(f func(*dnsFilterState)) dnsFilterState { s := ok; f(&s); return s }
	lists := DNSFilterConfig{CheckLists: true, MaxListAgeH: 24}
	cases := []struct {
		name string
		c    DNSFilterConfig
		st   dnsFilterState
		up   bool
		msg  string
	}{
		{"açık", DNSFilterConfig{}, ok, true, "AdGuard Home v1: engelleme açık"},
		{"durmuş", DNSFilterConfig{}, mod(func(s *dnsFilterState) { s.Running = false }), false, "DNS sunucusu çalışmıyor"},
		{"kapalı", DNSFilterConfig{Product: "pihole"}, mod(func(s *dnsFilterState) { s.Blocking = "disabled" }), false, "Pi-hole: engelleme kapalı"},
		{"başarısız", DNSFilterConfig{Product: "pihole"}, mod(func(s *dnsFilterState) { s.Blocking = "failed" }), false, "engelleme durumu failed"},
		{"liste açık", lists, ok, true, "engelleme açık, 100 kural"},
		{"süzme kapalı", lists, mod(func(s *dnsFilterState) { s.ListsOn = false }), false, "süzme) kapalı"},
		{"liste yok", lists, mod(func(s *dnsFilterState) { s.Lists = 0 }), false, "etkin engelleme listesi yok"},
		{"boş", lists, mod(func(s *dnsFilterState) { s.Rules = 0 }), false, "0 kural"},
		{"eski", lists, mod(func(s *dnsFilterState) { s.Oldest = now.Add(-30 * time.Hour) }), false, "AdGuard DNS filter listesi 30 saattir güncellenmedi (sınır 24)"},
		{"hiç", lists, mod(func(s *dnsFilterState) { s.Oldest = time.Time{} }), false, "hiç güncellenmedi"},
		{"yaş kapalı", DNSFilterConfig{CheckLists: true}, mod(func(s *dnsFilterState) { s.Oldest = time.Time{} }), true, "100 kural"},
	}
	for _, k := range cases {
		r := dnsFilterVerdict(k.c, k.st, now, 1)
		if r.Up != k.up || !strings.Contains(r.Message, k.msg) {
			t.Errorf("%s: %v %q", k.name, r.Up, r.Message)
		}
	}
}

func TestDNSFilterAdGuardHTTP(t *testing.T) {
	protect := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, _ := r.BasicAuth(); u != "admin" || p != "pw" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/control/status":
			json.NewEncoder(w).Encode(map[string]any{"version": "v0.107.60", "running": true, "protection_enabled": protect})
		case "/control/filtering/status":
			w.Write([]byte(`{"enabled":true,"filters":[{"name":"A","enabled":true,"rules_count":50,"last_updated":"` + time.Now().Add(-2*time.Hour).Format(time.RFC3339) + `"},{"name":"B","enabled":false}]}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		n, err := (dnsFilterChecker{}).Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return (dnsFilterChecker{}).Check(context.Background(), n)
	}
	if r := run(`{"url":"` + srv.URL + `","username":"admin","password":"pw","check_lists":true,"max_list_age_h":24}`); !r.Up || !strings.Contains(r.Message, "50 kural") {
		t.Errorf("%+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","username":"admin","password":"x"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Errorf("%+v", r)
	}
	protect = false
	if r := run(`{"url":"` + srv.URL + `","username":"admin","password":"pw"}`); r.Up || !strings.Contains(r.Message, "engelleme kapalı") {
		t.Errorf("%+v", r)
	}
}

func TestDNSFilterPiholeHTTP(t *testing.T) {
	logout := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/auth" && r.Method == http.MethodPost:
			var b struct{ Password string }
			json.NewDecoder(r.Body).Decode(&b)
			if b.Password == "totp" {
				w.WriteHeader(401)
				w.Write([]byte(`{"session":{"valid":false,"totp":true,"sid":null}}`))
				return
			}
			if b.Password != "pw" {
				w.WriteHeader(401)
				w.Write([]byte(`{"session":{"valid":false,"totp":false,"sid":null}}`))
				return
			}
			w.Write([]byte(`{"session":{"valid":true,"sid":"S1"}}`))
		case r.URL.Path == "/api/auth" && r.Method == http.MethodDelete:
			logout++
			w.WriteHeader(204)
		case r.Header.Get("X-FTL-SID") != "S1":
			w.WriteHeader(401)
		case r.URL.Path == "/api/dns/blocking":
			w.Write([]byte(`{"blocking":"disabled","timer":30}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(pw string) Result {
		n, _ := (dnsFilterChecker{}).Normalize(json.RawMessage(`{"url":"` + srv.URL + `/admin","product":"pihole","password":"` + pw + `"}`))
		return (dnsFilterChecker{}).Check(context.Background(), n)
	}
	if r := run("pw"); r.Up || !strings.Contains(r.Message, "Pi-hole: engelleme kapalı") || logout != 1 {
		t.Errorf("%+v logout=%d", r, logout)
	}
	if r := run("totp"); r.Up || !strings.Contains(r.Message, "uygulama parolası") {
		t.Errorf("%+v", r)
	}
	if r := run("yanlis"); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Errorf("%+v", r)
	}
}

// Gerçek kurulumla: BEKCI_TEST_DNSFILTER='{"url":...,"product":...}'
func TestDNSFilterLive(t *testing.T) {
	cfg := os.Getenv("BEKCI_TEST_DNSFILTER")
	if cfg == "" {
		t.Skip("BEKCI_TEST_DNSFILTER yok")
	}
	n, err := (dnsFilterChecker{}).Normalize(json.RawMessage(cfg))
	if err != nil {
		t.Fatal(err)
	}
	r := (dnsFilterChecker{}).Check(context.Background(), n)
	t.Logf("up=%v msg=%s", r.Up, r.Message)
}
