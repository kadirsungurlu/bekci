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

func TestLibreNMSCheck(t *testing.T) {
	devices, alerts, ctype := `[]`, `[]`, "application/json"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Auth-Token") != "tok1" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"message":"Unauthenticated."}`))
			return
		}
		w.Header().Set("Content-Type", ctype)
		switch r.URL.Path {
		case "/api/v0/devices":
			if r.URL.Query().Get("type") != "down" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Write([]byte(`{"status":"ok","devices":` + devices + `}`))
		case "/api/v0/alerts":
			if r.URL.Query().Get("state") != "1" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Write([]byte(`{"status":"ok","alerts":` + alerts + `}`))
		case "/api/v0/system":
			w.Write([]byte(`{"status":"ok","system":[{"local_ver":"25.11.0"}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := librenmsChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return librenmsChecker{}.Check(context.Background(), raw)
	}
	dev := func(host, sys, ignore, disabled string) string {
		return `{"device_id":1,"hostname":"` + host + `","sysName":"` + sys + `","ignore":` + ignore + `,"disabled":` + disabled + `}`
	}
	base := `{"url":"` + srv.URL + `/api/v0/","token":"tok1"`
	if r := run(base + `}`); !r.Up || r.Message != "LibreNMS çalışıyor: kapalı cihaz yok; LibreNMS sürümü 25.11.0" {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if en := i18n.Message("en", "LibreNMS çalışıyor: kapalı cihaz yok; LibreNMS sürümü 25.11.0"); en != "LibreNMS running: no devices down; LibreNMS version 25.11.0" {
		t.Fatalf("çeviri: %q", en)
	}
	devices = `[` + dev("sw1.lan", "sw1", "0", "0") + `,` + dev("rt1.lan", "core-rt", `"0"`, `"0"`) + `,` + dev("eski.lan", "eski", "1", "0") + `,` + dev("kapali.lan", "k", "0", "1") + `]`
	if r := run(base + `}`); r.Up || r.Message != "LibreNMS: 2 cihaz kapalı: sw1.lan, rt1.lan" {
		t.Fatalf("kapalı: %+v", r)
	}
	if r := run(base + `,"max_down":2}`); !r.Up || !strings.HasPrefix(r.Message, "LibreNMS çalışıyor: 2 cihaz kapalı") {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(base + `,"names":"core-*"}`); r.Up || r.Message != "LibreNMS: 1 cihaz kapalı: rt1.lan" {
		t.Fatalf("süzgeç sysName: %+v", r)
	}
	if r := run(base + `,"names":"baska*"}`); !r.Up {
		t.Fatalf("süzgeç dışı: %+v", r)
	}
	devices, alerts = `[]`, `[{"id":1,"severity":"critical"},{"id":2}]`
	if r := run(base + `}`); !r.Up || r.Message != "LibreNMS çalışıyor: kapalı cihaz yok; 2 açık uyarı; LibreNMS sürümü 25.11.0" {
		t.Fatalf("uyarı iletide: %+v", r)
	}
	if r := run(base + `,"alerts_down":true}`); r.Up || r.Message != "LibreNMS: 2 açık uyarı var" {
		t.Fatalf("uyarı down: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "reddedildi (HTTP 401)") {
		t.Fatalf("belirteç: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/alt","token":"tok1"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("404: %+v", r)
	}
	ctype = "text/html"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("html: %+v", r)
	}
}

func TestLibreNMSNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"url":"ftp://x","token":"a"}`, `{"url":"https://x"}`, `{"url":"https://x","token":"a b"}`, `{"url":"https://u:p@x","token":"a"}`, `{"url":"https://x","token":"a","max_down":-1}`} {
		if _, err := (librenmsChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		}
	}
	raw, err := librenmsChecker{}.Normalize(json.RawMessage(`{"url":" https://nms.ornek.com/api/v0/ ","token":" abc ","names":" a , ,b* "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c LibreNMSConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://nms.ornek.com" || c.Token != "abc" || c.Names != "a,b*" {
		t.Fatalf("%+v", c)
	}
	for _, pano := range []string{"https://nms.ornek.com/devices/state=down#a", "https://nms.ornek.com/device/device=3/tab=alerts/?x=1", "https://nms.ornek.com/overview"} {
		r2, err := (librenmsChecker{}).Normalize(json.RawMessage(`{"url":"` + pano + `","token":"a"}`))
		var c2 LibreNMSConfig
		if err == nil {
			json.Unmarshal(r2, &c2)
		}
		if err != nil || c2.URL != "https://nms.ornek.com" {
			t.Fatalf("%s: %v %q", pano, err, c2.URL)
		}
	}
	if got := (librenmsChecker{}).Target(raw); got != "nms.ornek.com" {
		t.Fatal(got)
	}
}
