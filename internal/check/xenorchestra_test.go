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

func TestXenOrchestraCheck(t *testing.T) {
	hosts, vms, ctype := "", "", "application/json"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ck, err := r.Cookie("authenticationToken")
		if err != nil || ck.Value != "xotok1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Query().Get("fields") != "name_label,power_state" {
			t.Errorf("fields: %q", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", ctype)
		switch r.URL.Path {
		case "/rest/v0/hosts":
			w.Write([]byte(hosts))
		case "/rest/v0/vms":
			w.Write([]byte(vms))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := xenOrchestraChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return xenOrchestraChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/rest/v0/","token":"authenticationToken=xotok1"`
	hosts = `[{"name_label":"xcp1","power_state":"Running","href":"/rest/v0/hosts/a"},{"name_label":"xcp2","power_state":"Running"}]`
	if r := run(base + `}`); !r.Up || r.Message != "Xen Orchestra çalışıyor: 2 ana makine, 0 çalışmıyor" {
		t.Fatalf("sağlıklı: %+v", r)
	}
	hosts = `[{"name_label":"xcp1","power_state":"Halted"},{"name_label":"xcp2","power_state":"Unknown"},{"name_label":"xcp3","power_state":"Running"}]`
	if r := run(base + `}`); r.Up || r.Message != "Xen Orchestra: 2 makine çalışmıyor: xcp1, xcp2" {
		t.Fatalf("kapalı: %+v", r)
	}
	if en := i18n.Message("en", "Xen Orchestra: 2 makine çalışmıyor: xcp1, xcp2"); en != "Xen Orchestra: 2 machines not running: xcp1, xcp2" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"max_down":2}`); !r.Up || r.Message != "Xen Orchestra çalışıyor: 3 ana makine, 2 çalışmıyor" {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(base + `,"hosts":"xcp3"}`); !r.Up {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(base + `,"hosts":"yok*"}`); r.Up || r.Message != "Xen Orchestra: süzgece uyan ana makine yok" {
		t.Fatalf("süzgeç boş: %+v", r)
	}
	vms = `[{"name_label":"web-1","power_state":"Running"},{"name_label":"web-2","power_state":"Halted"},{"name_label":"test","power_state":"Halted"}]`
	if r := run(base + `,"hosts":"xcp3","vms":"web-*"}`); r.Up || r.Message != "Xen Orchestra: 1 makine çalışmıyor: VM web-2" {
		t.Fatalf("vm: %+v", r)
	}
	if r := run(base + `,"hosts":"xcp3","vms":"web-1"}`); !r.Up || r.Message != "Xen Orchestra çalışıyor: 1 ana makine, 1 VM, 0 çalışmıyor" {
		t.Fatalf("vm sağlıklı: %+v", r)
	}
	if en := i18n.Message("en", "Xen Orchestra çalışıyor: 1 ana makine, 1 VM, 0 çalışmıyor"); en != "Xen Orchestra running: 1 hosts, 1 VMs, 0 not running" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(base + `,"vms":"yok"}`); r.Up || r.Message != "Xen Orchestra: süzgece uyan VM yok" {
		t.Fatalf("vm süzgeç boş: %+v", r)
	}
	bad := `{"url":"` + srv.URL + `","token":"baska"}`
	if r := run(bad); r.Up || r.Message != "Xen Orchestra belirteci reddedildi (HTTP 401)" || strings.Contains(r.Message, "baska") {
		t.Fatalf("belirteç: %+v", r)
	}
	ctype = "text/html"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("html: %+v", r)
	}
	for _, cfg := range []string{`{"url":"","token":"a"}`, `{"url":"ftp://x","token":"a"}`, `{"url":"http://x"}`, `{"url":"http://x","token":"a b"}`, `{"url":"http://x","token":"a","max_down":-1}`} {
		if _, err := (xenOrchestraChecker{}).Normalize(json.RawMessage(cfg)); err == nil {
			t.Fatalf("geçersiz kabul edildi: %s", cfg)
		}
	}
}
