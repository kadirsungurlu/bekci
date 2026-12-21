package check

import (
	"context"
	"encoding/json"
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
		if !r.Up || !strings.Contains(r.Message, "vCenter 8.0.2.00100") || !strings.Contains(r.Message, "2 ana makine") || !strings.Contains(r.Message, "green") {
			t.Fatalf("legacy=%v %+v", legacy, r)
		}
		if atomic.LoadInt32(&deleted) != 1 {
			t.Fatalf("oturum kapatılmadı: %d", deleted)
		}
		if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "1/3") || !strings.Contains(r.Message, "lab01 (disconnected)") {
			t.Fatalf("%+v", r)
		}
		if r = run(base + `,"max_down":1}`); !r.Up || !strings.Contains(r.Message, "bağlı olmayan 1") {
			t.Fatalf("%+v", r)
		}
		state = "NOT_RESPONDING"
		if r = run(base + `,"hosts":"esx01,esx02"}`); r.Up || !strings.Contains(r.Message, "esx02 (not_responding)") {
			t.Fatalf("%+v", r)
		}
		state, health = "CONNECTED", "yellow"
		if r = run(base + `,"hosts":"esx*"}`); !r.Up || !strings.Contains(r.Message, "yellow (uyarı)") {
			t.Fatalf("%+v", r)
		}
		if r = run(base + `,"hosts":"esx*","yellow_down":true}`); r.Up {
			t.Fatalf("%+v", r)
		}
		health = "red"
		if r = run(base + `,"hosts":"esx*"}`); r.Up || !strings.Contains(r.Message, "uygulama sağlığı red") {
			t.Fatalf("%+v", r)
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
