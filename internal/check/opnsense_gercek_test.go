package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

// Gövdeler OPNsense 26.7 (nano imajı) üzerinde 2026-12-25 ölçüldü.
func TestOPNsenseGercek(t *testing.T) {
	const (
		izlenen  = `{"name":"IZLENEN","address":"10.0.2.2","status":"none","loss":"0.0 %","delay":"5.2 ms","stddev":"5.7 ms","monitor":"10.0.2.2","status_translated":"Online"}`
		olu      = `{"name":"OLU","address":"192.168.1.77","status":"down","loss":"100.0 %","delay":"0.0 ms","stddev":"0.0 ms","monitor":"192.168.1.77","status_translated":"Offline"}`
		zorla    = `{"name":"ZORLA","address":"192.168.1.2","status":"force_down","loss":"0.0 %","delay":"4.5 ms","stddev":"4.2 ms","monitor":"192.168.1.2","status_translated":"Offline (forced)"}`
		izlemsiz = `{"name":"WAN_DHCP","address":"10.0.2.2","status":"none","loss":"~","delay":"~","stddev":"~","monitor":"~","status_translated":"Online"}`
		fwYok    = `{"status_msg":"Firmware status requires to check for update first to provide more information.","status":"none","product":{"product_version":"26.7","product_check":null}}`
		fwHata   = `{"status_msg":"Could not find the repository on the selected mirror.","status":"error","product_version":"26.7","product":{"product_version":"26.7","product_check":{"connection":"ok","repository":"error"}}}`
		fwVar    = `{"status_msg":"There are 133 updates available, total download size is 255.0MiB.","status":"update","product_version":"26.7","product":{"product_version":"26.7","product_check":{"connection":"ok","repository":"ok"}}}`
	)
	items := func(s string) string { return `{"items":[` + s + `],"status":"ok"}` }
	for _, tc := range []struct {
		name, gws, fw string
		cfg           OPNsenseConfig
		up            bool
		want          string
	}{
		{"izlemesiz", items(izlemsiz), fwYok, OPNsenseConfig{}, true, "OPNsense çalışıyor: 1 ağ geçidi; 1 ağ geçidini OPNsense izlemiyor, durumu bilinmiyor; OPNsense sürümü 26.7"},
		{"izlenen", items(izlenen), fwYok, OPNsenseConfig{}, true, "OPNsense çalışıyor: 1 ağ geçidi; OPNsense sürümü 26.7"},
		{"arıza", items(izlenen + "," + olu + "," + zorla), fwYok, OPNsenseConfig{}, false, "OPNsense: 2/3 ağ geçidi sorunlu: OLU (Offline), ZORLA (Offline (forced))"},
		{"configd", `{"items":[],"status":"failed"}`, fwYok, OPNsenseConfig{}, false, "OPNsense ağ geçidi listesi boş: configd durmuş ya da hiç ağ geçidi tanımlı değil"},
		{"denetim yok", items(izlenen), fwYok, OPNsenseConfig{UpgradeDown: true}, true, "OPNsense çalışıyor: 1 ağ geçidi; OPNsense güncelleme denetimi yapmamış; OPNsense sürümü 26.7"},
		{"ayna hatası", items(izlenen), fwHata, OPNsenseConfig{UpgradeDown: true}, true, "OPNsense çalışıyor: 1 ağ geçidi; OPNsense güncelleme sunucusunu denetleyemedi; OPNsense sürümü 26.7"},
		{"bekleyen", items(izlenen), fwVar, OPNsenseConfig{UpgradeDown: true}, false, "OPNsense: bekleyen güncelleme var"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json; charset=UTF-8")
			if r.URL.Path == "/api/routes/gateway/status" {
				w.Write([]byte(tc.gws))
				return
			}
			w.Write([]byte(tc.fw))
		}))
		tc.cfg.URL = srv.URL
		raw, _ := json.Marshal(tc.cfg)
		r := opnsenseChecker{}.Check(context.Background(), raw)
		srv.Close()
		if r.Up != tc.up || r.Message != tc.want {
			t.Errorf("%s: %+v, beklenen %q", tc.name, r, tc.want)
		}
		if en := i18n.Message("en", r.Message); en == r.Message {
			t.Errorf("%s: çeviri yok: %q", tc.name, r.Message)
		}
	}
}

// https adreste yönlendirme yanlış yol demektir; "https:// ile yazın" denmez.
func TestOPNsenseYonlendirme(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/", http.StatusFound) })
	duz, tls := httptest.NewServer(h), httptest.NewTLSServer(h)
	defer duz.Close()
	defer tls.Close()
	for u, want := range map[string]string{
		duz.URL: "OPNsense yönlendirdi (HTTP 302): adresi https:// ile yazın",
		tls.URL: "OPNsense yönlendirdi (HTTP 302): yalnız kök adresi girin",
	} {
		raw, _ := json.Marshal(OPNsenseConfig{URL: u, IgnoreTLS: true})
		r := opnsenseChecker{}.Check(context.Background(), raw)
		if r.Up || r.Message != want {
			t.Errorf("%s: %+v", u, r)
		}
		if en := i18n.Message("en", want); en == want {
			t.Errorf("çeviri yok: %q", want)
		}
	}
}
