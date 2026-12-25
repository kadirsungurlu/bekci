package check

import (
	"context"
	"encoding/json"
	"github.com/kadirsungurlu/bekci/internal/i18n"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestVCenterNormalize(t *testing.T) {
	c := vcenterChecker{}
	for _, bad := range []string{`{}`, `{"url":"https://x"}`, `{"url":"ftp://x","username":"a"}`, `{"url":"http://u:p@x","username":"a"}`,
		`{"url":"http://x","username":"a:b"}`, `{"url":"http://x","username":"a","max_down":-1}`, `{"url":"http://x","username":"a","hosts":"e*1"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" https://vc/ui/ ","username":" izle@vsphere.local ","hosts":" esx01 , ,esx-p* "}`))
	if err != nil {
		t.Fatal(err)
	}
	var n VCenterConfig
	json.Unmarshal(out, &n)
	if n.URL != "https://vc" || n.Username != "izle@vsphere.local" || n.MaxDown != 0 || n.Hosts != "esx01,esx-p*" {
		t.Fatalf("%s", out)
	}
	if got := c.Target(out); got != "vc" {
		t.Fatalf("target %q", got)
	}
}

func vcenterServer(t *testing.T, legacy bool, state, health *string, deleted *int32) *httptest.Server {
	wrap := func(s string) string {
		if legacy {
			return `{"value":` + s + `}`
		}
		return s
	}
	pre := "/api"
	if legacy {
		pre = "/rest"
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess := "/api/session"
		if legacy {
			sess = "/rest/com/vmware/cis/session"
		}
		if legacy && strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == sess {
			switch r.Method {
			case http.MethodPost:
				if u, p, ok := r.BasicAuth(); !ok || u != "izle@vsphere.local" || p != "gizli" {
					w.WriteHeader(401)
					return
				}
				w.WriteHeader(201)
				w.Write([]byte(wrap(`"tok123"`)))
			case http.MethodDelete:
				atomic.AddInt32(deleted, 1)
			}
			return
		}
		if r.Header.Get("vmware-api-session-id") != "tok123" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case pre + "/vcenter/host":
			w.Write([]byte(wrap(`[{"host":"host-1","name":"esx01","connection_state":"CONNECTED","power_state":"POWERED_ON"},{"host":"host-2","name":"esx02","connection_state":"` + *state + `","power_state":"POWERED_ON"},{"host":"host-3","name":"lab01","connection_state":"DISCONNECTED"}]`)))
		case pre + "/appliance/health/system":
			w.Write([]byte(wrap(`"` + *health + `"`)))
		case pre + "/appliance/system/version":
			w.Write([]byte(wrap(`{"version":"8.0.2.00100","build":"22617221"}`)))
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestVCenterMessageEN(t *testing.T) {
	for tr, want := range map[string]string{
		"vCenter uygulama sağlığı orange; vCenter sürümü 8.0.3; vCenter: 7/9 ana makine bağlı değil: a (disconnected), b (disconnected), c (disconnected), d (disconnected), e (not_responding) ve 2 ana makine daha": "vCenter appliance health orange; vCenter version 8.0.3; vCenter: 7/9 hosts not connected: a (disconnected), b (disconnected), c (disconnected), d (disconnected), e (not_responding) and 2 more hosts",
		"vCenter sürümü 8.0.3; vCenter: 1/3 ana makine bağlı değil: lab01 (disconnected)":                                                                                                                             "vCenter version 8.0.3; vCenter: 1/3 hosts not connected: lab01 (disconnected)",
		"vCenter: süzgece uyan ana makine yok; vCenter uygulama sağlığı yellow":                                                                                                                                       "vCenter: no host matches the filter; vCenter appliance health yellow",
		"vCenter çalışıyor: 4 ana makine; uygulama sağlığı okunamadı (HTTP 403)":                                                                                                                                      "vCenter is running: 4 hosts; appliance health unreadable (HTTP 403)",
	} {
		if en := i18n.Message("en", tr); en != want {
			t.Errorf("%q\n got %q\nwant %q", tr, en, want)
		}
	}
}

func TestVCenterCheck(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		state, health := "CONNECTED", "green"
		var deleted int32
		srv := vcenterServer(t, legacy, &state, &health, &deleted)
		c := vcenterChecker{}
		run := func(cfg string) Result {
			raw, err := c.Normalize(json.RawMessage(cfg))
			if err != nil {
				t.Fatal(err)
			}
			return c.Check(context.Background(), raw)
		}
		base := `{"url":"` + srv.URL + `","username":"izle@vsphere.local","password":"gizli"`
		r := run(base + `,"hosts":"esx*"}`)
		if !r.Up || r.Message != "vCenter çalışıyor: 2 ana makine; uygulama sağlığı green; vCenter sürümü 8.0.2.00100" {
			t.Fatalf("legacy=%v %+v", legacy, r)
		}
		if en := i18n.Message("en", r.Message); en != "vCenter is running: 2 hosts; appliance health green; vCenter version 8.0.2.00100" {
			t.Fatalf("en: %q", en)
		}
		if atomic.LoadInt32(&deleted) != 1 {
			t.Fatalf("oturum kapatılmadı: %d", deleted)
		}
		if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "1/3") || !strings.Contains(r.Message, "lab01 (disconnected)") {
			t.Fatalf("%+v", r)
		}
		if en := i18n.Message("en", r.Message); !strings.HasSuffix(en, "vCenter: 1/3 hosts not connected: lab01 (disconnected)") || strings.Contains(en, "sürümü") {
			t.Fatalf("en: %q", en)
		}
		if r = run(base + `,"max_down":1}`); !r.Up || !strings.Contains(r.Message, "bağlı olmayan 1") {
			t.Fatalf("%+v", r)
		}
		if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "vCenter is running: 3 hosts; 1 not connected (limit 1); appliance health green") {
			t.Fatalf("en: %q", en)
		}
		state = "NOT_RESPONDING"
		if r = run(base + `,"hosts":"esx01,esx02"}`); r.Up || !strings.Contains(r.Message, "esx02 (not_responding)") {
			t.Fatalf("%+v", r)
		}
		state, health = "CONNECTED", "yellow"
		if r = run(base + `,"hosts":"esx*"}`); !r.Up || !strings.Contains(r.Message, "yellow (uyarı)") {
			t.Fatalf("%+v", r)
		}
		if en := i18n.Message("en", r.Message); !strings.Contains(en, "; appliance health yellow (warning)") {
			t.Fatalf("en: %q", en)
		}
		if r = run(base + `,"hosts":"esx*","yellow_down":true}`); r.Up {
			t.Fatalf("%+v", r)
		}
		health = "red"
		if r = run(base + `,"hosts":"esx*"}`); r.Up || !strings.Contains(r.Message, "uygulama sağlığı red") {
			t.Fatalf("%+v", r)
		}
		if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "vCenter appliance health red; vCenter version") {
			t.Fatalf("en: %q", en)
		}
		health = "green"
		if r = run(base + `,"hosts":"yok*"}`); r.Up || !strings.Contains(r.Message, "süzgece uyan") {
			t.Fatalf("%+v", r)
		}
		if r = run(`{"url":"` + srv.URL + `","username":"izle@vsphere.local","password":"yanlis"}`); r.Up || !strings.Contains(r.Message, "401") {
			t.Fatalf("%+v", r)
		}
		srv.Close()
	}
}

// SAĞLAM-84 (vcsim): oturum /rest ile açılıp vcenter/host 404 dönerse ve TLS portuna http:// gelirse
// iletiler nedeni söyler.
func TestVCenterEmulatorMessages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/com/vmware/cis/session":
			w.Write([]byte(`{"value":"t1"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	raw, err := vcenterChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `","username":"a","password":"b"}`))
	if err != nil {
		t.Fatal(err)
	}
	r := vcenterChecker{}.Check(context.Background(), raw)
	if r.Up || !strings.Contains(r.Message, "ucu bulunamadı (HTTP 404)") {
		t.Fatalf("%+v", r)
	}
	if en := i18n.Message("en", r.Message); !strings.HasPrefix(en, "vCenter host list endpoint not found") {
		t.Fatalf("en: %q", en)
	}
	tls := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer tls.Close()
	raw, _ = vcenterChecker{}.Normalize(json.RawMessage(`{"url":"http://` + tls.Listener.Addr().String() + `","username":"a","password":"b"}`))
	if r = (vcenterChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "TLS bekliyor") {
		t.Fatalf("%+v", r)
	}
}
