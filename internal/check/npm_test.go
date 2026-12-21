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

func TestNPMCheck(t *testing.T) {
	hosts, certs := "", "[]"
	versionOK := true
	twoFA := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/alt") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		switch r.URL.Path {
		case "/api/tokens":
			var b struct{ Identity, Secret string }
			json.NewDecoder(r.Body).Decode(&b)
			if r.Method != http.MethodPost || b.Identity != "izle@ornek.com" || b.Secret != "gizli" {
				w.WriteHeader(http.StatusUnauthorized)
				w.Write([]byte(`{"error":{"code":401,"message":"Invalid email or password"}}`))
				return
			}
			if twoFA {
				w.Write([]byte(`{"requires_2fa":true,"challenge_token":"x"}`))
				return
			}
			w.Write([]byte(`{"token":"jwt.abc","expires":"2030-01-01T00:00:00.000Z"}`))
			return
		case "/api/":
			if !versionOK {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.Write([]byte(`{"status":"OK","setup":true,"version":{"major":2,"minor":12,"revision":3}}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer jwt.abc" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/nginx/proxy-hosts":
			w.Write([]byte(hosts))
		case "/api/nginx/certificates":
			w.Write([]byte(certs))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := npmChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return npmChecker{}.Check(context.Background(), raw)
	}
	host := func(dom, enabled, online, cert string) string {
		return `{"id":1,"domain_names":["` + dom + `"],"enabled":` + enabled + `,"certificate_id":` + cert + `,"meta":{"nginx_online":` + online + `,"nginx_err":` + map[string]string{"true": "null", "false": `"[emerg] host not found"`}[online] + `}}`
	}
	exp := func(days int) string {
		return time.Now().Add(time.Duration(days)*24*time.Hour + time.Hour).UTC().Format("2006-01-02 15:04:05")
	}
	base := `{"url":"` + srv.URL + `/api/","email":"izle@ornek.com","password":"gizli"`
	hosts = `[` + host("a.ornek.com", "true", "true", "3") + `,` + host("b.ornek.com", "1", "true", "0") + `,` + host("eski.ornek.com", "false", "false", "0") + `]`
	certs = `[{"id":3,"nice_name":"a.ornek.com","domain_names":["a.ornek.com"],"expires_on":"` + exp(40) + `"},{"id":9,"nice_name":"kullanilmiyor","expires_on":"2020-01-01 00:00:00"}]`
	if r := run(base + `}`); !r.Up || r.Message != "Nginx Proxy Manager çalışıyor: 2 vekil; en yakın sertifika bitişi 40 gün; Nginx Proxy Manager sürümü 2.12.3" {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if en := i18n.Message("en", "Nginx Proxy Manager çalışıyor: 2 vekil; en yakın sertifika bitişi 40 gün; Nginx Proxy Manager sürümü 2.12.3"); en != "Nginx Proxy Manager running: 2 proxy hosts; nearest certificate expiry in 40 days; Nginx Proxy Manager version 2.12.3" {
		t.Fatalf("çeviri: %q", en)
	}
	versionOK = false
	certs = `[{"id":3,"nice_name":"a.ornek.com","expires_on":"` + exp(3) + `"}]`
	if r := run(base + `}`); r.Up || r.Message != "Nginx Proxy Manager: 1 sertifikanın bitişine 7 günden az var, en yakını 3 gün: a.ornek.com" {
		t.Fatalf("sertifika: %+v", r)
	}
	if en := i18n.Message("en", "Nginx Proxy Manager: 1 sertifikanın bitişine 7 günden az var, en yakını 3 gün: a.ornek.com"); en != "Nginx Proxy Manager: 1 certificates expire in less than 7 days, nearest in 3 days: a.ornek.com" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"min_cert_days":0}`); !r.Up || r.Message != "Nginx Proxy Manager çalışıyor: 2 vekil; en yakın sertifika bitişi 3 gün" {
		t.Fatalf("sertifika kapalı: %+v", r)
	}
	certs = `[{"id":3,"nice_name":"a.ornek.com","expires_on":"2020-01-01T00:00:00.000Z"}]`
	if r := run(base + `}`); r.Up || r.Message != "Nginx Proxy Manager: 1 sertifikanın süresi dolmuş: a.ornek.com" {
		t.Fatalf("dolmuş: %+v", r)
	}
	if en := i18n.Message("en", "Nginx Proxy Manager: 1 sertifikanın süresi dolmuş: a.ornek.com"); en != "Nginx Proxy Manager: 1 certificates expired: a.ornek.com" {
		t.Fatalf("çeviri: %q", en)
	}
	certs = "[]"
	hosts = `[` + host("a.ornek.com", "true", "false", "0") + `,` + host("b.ornek.com", "true", "true", "0") + `,` + host("c.test.com", "true", "false", "0") + `]`
	if r := run(base + `}`); r.Up || r.Message != "Nginx Proxy Manager: 2/3 vekil çevrimdışı: a.ornek.com ([emerg] host not found), c.test.com ([emerg] host not found)" {
		t.Fatalf("çevrimdışı: %+v", r)
	}
	if en := i18n.Message("en", "Nginx Proxy Manager: 2/3 vekil çevrimdışı: a.ornek.com, c.test.com"); en != "Nginx Proxy Manager: 2/3 proxy hosts offline: a.ornek.com, c.test.com" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"max_offline":2}`); !r.Up || r.Message != "Nginx Proxy Manager çalışıyor: 3 vekil, 2 çevrimdışı" {
		t.Fatalf("sınır: %+v", r)
	}
	if en := i18n.Message("en", "Nginx Proxy Manager çalışıyor: 3 vekil, 2 çevrimdışı"); en != "Nginx Proxy Manager running: 3 proxy hosts, 2 offline" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"names":"yok.*"}`); r.Up || r.Message != "Nginx Proxy Manager: süzgece uyan vekil yok" {
		t.Fatalf("süzgeç boş: %+v", r)
	}
	if r := run(base + `,"names":"b.*"}`); !r.Up || r.Message != "Nginx Proxy Manager çalışıyor: 1 vekil" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","email":"izle@ornek.com","password":"yanlis"}`); r.Up || !strings.Contains(r.Message, "reddedildi (HTTP 401)") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("parola: %+v", r)
	}
	twoFA = true
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "iki adımlı") {
		t.Fatalf("2fa: %+v", r)
	}
	twoFA = false
	if r := run(`{"url":"` + srv.URL + `/alt","email":"izle@ornek.com","password":"gizli"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("404: %+v", r)
	}
	hosts = `<html></html>`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("html: %+v", r)
	}
}

func TestNPMNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"url":"ftp://x","email":"a","password":"b"}`, `{"url":"https://x","email":"a"}`, `{"url":"https://x","password":"b"}`, `{"url":"https://u:p@x","email":"a","password":"b"}`, `{"url":"https://x","email":"a","password":"b","max_offline":-1}`, `{"url":"https://x","email":"a","password":"b","min_cert_days":400}`} {
		if _, err := (npmChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		}
	}
	raw, err := npmChecker{}.Normalize(json.RawMessage(`{"url":" https://npm.ornek.com:81/api ","email":" izle@ornek.com ","password":"p","names":" a , ,b* "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c NPMConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://npm.ornek.com:81" || c.Email != "izle@ornek.com" || c.Names != "a,b*" || c.MinCertDays != 7 {
		t.Fatalf("%+v", c)
	}
	raw, _ = npmChecker{}.Normalize(json.RawMessage(`{"url":"https://x","email":"a","password":"b","min_cert_days":0}`))
	json.Unmarshal(raw, &c)
	if c.MinCertDays != 0 {
		t.Fatalf("0 korunmalı: %+v", c)
	}
	if got := (npmChecker{}).Target(raw); got != "x" {
		t.Fatal(got)
	}
}
