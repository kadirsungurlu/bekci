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

func TestIcinga2Check(t *testing.T) {
	hosts := `{"results":[]}`
	services := `{"results":[]}`
	var lastFilter string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); !ok || u != "bekci" || p != "gizli" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/status/IcingaApplication":
			w.Write([]byte(`{"results":[{"name":"IcingaApplication","status":{"icingaapplication":{"app":{"version":"r2.14.3-1"}}}}]}`))
		case "/v1/objects/hosts":
			w.Write([]byte(hosts))
		case "/v1/objects/services":
			lastFilter = r.URL.Query().Get("filter")
			w.Write([]byte(services))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := icinga2Checker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return icinga2Checker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/v1/","username":"bekci","password":"gizli"`
	if r := run(base + `}`); !r.Up || r.Message != "Icinga 2 çalışıyor: 0 ana makine; Icinga sürümü r2.14.3-1" {
		t.Fatalf("boş: %+v", r)
	}
	if lastFilter != "service.state!=0" {
		t.Fatalf("süzgeç: %q", lastFilter)
	}
	hosts = `{"results":[{"name":"web1","attrs":{"name":"web1","state":0}}]}`
	services = `{"results":[
		{"name":"web1!disk","attrs":{"host_name":"web1","name":"disk","display_name":"Disk","state":1}},
		{"name":"web1!yedek","attrs":{"host_name":"web1","name":"yedek","state":3}}]}`
	want := "Icinga 2 çalışıyor: 1 ana makine; uyarı 1; bilinmeyen 1; Icinga sürümü r2.14.3-1"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Icinga 2 is running: 1 hosts; 1 warnings; 1 unknown; Icinga version r2.14.3-1" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"warn_down":true}`); r.Up || r.Message != "Icinga 2: 1 sorun (0 ana makine, 1 servis): web1 / Disk (WARNING)" {
		t.Fatalf("warn_down: %+v", r)
	}
	hosts = `{"results":[
		{"name":"web1","attrs":{"name":"web1","state":1,"last_reachable":true}},
		{"name":"db1","attrs":{"name":"db1","state":1,"last_reachable":false}},
		{"name":"db2","attrs":{"name":"db2","state":1,"acknowledgement":1}},
		{"name":"app1","attrs":{"name":"app1","state":0}}]}`
	services = `{"results":[
		{"name":"db1!mysql","attrs":{"host_name":"db1","name":"mysql","state":2}},
		{"name":"db2!mysql","attrs":{"host_name":"db2","name":"mysql","state":2,"downtime_depth":1}}]}`
	r := run(base + `}`)
	if r.Up || r.Message != "Icinga 2: 3 sorun (2 ana makine, 1 servis): web1 (DOWN), db1 (UNREACHABLE), db1 / mysql (CRITICAL)" {
		t.Fatalf("sorunlu: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Icinga 2: 3 problems (2 hosts, 1 services): web1 (DOWN), db1 (UNREACHABLE), db1 / mysql (CRITICAL)" {
		t.Fatalf("çeviri down: %q", en)
	}
	if r := run(base + `,"include_handled":true}`); r.Up || !strings.HasPrefix(r.Message, "Icinga 2: 5 sorun (3 ana makine, 2 servis): ") {
		t.Fatalf("include_handled: %+v", r)
	}
	if r := run(base + `,"max_down":3}`); !r.Up || r.Message != "Icinga 2 çalışıyor: 4 ana makine; sorunlu 3 (sınır 3); onaylı ya da bakımda 2; Icinga sürümü r2.14.3-1" {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(base + `,"hosts":"app*"}`); !r.Up || !strings.HasPrefix(r.Message, "Icinga 2 çalışıyor: 1 ana makine") {
		t.Fatalf("süzgeç app: %+v", r)
	}
	if r := run(base + `,"hosts":"yok"}`); r.Up || r.Message != "Icinga 2: süzgece uyan ana makine yok" {
		t.Fatalf("süzgeç yok: %+v", r)
	}
	r = run(`{"url":"` + srv.URL + `","username":"bekci","password":"yanlis"}`)
	if r.Up || !strings.Contains(r.Message, "HTTP 401") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("401: %+v", r)
	}
	if en := i18n.Message("en", r.Message); strings.Contains(en, "reddetti") {
		t.Fatalf("çeviri 401: %q", en)
	}
}

func TestIcinga2Normalize(t *testing.T) {
	n := func(cfg string) (Icinga2Config, error) {
		raw, err := icinga2Checker{}.Normalize(json.RawMessage(cfg))
		var c Icinga2Config
		if err == nil {
			json.Unmarshal(raw, &c)
		}
		return c, err
	}
	if c, err := n(`{"url":"https://icinga.ornek.com","username":"a","password":"b"}`); err != nil || c.URL != "https://icinga.ornek.com:5665" {
		t.Fatalf("port: %+v %v", c, err)
	}
	if c, err := n(`{"url":"https://ornek.com/icinga-api/v1","username":"a","password":"b"}`); err != nil || c.URL != "https://ornek.com/icinga-api" {
		t.Fatalf("yol: %+v %v", c, err)
	}
	for _, bad := range []string{
		`{"url":"","username":"a","password":"b"}`,
		`{"url":"ftp://x","username":"a","password":"b"}`,
		`{"url":"https://u:p@x","username":"a","password":"b"}`,
		`{"url":"https://x","username":"a"}`,
		`{"url":"https://x","username":"a:b","password":"b"}`,
		`{"url":"https://x","username":"a","password":"b","max_down":-1}`,
	} {
		if _, err := n(bad); err == nil {
			t.Fatalf("geçmemeliydi: %s", bad)
		}
	}
}
