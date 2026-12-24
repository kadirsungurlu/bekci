package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNexusNormalize(t *testing.T) {
	n, err := (nexusChecker{}).Normalize(json.RawMessage(`{"url":"https://nx.example.com/","username":" mon ","password":"p","exclude":" Available CPUs , Default Admin Credentials,Available CPUs"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c NexusConfig
	json.Unmarshal(n, &c)
	if c.URL != "https://nx.example.com" || c.Username != "mon" || c.Exclude != "Available CPUs,Default Admin Credentials" {
		t.Errorf("%+v", c)
	}
	n, _ = (nexusChecker{}).Normalize(json.RawMessage(`{"url":"http://x","password":"p","exclude":"A"}`))
	c = NexusConfig{}
	json.Unmarshal(n, &c)
	if c.Password != "" || c.Exclude != "" {
		t.Errorf("kullanıcısız parola/exclude kalmamalı: %+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","username":"a:b"}`, `{"url":"http://x","username":"u","exclude":"a;b"}`}
	for _, s := range bad {
		if _, err := (nexusChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

const nexusOK = `{"Available CPUs":{"healthy":true,"message":"The host system is allocating a maximum of 4 cores to the application.","error":null,"details":null},"Blob Stores Ready":{"healthy":true,"message":"All 1 blob stores are ready","error":null},"Read-Only Detector":{"healthy":true,"message":"Nexus is writable","error":null}}`
const nexusBad = `{"Available CPUs":{"healthy":false,"message":"The host system is allocating a maximum of 2 cores to the application. A minimum of 4 is recommended.","error":null},"Blob Stores Ready":{"healthy":false,"message":"1 of 2 blob stores are not ready","error":null},"Read-Only Detector":{"healthy":true,"message":"Nexus is writable","error":null}}`

func TestNexusCheck(t *testing.T) {
	body, writable, status := nexusOK, 200, 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sub" + nexusStatusPath:
			w.WriteHeader(status)
		case "/sub" + nexusWritablePath:
			w.WriteHeader(writable)
		case "/sub" + nexusCheckPath:
			u, p, ok := r.BasicAuth()
			if !ok || u != "mon" {
				w.WriteHeader(401)
				return
			}
			if p != "pw" {
				w.WriteHeader(403)
				return
			}
			w.Write([]byte(body))
		case "/spa" + nexusStatusPath:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte("<!DOCTYPE html><html></html>"))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		n, err := (nexusChecker{}).Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return (nexusChecker{}).Check(context.Background(), n)
	}
	base := `"url":"` + srv.URL + `/sub"`
	if r := run(`{` + base + `}`); !r.Up || r.Message != "Nexus hazır" {
		t.Errorf("kimliksiz: %+v", r)
	}
	status = 503
	if r := run(`{` + base + `}`); r.Up || !strings.Contains(r.Message, "503") {
		t.Errorf("503: %+v", r)
	}
	status = 200
	if r := run(`{` + base + `,"username":"mon","password":"pw","check_writable":true}`); !r.Up || r.Message != "Nexus sağlıklı: 3 denetim, yazılabilir" {
		t.Errorf("sağlıklı: %+v", r)
	}
	writable = 503
	if r := run(`{` + base + `,"username":"mon","password":"pw","check_writable":true}`); r.Up || !strings.Contains(r.Message, "salt okunur") {
		t.Errorf("salt okunur: %+v", r)
	}
	writable = 200
	body = nexusBad
	r := run(`{` + base + `,"username":"mon","password":"pw"}`)
	if r.Up || !strings.Contains(r.Message, "Blob Stores Ready (1 of 2") || !strings.Contains(r.Message, "Available CPUs") {
		t.Errorf("sağlıksız: %+v", r)
	}
	if r := run(`{` + base + `,"username":"mon","password":"pw","exclude":"available cpus"}`); r.Up || strings.Contains(r.Message, "CPUs") {
		t.Errorf("exclude: %+v", r)
	}
	if r := run(`{` + base + `,"username":"mon","password":"x"}`); r.Up || !strings.Contains(r.Message, "nx-metrics-all") {
		t.Errorf("403: %+v", r)
	}
	if r := run(`{` + base + `,"username":"zz","password":"pw"}`); r.Up || !strings.Contains(r.Message, "401") {
		t.Errorf("401: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","username":"mon","password":"pw"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Errorf("404: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/spa"}`); r.Up || !strings.Contains(r.Message, "gibi görünmüyor") {
		t.Errorf("başka servis: %+v", r)
	}
	// SAĞLAM-40b: taze Nexus 3.86'da tavsiye denetimleri false gelir.
	body = `{"Blob Stores Ready":{"healthy":true,"message":"0/1 blob stores report issues<br>"},"Baseline Telemetry":{"healthy":false,"message":"Not acknowledged"},"Default Secret Encryption Key":{"healthy":false,"message":"Default key"}}`
	if r := run(`{` + base + `,"username":"mon","password":"pw"}`); !r.Up || r.Message != "Nexus sağlıklı: 3 denetim; tavsiye: Baseline Telemetry, Default Secret Encryption Key" {
		t.Errorf("tavsiye: %+v", r)
	}
	if r := run(`{` + base + `,"username":"mon","password":"pw","advisory_down":true}`); r.Up || !strings.Contains(r.Message, "Baseline Telemetry (Not acknowledged)") {
		t.Errorf("advisory_down: %+v", r)
	}
	body = `{"Blob Stores Quota":{"healthy":false,"message":"1/1 blob stores violating their quota<br><b>x</b>"}}`
	if r := run(`{` + base + `,"username":"mon","password":"pw"}`); r.Up || !strings.Contains(r.Message, "(1/1 blob stores violating their quota x)") {
		t.Errorf("html: %+v", r)
	}
	if n, err := (nexusChecker{}).Normalize(json.RawMessage(`{"url":"http://n:8081/#browse/browse:maven-releases"}`)); err != nil || !strings.Contains(string(n), `"url":"http://n:8081"`) {
		t.Errorf("pano adresi: %s %v", n, err)
	}
}
