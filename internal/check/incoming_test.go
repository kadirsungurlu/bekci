package check

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestIncomingNormalize(t *testing.T) {
	c := incomingChecker{}
	out, err := c.Normalize(json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	got := IncomingConfigOf(out)
	if len(got.DownSeverities) != 3 || *got.ServerLabel != "instance" || got.AutoResolveMin != 0 || !got.IsDown("page") || got.IsDown("warning") {
		t.Fatalf("varsayılan: %s", out)
	}
	if !got.Allowed("203.0.113.9") {
		t.Error("liste boşken reddedildi")
	}
	out, err = c.Normalize(json.RawMessage(`{"down_severities":[" Critical ","critical",""],"auto_resolve_min":60,
		"allow_ips":["10.0.0.0/8"," 192.0.2.7 ","::ffff:198.51.100.1","2001:db8::/32"],"server_label":""}`))
	if err != nil {
		t.Fatal(err)
	}
	got = IncomingConfigOf(out)
	if len(got.DownSeverities) != 1 || got.DownSeverities[0] != "critical" || *got.ServerLabel != "" || got.AutoResolveMin != 60 {
		t.Fatalf("ayar: %s", out)
	}
	if want := []string{"10.0.0.0/8", "192.0.2.7/32", "198.51.100.1/32", "2001:db8::/32"}; len(got.AllowIPs) != 4 || got.AllowIPs[1] != want[1] || got.AllowIPs[2] != want[2] {
		t.Fatalf("ip: %v", got.AllowIPs)
	}
	for ip, ok := range map[string]bool{"10.2.3.4": true, "192.0.2.7": true, "192.0.2.8": false, "::ffff:10.0.0.1": true, "2001:db8::5": true, "x": false} {
		if got.Allowed(ip) != ok {
			t.Errorf("Allowed(%s) != %v", ip, ok)
		}
	}
	for _, bad := range []string{`{"auto_resolve_min":10}`, `{"auto_resolve_min":20000}`, `{"allow_ips":["1.2.3"]}`, `{"bilinmeyen":1}`,
		`{"allow_ips":["1.1.1.1","1.1.1.2","1.1.1.3","1.1.1.4","1.1.1.5","1.1.1.6","1.1.1.7","1.1.1.8","1.1.1.9","1.1.1.10","1.1.1.11","1.1.1.12","1.1.1.13","1.1.1.14","1.1.1.15","1.1.1.16","1.1.1.17","1.1.1.18","1.1.1.19","1.1.1.20","1.1.1.21"]}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edildi: %s", bad)
		} else if _, ok := err.(ValidationError); !ok {
			t.Errorf("doğrulama hatası değil: %v", err)
		}
	}
	if c.Target(nil) == "" {
		t.Error("hedef boş")
	}
}

func TestIncomingRoutesNormalize(t *testing.T) {
	c := incomingChecker{}
	out, err := c.Normalize(json.RawMessage(`{"routes":[
		{"match":{" team ":" db "},"severity":" Info ","channels":[3,3,4]},
		{"match":{"alertname":"~Disk.*"},"drop":true,"severity":"x","channels":[1]},
		{"severity":"warning"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	got := IncomingConfigOf(out)
	if len(got.Routes) != 3 || got.Routes[0].Match["team"] != "db" || got.Routes[0].Severity != "info" || len(got.Routes[0].Channels) != 2 {
		t.Fatalf("kurallar: %s", out)
	}
	if r := got.Routes[1]; !r.Drop || r.Severity != "" || r.Channels != nil {
		t.Fatalf("drop kuralı sadeleşmeli: %+v", r)
	}
	for labels, want := range map[string]int{"db": 0, "": 2} {
		r := got.Route(map[string]string{"team": labels, "alertname": "X"})
		if r != &got.Routes[want] {
			t.Errorf("team=%q -> %+v", labels, r)
		}
	}
	if r := got.Route(map[string]string{"alertname": "DiskFull"}); r == nil || !r.Drop {
		t.Error("regex kuralı eşleşmedi")
	}
	if r := got.Route(map[string]string{"alertname": "XDiskFull"}); r == nil || r.Drop {
		t.Error("regex tam eşleşmeli (^...$)")
	}
	many := `{"routes":[` + strings.Repeat(`{"drop":true},`, 20) + `{"drop":true}]}`
	for _, bad := range []string{many, `{"routes":[{"match":{"a":"~("},"drop":true}]}`, `{"routes":[{"match":{"":"x"},"drop":true}]}`,
		`{"routes":[{"match":{"a":"b"}}]}`, `{"routes":[{"channels":[0]}]}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edilmemeliydi: %s", bad)
		}
	}
}
