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

func TestUniFiCheck(t *testing.T) {
	prefix := "/proxy/network/integration/v1"
	sites := `{"offset":0,"limit":200,"count":1,"totalCount":1,"data":[{"id":"s1","internalReference":"default","name":"Default"}]}`
	devs := map[string]string{"s1": `{"count":0,"totalCount":0,"data":[]}`}
	ctype := "application/json"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-KEY") != "anahtar" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !strings.HasPrefix(r.URL.Path, prefix+"/") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		p := strings.TrimPrefix(r.URL.Path, prefix)
		w.Header().Set("Content-Type", ctype)
		switch {
		case p == "/sites":
			w.Write([]byte(sites))
		case p == "/info":
			w.Write([]byte(`{"applicationVersion":"9.1.120"}`))
		case strings.HasPrefix(p, "/sites/") && strings.HasSuffix(p, "/devices"):
			id := strings.TrimSuffix(strings.TrimPrefix(p, "/sites/"), "/devices")
			if r.URL.Query().Get("offset") == "1" && id == "s2" {
				w.Write([]byte(`{"count":1,"totalCount":2,"data":[{"name":"AP-Depo","state":"OFFLINE"}]}`))
				return
			}
			w.Write([]byte(devs[id]))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := unifiChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return unifiChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/","api_key":"anahtar"`
	if r := run(base + `}`); !r.Up || r.Message != "UniFi çalışıyor: 1 site, 0 cihaz; UniFi Network sürümü 9.1.120" {
		t.Fatalf("boş: %+v", r)
	}
	devs["s1"] = `{"count":3,"totalCount":3,"data":[{"name":"USW-24","state":"ONLINE"},{"name":"U6-Pro","state":"UPDATING"},{"name":"Yeni","state":"PENDING_ADOPTION"}]}`
	want := "UniFi çalışıyor: 1 site, 2 cihaz; UniFi Network sürümü 9.1.120"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if en := i18n.Message("en", want); en != "UniFi is running: 1 sites, 2 devices; UniFi Network version 9.1.120" {
		t.Fatalf("çeviri: %q", en)
	}
	devs["s1"] = `{"count":3,"totalCount":3,"data":[{"name":"USW-24","state":"ONLINE"},{"name":"U6-Pro","state":"OFFLINE"},{"name":"","macAddress":"aa:bb","state":"CONNECTION_INTERRUPTED"}]}`
	r := run(base + `}`)
	if r.Up || r.Message != "UniFi: 2/3 cihaz çevrimdışı: U6-Pro (OFFLINE), aa:bb (CONNECTION_INTERRUPTED)" {
		t.Fatalf("sorunlu: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "UniFi: 2/3 devices offline: U6-Pro (OFFLINE), aa:bb (CONNECTION_INTERRUPTED)" {
		t.Fatalf("çeviri down: %q", en)
	}
	if r := run(base + `,"max_offline":2}`); !r.Up || !strings.HasPrefix(r.Message, "UniFi çalışıyor: 1 site, 3 cihaz; çevrimdışı 2 (sınır 2)") {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(base + `,"devices":"USW*"}`); !r.Up || !strings.HasPrefix(r.Message, "UniFi çalışıyor: 1 site, 1 cihaz") {
		t.Fatalf("cihaz süzgeci: %+v", r)
	}
	if r := run(base + `,"devices":"yok"}`); r.Up || r.Message != "UniFi: süzgece uyan cihaz yok" {
		t.Fatalf("cihaz süzgeci boş: %+v", r)
	}
	// iki site, sayfalama, site adı iletide
	sites = `{"count":2,"totalCount":2,"data":[{"id":"s1","internalReference":"default","name":"Merkez"},{"id":"s2","internalReference":"depo","name":"Depo"}]}`
	devs["s1"] = `{"count":1,"totalCount":1,"data":[{"name":"USW-24","state":"ONLINE"}]}`
	devs["s2"] = `{"count":1,"totalCount":2,"data":[{"name":"AP-Kapi","state":"ONLINE"}]}`
	if r := run(base + `}`); r.Up || r.Message != "UniFi: 1/3 cihaz çevrimdışı: Depo/AP-Depo (OFFLINE)" {
		t.Fatalf("iki site: %+v", r)
	}
	if r := run(base + `,"sites":"default"}`); !r.Up || !strings.HasPrefix(r.Message, "UniFi çalışıyor: 1 site, 1 cihaz") {
		t.Fatalf("site süzgeci: %+v", r)
	}
	if r := run(base + `,"sites":"yok"}`); r.Up || r.Message != "UniFi: süzgece uyan site yok" {
		t.Fatalf("site süzgeci boş: %+v", r)
	}
	// kendi barındırılan uygulama: /integration/v1
	prefix = "/integration/v1"
	if r := run(base + `,"sites":"Merkez"}`); !r.Up {
		t.Fatalf("kendi barındırılan: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","api_key":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Fatalf("kimlik: %+v", r)
	}
	sites = `{"rows":[]}`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("biçim: %+v", r)
	}
	ctype = "text/html"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("html: %+v", r)
	}
	prefix = "/baska"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("404: %+v", r)
	}
}

// Network 10.6.111 https portuna http:// ile gidilince Tomcat 400 döner.
func TestUniFiHTTPSPortu(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()
	r := unifiChecker{}.Check(context.Background(), json.RawMessage(`{"url":"`+srv.URL+`","api_key":"a"}`))
	if r.Up || !strings.Contains(r.Message, "https://") {
		t.Fatalf("%+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "UniFi rejected the request (HTTP 400)") {
		t.Fatalf("çeviri: %q", en)
	}
}

func TestUniFiNormalize(t *testing.T) {
	for _, u := range []string{"https://u:8443/manage/default/dashboard?a=1#b", "https://u:8443/network/default/devices", "https://u:8443/proxy/network"} {
		raw, err := unifiChecker{}.Normalize(json.RawMessage(`{"url":"` + u + `","api_key":"a"}`))
		if err != nil || !strings.Contains(string(raw), `"https://u:8443"`) {
			t.Fatalf("%s: %s %v", u, raw, err)
		}
	}
	for _, bad := range []string{`{}`, `{"url":"ftp://x","api_key":"a"}`, `{"url":"https://x"}`, `{"url":"https://x","api_key":"a b"}`, `{"url":"https://u:p@x","api_key":"a"}`, `{"url":"https://x","api_key":"a","max_offline":-1}`, `{"url":"https://x","api_key":"a","sites":"a*b"}`, `{"url":"https://x","api_key":"a","devices":"*x*"}`} {
		if _, err := (unifiChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		}
	}
	raw, err := unifiChecker{}.Normalize(json.RawMessage(`{"url":" https://192.168.1.1/proxy/network/integration/v1/ ","api_key":" k ","devices":" USW* , ,AP "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c UniFiConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://192.168.1.1" || c.APIKey != "k" || c.Devices != "USW*,AP" {
		t.Fatalf("%+v", c)
	}
	if got := (unifiChecker{}).Target(raw); got != "192.168.1.1" {
		t.Fatal(got)
	}
}
