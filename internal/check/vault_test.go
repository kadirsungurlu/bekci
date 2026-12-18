package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVaultNormalize(t *testing.T) {
	ok := []string{`{"url":"https://v.example.com:8200/"}`, `{"url":"http://10.0.0.1:8200"}`}
	for _, s := range ok {
		if _, err := (vaultChecker{}).Normalize(json.RawMessage(s)); err != nil {
			t.Errorf("%s: %v", s, err)
		}
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"https://x/v1/sys"}`, `{"url":"https://u:p@x"}`, `{"url":"https://x?a=1"}`}
	for _, s := range bad {
		if _, err := (vaultChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestVaultVerdict(t *testing.T) {
	tr, fa := true, false
	cases := []struct {
		name   string
		active bool
		h      vaultHealth
		up     bool
		msg    string
	}{
		{"etkin", true, vaultHealth{Initialized: &tr, Version: "1.18.0"}, true, "etkin"},
		{"mühürlü", false, vaultHealth{Initialized: &tr, Sealed: true}, false, "mühürlü"},
		{"başlatılmamış", false, vaultHealth{Initialized: &fa, Sealed: true}, false, "başlatılmamış"},
		{"yedek serbest", false, vaultHealth{Initialized: &tr, Standby: true}, true, "yedek"},
		{"yedek etkin istenir", true, vaultHealth{Initialized: &tr, Standby: true}, false, "etkin düğüm bekleniyordu"},
		{"başarım yedeği", true, vaultHealth{Initialized: &tr, Standby: true, PerfStandby: true}, false, "başarım yedeği"},
		{"dr ikincil", false, vaultHealth{Initialized: &tr, DRMode: "secondary"}, true, "DR ikincil"},
		{"dr kapalı", true, vaultHealth{Initialized: &tr, DRMode: "disabled"}, true, "etkin"},
	}
	for _, c := range cases {
		r := vaultVerdict(VaultConfig{RequireActive: c.active}, c.h, 1)
		if r.Up != c.up || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: up=%v %q", c.name, r.Up, r.Message)
		}
	}
}

// Vault yedek ve mühürlü durumda 200 dışı kod döner; karar gövdeden verilmeli.
func TestVaultCheckStatusCodes(t *testing.T) {
	cases := []struct {
		code int
		body string
		up   bool
	}{
		{200, `{"initialized":true,"sealed":false,"standby":false,"version":"1.18.0","cluster_name":"vault-a"}`, true},
		{429, `{"initialized":true,"sealed":false,"standby":true,"version":"1.18.0"}`, true},
		{503, `{"initialized":true,"sealed":true,"standby":true,"version":"1.18.0"}`, false},
		{501, `{"initialized":false,"sealed":true}`, false},
		{200, `<html>ok</html>`, false},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/sys/health" {
				w.WriteHeader(404)
				return
			}
			w.WriteHeader(c.code)
			w.Write([]byte(c.body))
		}))
		raw, err := (vaultChecker{}).Normalize(json.RawMessage(`{"url":"` + srv.URL + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		r := (vaultChecker{}).Check(context.Background(), raw)
		srv.Close()
		if r.Up != c.up {
			t.Errorf("%d %s: up=%v %q", c.code, c.body, r.Up, r.Message)
		}
	}
}
