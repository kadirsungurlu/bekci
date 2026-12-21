package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestOVirtCheck(t *testing.T) {
	hosts := ""
	ctype := "application/json"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "admin@internal" || p != "gizli" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Header.Get("Accept") != "application/json" {
			w.WriteHeader(http.StatusNotAcceptable)
			return
		}
		w.Header().Set("Content-Type", ctype)
		switch r.URL.Path {
		case "/ovirt-engine/api":
			w.Write([]byte(`{"product_info":{"name":"oVirt Engine","version":{"full_version":"4.5.6-1.el9","major":"4"}}}`))
		case "/ovirt-engine/api/hosts":
			if hosts == "" {
				w.Write([]byte(`{}`))
				return
			}
			fmt.Fprintf(w, `{"host":[%s]}`, hosts)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := ovirtChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return ovirtChecker{}.Check(context.Background(), raw)
	}
	h := func(name, st string) string { return fmt.Sprintf(`{"name":%q,"status":%q,"id":"x"}`, name, st) }
	list := func(xs ...string) string { return strings.Join(xs, ",") }
	base := `{"url":"` + srv.URL + `/ovirt-engine/","username":"admin@internal","password":"gizli"`
	if r := run(base + `}`); !r.Up || r.Message != "oVirt çalışıyor: 0 ana makine; oVirt sürümü 4.5.6-1.el9" {
		t.Fatalf("boş: %+v", r)
	}
	hosts = list(h("kvm01", "up"), h("kvm02", "up"), h("kvm03", "maintenance"))
	want := "oVirt çalışıyor: 3 ana makine; bakımda 1; oVirt sürümü 4.5.6-1.el9"
	if r := run(base + `}`); !r.Up || r.Message != want {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if en := i18n.Message("en", want); en != "oVirt is running: 3 hosts; 1 in maintenance; oVirt version 4.5.6-1.el9" {
		t.Fatalf("çeviri: %q", en)
	}
	hosts = list(h("kvm01", "up"), h("kvm02", "non_responsive"), h("kvm03", "maintenance"), h("db01", "non_operational"))
	if r := run(base + `}`); r.Up || r.Message != "oVirt: 2/4 ana makine çalışmıyor: kvm02 (non_responsive), db01 (non_operational)" {
		t.Fatalf("çalışmayan: %+v", r)
	} else if en := i18n.Message("en", r.Message); en != "oVirt: 2/4 hosts down: kvm02 (non_responsive), db01 (non_operational)" {
		t.Fatalf("çeviri down: %q", en)
	}
	if en := i18n.Message("en", "oVirt: 7/9 ana makine çalışmıyor: a (down), b (down), c (down), d (down), e (down) ve 2 ana makine daha"); en != "oVirt: 7/9 hosts down: a (down), b (down), c (down), d (down), e (down) and 2 more hosts" {
		t.Fatalf("çeviri 5+: %q", en)
	}
	r := run(base + `,"max_down":2}`)
	if !r.Up || r.Message != "oVirt çalışıyor: 4 ana makine; çalışmayan 2 (sınır 2); bakımda 1; oVirt sürümü 4.5.6-1.el9" {
		t.Fatalf("sınır: %+v", r)
	}
	if en := i18n.Message("en", r.Message); en != "oVirt is running: 4 hosts; 2 down (limit 2); 1 in maintenance; oVirt version 4.5.6-1.el9" {
		t.Fatalf("çeviri sınır: %q", en)
	}
	if r := run(base + `,"hosts":"kvm*"}`); r.Up || r.Message != "oVirt: 1/3 ana makine çalışmıyor: kvm02 (non_responsive)" {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(base + `,"hosts":"yok*"}`); r.Up || !strings.Contains(r.Message, "süzgece uyan") {
		t.Fatalf("süzgeç boş: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","username":"admin@internal","password":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Fatalf("kimlik: %+v", r)
	}
	ctype = "text/html"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("html: %+v", r)
	}
}

func TestOVirtNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"url":"ftp://x","username":"a"}`, `{"url":"https://x"}`, `{"url":"https://x","username":"a b"}`, `{"url":"https://u:p@x","username":"a"}`, `{"url":"https://x","username":"a","max_down":-1}`, `{"url":"https://x","username":"a","hosts":"a*b"}`} {
		if _, err := (ovirtChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		}
	}
	raw, err := ovirtChecker{}.Normalize(json.RawMessage(`{"url":" https://engine.ornek.com/ovirt-engine/api/ ","username":" admin@internal ","hosts":" a , ,b* "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c OVirtConfig
	json.Unmarshal(raw, &c)
	if c.URL != "https://engine.ornek.com" || c.Username != "admin@internal" || c.Hosts != "a,b*" {
		t.Fatalf("%+v", c)
	}
	if got := (ovirtChecker{}).Target(raw); got != "engine.ornek.com" {
		t.Fatal(got)
	}
}
