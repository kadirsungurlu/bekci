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

func TestOPNsenseCheck(t *testing.T) {
	gws := `{"items":[],"status":"ok"}`
	fw := `{"status":"none","product":{"product_version":"25.1.3"}}`
	fwCode := http.StatusOK
	ctype := "application/json"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if k, s, ok := r.BasicAuth(); !ok || k != "anahtar" || s != "gizli" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", ctype)
		switch r.URL.Path {
		case "/api/routes/gateway/status":
			w.Write([]byte(gws))
		case "/api/core/firmware/status":
			w.WriteHeader(fwCode)
			w.Write([]byte(fw))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := opnsenseChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return opnsenseChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/api/","key":"anahtar","secret":"gizli"`
	if r := run(base + `}`); !r.Up || r.Message != "OPNsense çalışıyor: 0 ağ geçidi; OPNsense sürümü 25.1.3" {
		t.Fatalf("boş: %+v", r)
	}
	gws = `{"items":[{"name":"WAN_DHCP","status":"none","status_translated":"Online"},{"name":"WAN2_PPPOE","status":"none","status_translated":"Online"}]}`
	fw = `{"status":"update","product_version":"24.7.12"}`
	want := "OPNsense çalışıyor: 2 ağ geçidi; güncelleme var; OPNsense sürümü 24.7.12"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if en := i18n.Message("en", want); en != "OPNsense is running: 2 gateways; update available; OPNsense version 24.7.12" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"upgrade_down":true}`); r.Up || r.Message != "OPNsense: bekleyen güncelleme var" {
		t.Fatalf("güncelleme down: %+v", r)
	}
	fwCode = http.StatusForbidden
	if r := run(base + `,"upgrade_down":true}`); !r.Up || r.Message != "OPNsense çalışıyor: 2 ağ geçidi; güncelleme durumu okunamadı" {
		t.Fatalf("yetkisiz yazılım: %+v", r)
	}
	if r := run(base + `}`); !r.Up || r.Message != "OPNsense çalışıyor: 2 ağ geçidi" {
		t.Fatalf("yazılım yok: %+v", r)
	}
	fwCode = http.StatusOK
	fw = `{"status":"none"}`
	gws = `{"items":[{"name":"WAN_DHCP","status":"down","status_translated":"Offline"},{"name":"WAN2_PPPOE","status":"loss","status_translated":"Packetloss"},{"name":"VPN_GW","status":"none","status_translated":"Online"}]}`
	r := run(base + `}`)
	if r.Up || r.Message != "OPNsense: 2/3 ağ geçidi sorunlu: WAN_DHCP (Offline), WAN2_PPPOE (Packetloss)" {
		t.Fatalf("sorunlu: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "OPNsense: 2/3 gateways unhealthy: WAN_DHCP (Offline), WAN2_PPPOE (Packetloss)" {
		t.Fatalf("çeviri down: %q", en)
	}
	if r := run(base + `,"max_down":2}`); !r.Up || r.Message != "OPNsense çalışıyor: 3 ağ geçidi; sorunlu 2 (sınır 2)" {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(base + `,"gateways":"VPN*"}`); !r.Up || r.Message != "OPNsense çalışıyor: 1 ağ geçidi" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(base + `,"gateways":"yok"}`); r.Up || r.Message != "OPNsense: süzgece uyan ağ geçidi yok" {
		t.Fatalf("süzgeç boş: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","key":"anahtar","secret":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Fatalf("kimlik: %+v", r)
	}
	gws = `{"rows":[]}`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("biçim: %+v", r)
	}
	ctype = "text/html"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("html: %+v", r)
	}
}

func TestOPNsenseNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"url":"ftp://x","key":"a","secret":"b"}`, `{"url":"https://x","key":"a"}`, `{"url":"https://x","key":"a:b","secret":"c"}`, `{"url":"https://u:p@x","key":"a","secret":"b"}`, `{"url":"https://x","key":"a","secret":"b","max_down":-1}`, `{"url":"https://x","key":"a","secret":"b","gateways":"a*b"}`} {
		if _, err := (opnsenseChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		}
	}
	raw, err := opnsenseChecker{}.Normalize(json.RawMessage(`{"url":" https://fw.ornek.com/ui/ ","key":" k ","secret":" s ","gateways":" WAN* , ,VPN "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c OPNsenseConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://fw.ornek.com" || c.Key != "k" || c.Secret != "s" || c.Gateways != "WAN*,VPN" {
		t.Fatalf("%+v", c)
	}
	if got := (opnsenseChecker{}).Target(raw); got != "fw.ornek.com" {
		t.Fatal(got)
	}
}
