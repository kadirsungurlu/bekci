package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRouterOSNormalize(t *testing.T) {
	c := routerosChecker{}
	for _, bad := range []string{`{}`, `{"url":"https://x"}`, `{"url":"ftp://x","username":"a"}`, `{"url":"http://u:p@x","username":"a"}`,
		`{"url":"http://x","username":"a:b"}`, `{"url":"http://x","username":"a","max_cpu":101}`, `{"url":"http://x","username":"a","interfaces":"e*1"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" https://r/rest/ ","username":" izle ","interfaces":" ether1 , ,sfp*,LAN bridge "}`))
	if err != nil {
		t.Fatal(err)
	}
	var n RouterOSConfig
	json.Unmarshal(out, &n)
	if n.URL != "https://r" || n.Username != "izle" || n.MaxCPU != 90 || n.MinFreeMemPct != 10 || n.Interfaces != "ether1,sfp*,LAN bridge" {
		t.Fatalf("%s", out)
	}
	for _, u := range []string{"http://r/webfig/", "http://r/webfig/#Interfaces", "http://r/#x"} {
		if o, err := c.Normalize(json.RawMessage(`{"url":"` + u + `","username":"a"}`)); err != nil || !strings.Contains(string(o), `"url":"http://r"`) {
			t.Errorf("%s: %s %v", u, o, err)
		}
	}
	if got := c.Target(out); got != "r" {
		t.Fatalf("target %q", got)
	}
}

func TestRouterOSCheck(t *testing.T) {
	cpu, free, sfpRun := `"3"`, `"512"`, `"true"`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, _, _ := r.BasicAuth(); u == "okumasiz" {
			w.WriteHeader(500)
			w.Write([]byte(`{"detail":"std failure: not allowed (9)","error":500,"message":"Internal Server Error"}`))
			return
		}
		if u, p, ok := r.BasicAuth(); !ok || u != "izle" || p != "gizli" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/rest/system/resource":
			w.Write([]byte(`{"cpu-load":` + cpu + `,"free-memory":` + free + `,"total-memory":"1024","uptime":"1w2d3h","version":"7.14.3 (stable)","board-name":"RB5009"}`))
		case "/rest/interface":
			if r.URL.Query().Get(".proplist") == "" {
				t.Error("proplist yok")
			}
			w.Write([]byte(`[{"name":"ether1","running":"true","disabled":"false"},{"name":"sfp1","running":` + sfpRun + `,"disabled":"false"},{"name":"sfp2","running":"false","disabled":"true"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := routerosChecker{}
	run := func(cfg string) Result {
		raw, err := c.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return c.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `","username":"izle","password":"gizli"`
	r := run(base + `,"interfaces":"ether1,sfp*"}`)
	if !r.Up || !strings.Contains(r.Message, "RouterOS 7.14.3 (stable) (RB5009)") || !strings.Contains(r.Message, "2 arayüz") || !strings.Contains(r.Message, "%50") || !strings.Contains(r.Message, "1w2d3h") {
		t.Fatalf("%+v", r)
	}
	if r = run(base + `,"interfaces":"sfp2"}`); !r.Up || !strings.Contains(r.Message, "0 arayüz çalışıyor, 1 arayüz devre dışı") {
		t.Fatalf("%+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","username":"okumasiz"}`); r.Up || !strings.Contains(r.Message, "read izni") {
		t.Fatalf("%+v", r)
	}
	if r = run(`{"url":"https` + strings.TrimPrefix(srv.URL, "http") + `","username":"izle","password":"gizli"}`); r.Up || !strings.Contains(r.Message, "HTTPS konuşmuyor") {
		t.Fatalf("%+v", r)
	}
	sfpRun = "false"
	if r = run(base + `,"interfaces":"ether1,sfp*,wlan1"}`); r.Up || !strings.Contains(r.Message, "sfp1") || !strings.Contains(r.Message, "wlan1 (bulunamadı)") || strings.Contains(r.Message, "sfp2") {
		t.Fatalf("%+v", r)
	}
	cpu, free = `95`, `"50"`
	if r = run(base + `}`); r.Up || !strings.Contains(r.Message, "işlemci %95") || !strings.Contains(r.Message, "boş bellek %5") {
		t.Fatalf("%+v", r)
	}
	if r = run(base + `,"max_cpu":0,"min_free_mem_pct":0}`); !r.Up {
		t.Fatalf("%+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `","username":"izle","password":"yanlis"}`); r.Up || !strings.Contains(r.Message, "401") {
		t.Fatalf("%+v", r)
	}
	if r = run(`{"url":"` + srv.URL + `/x","username":"izle","password":"gizli"}`); r.Up || !strings.Contains(r.Message, "404") {
		t.Fatalf("%+v", r)
	}
}
