package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestSabnzbdNormalize(t *testing.T) {
	c := sabnzbdChecker{}
	for _, bad := range []string{`{}`, `{"url":"http://x"}`, `{"url":"ftp://x","api_key":"k"}`, `{"url":"http://u:p@x","api_key":"k"}`, `{"url":"http://x?a=1","api_key":"k"}`, `{"url":"http://x","api_key":"k","min_free_gb":-1}`, `{"url":"http://x","api_key":"a&b"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://sab:8080/sabnzbd/api/ ","api_key":" k1 "}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://sab:8080/sabnzbd"`) || !strings.Contains(string(out), `"api_key":"k1"`) {
		t.Fatalf("%s %v", out, err)
	}
	if got := c.Target(out); got != "sab:8080" {
		t.Fatalf("target %q", got)
	}
}

func TestSabnzbdCheck(t *testing.T) {
	var queue, warns string
	code := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("output") != "json" {
			w.WriteHeader(400)
			return
		}
		if r.URL.Query().Get("apikey") != "k" {
			w.Write([]byte(`{"status":false,"error":"API Key Incorrect"}`))
			return
		}
		w.WriteHeader(code)
		if r.URL.Query().Get("mode") == "warnings" {
			w.Write([]byte(warns))
			return
		}
		w.Write([]byte(queue))
	}))
	defer srv.Close()
	ok := `{"queue":{"status":"Downloading","paused":false,"diskspace1":"120.50","diskspace2":"80.25","noofslots_total":3,"speed":"12.3 M","version":"4.4.1"}}`
	paused := `{"queue":{"status":"Paused","paused":true,"diskspace1":"120.50","diskspace2":"80.25","noofslots_total":0,"version":"4.4.1"}}`
	full := `{"queue":{"status":"Idle","paused":false,"diskspace1":3.2,"diskspace2":"80","noofslots_total":0}}`
	cases := []struct {
		name, queue, warns, key string
		code                    int
		minFree                 float64
		pausedDown, up          bool
		msg                     string
	}{
		{"sorunsuz", ok, `{"warnings":[]}`, "k", 200, 10, false, true, "SABnzbd çalışıyor: SABnzbd sürüm 4.4.1; SABnzbd kuyruk 3; SABnzbd hız 12.3 M; SABnzbd boş 80.2 GB"},
		{"uyari", ok, `{"warnings":[{"text":"a"},{"text":"b"}]}`, "k", 200, 0, false, true, "SABnzbd 2 uyarı"},
		{"duraklatilmis", paused, `{}`, "k", 200, 0, false, true, "duraklatılmış"},
		{"duraklatilmis down", paused, `{}`, "k", 200, 0, true, false, "duraklatılmış"},
		{"disk", full, `{}`, "k", 200, 10, false, false, "boş alan 3.2 GB, sınır 10.0 GB"},
		{"disk kapali", full, `{}`, "k", 200, 0, false, true, "SABnzbd boş 3.2 GB"},
		{"anahtar", ok, `{}`, "yanlis", 200, 0, false, false, "reddedildi: API Key Incorrect"},
		{"degil", `[1]`, `{}`, "k", 200, 0, false, false, "okunamadı"},
		{"500", ok, `{}`, "k", 500, 0, false, false, "HTTP 500"},
	}
	for _, tc := range cases {
		queue, warns, code = tc.queue, tc.warns, tc.code
		cfg, _ := json.Marshal(SabnzbdConfig{URL: srv.URL, APIKey: tc.key, MinFreeGB: tc.minFree, PausedDown: tc.pausedDown})
		r := sabnzbdChecker{}.Check(context.Background(), cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	queue, warns, code = ok, `{"warnings":["x"]}`, 200
	cfg, _ := json.Marshal(SabnzbdConfig{URL: srv.URL, APIKey: "k", MinFreeGB: 100})
	r := sabnzbdChecker{}.Check(context.Background(), cfg)
	if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "SABnzbd free space 80.2 GB, limit 100.0 GB: SABnzbd version 4.4.1; SABnzbd queue 3") || strings.Contains(en, "uyarı") {
		t.Errorf("en: %q", en)
	}
	cfg, _ = json.Marshal(SabnzbdConfig{URL: srv.URL + "/yanlis", APIKey: "k"})
	if r := (sabnzbdChecker{}).Check(context.Background(), cfg); r.Up || !strings.Contains(r.Message, "404") {
		t.Errorf("404: %q", r.Message)
	}
}
