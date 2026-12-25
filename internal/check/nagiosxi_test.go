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

func TestNagiosXICheck(t *testing.T) {
	hosts := `{"recordcount":0,"hoststatus":[]}`
	services := `{"recordcount":0,"servicestatus":[]}`
	status := `{"instance_id":"1","is_currently_running":"1","program_version":"4.5.9"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("apikey") != "gizli" {
			w.Write([]byte(`{"error":"Invalid API Key"}`))
			return
		}
		switch r.URL.Path {
		case "/nagiosxi/api/v1/objects/hoststatus":
			w.Write([]byte(hosts))
		case "/nagiosxi/api/v1/objects/servicestatus":
			w.Write([]byte(services))
		case "/nagiosxi/api/v1/system/status":
			w.Write([]byte(status))
		case "/dbhata/api/v1/objects/hoststatus":
			w.Header().Set("Content-Type", "text/html; charset=UTF-8")
			w.Write([]byte(`<h3>Database Error</h3>A database connection error has been detected`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := nagiosXIChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return nagiosXIChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `","api_key":"gizli"`
	// Boş liste: çekirdek veritabanına yazmıyor ya da kullanıcı hiçbir şey görmüyor.
	if r := run(base + `}`); r.Up || !strings.HasPrefix(r.Message, "Nagios XI hiç ana makine döndürmedi") {
		t.Fatalf("boş: %+v", r)
	}
	// Eski biçim (hoststatuslist, tek kayıt nesne olarak).
	hosts = `{"hoststatuslist":{"recordcount":"1","hoststatus":{"host_name":"web1","current_state":"0"}}}`
	services = `{"recordcount":3,"servicestatus":[
		{"host_name":"web1","name":"HTTP","current_state":"0"},
		{"host_name":"web1","name":"Disk","current_state":"1"},
		{"host_name":"web1","service_description":"Yedek","current_state":"3"}]}`
	want := "Nagios XI çalışıyor: 1 ana makine, 3 servis; uyarı 1; bilinmeyen 1; Nagios Core 4.5.9"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Nagios XI is running: 1 hosts, 3 services; 1 warnings; 1 unknown; Nagios Core 4.5.9" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"warn_down":true}`); r.Up || r.Message != "Nagios XI: 1 sorun (0 ana makine, 1 servis): web1 / Disk (WARNING)" {
		t.Fatalf("warn_down: %+v", r)
	}
	hosts = `{"recordcount":3,"hoststatus":[
		{"host_name":"web1","current_state":"1"},
		{"host_name":"db1","current_state":2},
		{"host_name":"db2","current_state":"1","problem_has_been_acknowledged":"1"}]}`
	services = `{"recordcount":3,"servicestatus":[
		{"host_name":"db1","name":"MySQL","current_state":"2"},
		{"host_name":"db2","name":"MySQL","current_state":"2","scheduled_downtime_depth":"1"},
		{"host_name":"web1","name":"HTTP","current_state":"0"}]}`
	r := run(base + `}`)
	if r.Up || r.Message != "Nagios XI: 3 sorun (2 ana makine, 1 servis): web1 (DOWN), db1 (UNREACHABLE), db1 / MySQL (CRITICAL)" {
		t.Fatalf("sorunlu: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "Nagios XI: 3 problems (2 hosts, 1 services): web1 (DOWN), db1 (UNREACHABLE), db1 / MySQL (CRITICAL)" {
		t.Fatalf("çeviri down: %q", en)
	}
	if r := run(base + `,"include_handled":true}`); r.Up || !strings.HasPrefix(r.Message, "Nagios XI: 5 sorun (3 ana makine, 2 servis): ") {
		t.Fatalf("include_handled: %+v", r)
	}
	if en := i18n.Message("en", "Nagios XI: 7 sorun (2 ana makine, 5 servis): a (DOWN), b (DOWN), c / x (CRITICAL), d / x (CRITICAL), e / x (CRITICAL) ve 2 sorun daha"); !strings.HasSuffix(en, "and 2 more problems") {
		t.Fatalf("çeviri 5+: %q", en)
	}
	if r := run(base + `,"max_down":3}`); !r.Up || r.Message != "Nagios XI çalışıyor: 3 ana makine, 3 servis; sorunlu 3 (sınır 3); onaylı ya da bakımda 2; Nagios Core 4.5.9" {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(base + `,"hosts":"db*"}`); r.Up || r.Message != "Nagios XI: 2 sorun (1 ana makine, 1 servis): db1 (UNREACHABLE), db1 / MySQL (CRITICAL)" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(base + `,"hosts":"yok"}`); r.Up || r.Message != "Nagios XI: süzgece uyan ana makine yok" {
		t.Fatalf("süzgeç yok: %+v", r)
	}
	// Çekirdek durmuşsa durumlar bayattır.
	hosts, services = `{"recordcount":1,"hoststatus":[{"host_name":"localhost","current_state":"0"}]}`, `{"recordcount":0,"servicestatus":[]}`
	status = `{"is_currently_running":"0"}`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "çekirdeği çalışmıyor") {
		t.Fatalf("çekirdek: %+v", r)
	}
	// NDO hiç yazmamış (gerçek kurulumda ndo.cfg parolası yanlışken ölçüldü).
	status = `{"instance_id":null,"status_update_time":null,"program_run_time":null,"is_currently_running":null}`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "NDO bağlantısı") {
		t.Fatalf("ndo: %+v", r)
	}
	// kill -9: is_currently_running 1 kalır, yaş sunucu saatiyle 6 dk.
	status = `{"is_currently_running":"1","status_update_time":"2026-12-25 12:01:59","program_start_time":"2026-12-25 12:00:00","program_run_time":"479"}`
	if r := run(base + `}`); r.Up || r.Message != "Nagios XI: Nagios çekirdeği 6 dakikadır durum yazmıyor (çökmüş ya da takılmış olabilir), durumlar güncel değil" {
		t.Fatalf("bayat: %+v", r)
	}
	status = `{"is_currently_running":"1","status_update_time":"2026-12-25 12:01:59","program_start_time":"2026-12-25 12:00:00","program_run_time":"125"}`
	if r := run(base + `}`); !r.Up {
		t.Fatalf("taze: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/nagiosxi/api/v1/","api_key":"yanlis"}`); r.Up || !strings.Contains(r.Message, "anahtarını reddetti") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("kimlik: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/dbhata","api_key":"gizli"}`); r.Up || r.Message != "Nagios XI veritabanına bağlanamıyor (MySQL/MariaDB durmuş olabilir)" {
		t.Fatalf("db: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/baska","api_key":"gizli"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("404: %+v", r)
	}
	if r := run(`{"url":"http://127.0.0.1:1","api_key":"cokgizli"}`); r.Up || strings.Contains(r.Message, "cokgizli") || strings.Contains(r.Message, "apikey") {
		t.Fatalf("sızıntı: %+v", r)
	}
}

func TestNagiosXINormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"url":"ftp://x","api_key":"a"}`, `{"url":"https://x"}`, `{"url":"https://x","api_key":"a b"}`, `{"url":"https://u:p@x","api_key":"a"}`, `{"url":"https://x","api_key":"a","max_down":-1}`, `{"url":"https://x","api_key":"a","hosts":"a*b"}`} {
		if _, err := (nagiosXIChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		}
	}
	for in, want := range map[string]string{
		"https://nagios.ornek.com":                           "https://nagios.ornek.com/nagiosxi",
		" https://nagios.ornek.com/nagiosxi/api/v1/ ":        "https://nagios.ornek.com/nagiosxi",
		"https://nagios.ornek.com/izleme/nagiosxi/index.php": "https://nagios.ornek.com/izleme/nagiosxi",
	} {
		raw, err := nagiosXIChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `","api_key":" abc ","hosts":" web1 , db* ,"}`))
		if err != nil {
			t.Fatal(err)
		}
		var c NagiosXIConfig
		json.Unmarshal(raw, &c)
		if c.URL != want || c.APIKey != "abc" || c.Hosts != "web1,db*" {
			t.Fatalf("%s: %+v", in, c)
		}
		if got := (nagiosXIChecker{}).Target(raw); got != "nagios.ornek.com" {
			t.Fatal(got)
		}
	}
}
