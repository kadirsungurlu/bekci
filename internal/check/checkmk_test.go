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

func TestCheckmkCheck(t *testing.T) {
	hosts := `{"value":[]}`
	services := `{"value":[]}`
	var lastQuery string
	var lastCols []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer automation gizli" {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"title":"Unauthorized"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/mysite/check_mk/api/1.0/version":
			w.Write([]byte(`{"site":"mysite","versions":{"checkmk":"2.3.0p20"},"edition":"cre"}`))
		case "/mysite/check_mk/api/1.0/domain-types/host/collections/all":
			w.Write([]byte(hosts))
		case "/mysite/check_mk/api/1.0/domain-types/service/collections/all":
			lastQuery = r.URL.Query().Get("query")
			lastCols = r.URL.Query()["columns"]
			w.Write([]byte(services))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := checkmkChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return checkmkChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/mysite/check_mk/api/1.0/","username":"automation","password":"gizli"`
	if r := run(base + `}`); !r.Up || r.Message != "Checkmk çalışıyor: 0 ana makine; Checkmk sürümü 2.3.0p20 cre" {
		t.Fatalf("boş: %+v", r)
	}
	if lastQuery != `{"op":"!=","left":"state","right":"0"}` || len(lastCols) != 5 {
		t.Fatalf("sorgu: %q %v", lastQuery, lastCols)
	}
	hosts = `{"value":[{"id":"web1","extensions":{"name":"web1","state":0}}]}`
	services = `{"value":[
		{"id":"web1:Disk","extensions":{"host_name":"web1","description":"Disk /","state":1}},
		{"id":"web1:Yedek","extensions":{"host_name":"web1","description":"Yedek","state":3}}]}`
	want := "Checkmk çalışıyor: 1 ana makine; uyarı 1; bilinmeyen 1; Checkmk sürümü 2.3.0p20 cre"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Checkmk is running: 1 hosts; 1 warnings; 1 unknown; Checkmk version 2.3.0p20 cre" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"warn_down":true}`); r.Up || r.Message != "Checkmk: 1 sorun (0 ana makine, 1 servis): web1 / Disk / (WARN)" {
		t.Fatalf("warn_down: %+v", r)
	}
	hosts = `{"value":[
		{"id":"web1","extensions":{"name":"web1","state":1}},
		{"id":"db1","extensions":{"name":"db1","state":2}},
		{"id":"db2","extensions":{"name":"db2","state":1,"acknowledged":1}},
		{"id":"app1","extensions":{"name":"app1","state":0}}]}`
	services = `{"value":[
		{"id":"db1:MySQL","extensions":{"host_name":"db1","description":"MySQL","state":2}},
		{"id":"db2:MySQL","extensions":{"host_name":"db2","description":"MySQL","state":2,"scheduled_downtime_depth":1}}]}`
	r := run(base + `}`)
	if r.Up || r.Message != "Checkmk: 3 sorun (2 ana makine, 1 servis): web1 (DOWN), db1 (UNREACHABLE), db1 / MySQL (CRIT)" {
		t.Fatalf("sorunlu: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Checkmk: 3 problems (2 hosts, 1 services): web1 (DOWN), db1 (UNREACHABLE), db1 / MySQL (CRIT)" {
		t.Fatalf("çeviri down: %q", en)
	}
	if r := run(base + `,"include_handled":true}`); r.Up || !strings.HasPrefix(r.Message, "Checkmk: 5 sorun (3 ana makine, 2 servis): ") {
		t.Fatalf("include_handled: %+v", r)
	}
	if r := run(base + `,"max_down":3}`); !r.Up || r.Message != "Checkmk çalışıyor: 4 ana makine; sorunlu 3 (sınır 3); onaylı ya da bakımda 2; Checkmk sürümü 2.3.0p20 cre" {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(base + `,"hosts":"app*"}`); !r.Up || !strings.HasPrefix(r.Message, "Checkmk çalışıyor: 1 ana makine") {
		t.Fatalf("süzgeç app: %+v", r)
	}
	if r := run(base + `,"hosts":"yok"}`); r.Up || r.Message != "Checkmk: süzgece uyan ana makine yok" {
		t.Fatalf("süzgeç yok: %+v", r)
	}
	r = run(`{"url":"` + srv.URL + `/mysite","username":"automation","password":"yanlis"}`)
	if r.Up || !strings.Contains(r.Message, "HTTP 401") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("401: %+v", r)
	}
	if en := i18n.Message("en", r.Message); strings.Contains(en, "reddetti") {
		t.Fatalf("çeviri 401: %q", en)
	}
	r = run(`{"url":"` + srv.URL + `/baska","username":"automation","password":"gizli"}`)
	if r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("404: %+v", r)
	}
}

func TestCheckmkNormalize(t *testing.T) {
	n := func(cfg string) (CheckmkConfig, error) {
		raw, err := checkmkChecker{}.Normalize(json.RawMessage(cfg))
		var c CheckmkConfig
		if err == nil {
			json.Unmarshal(raw, &c)
		}
		return c, err
	}
	if c, err := n(`{"url":"https://cmk.ornek.com/site1/check_mk/","username":"a","password":"b"}`); err != nil || c.URL != "https://cmk.ornek.com/site1" {
		t.Fatalf("yol: %+v %v", c, err)
	}
	if c, err := n(`{"url":"http://c/cmk/check_mk/index.py?start_url=%2Fcmk%2Fcheck_mk%2Fdashboard.py#a","username":"a","password":"b"}`); err != nil || c.URL != "http://c/cmk" {
		t.Fatalf("pano adresi: %+v %v", c, err)
	}
	for _, bad := range []string{
		`{"url":"","username":"a","password":"b"}`,
		`{"url":"https://cmk.ornek.com","username":"a","password":"b"}`,
		`{"url":"ftp://x/s","username":"a","password":"b"}`,
		`{"url":"https://u:p@x/s","username":"a","password":"b"}`,
		`{"url":"https://x/s","username":"a"}`,
		`{"url":"https://x/s","username":"a b","password":"b"}`,
		`{"url":"https://x/s","username":"a","password":"b","max_down":-1}`,
	} {
		if _, err := n(bad); err == nil {
			t.Fatalf("geçmemeliydi: %s", bad)
		}
	}
}
