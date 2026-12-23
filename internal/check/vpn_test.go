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

func TestVPNCheck(t *testing.T) {
	var items, body string
	var queries []string
	code := 0
	h := func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.RawQuery)
		if r.Method != http.MethodGet || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/ec2/aws4_request") {
			w.WriteHeader(401)
			w.Write([]byte(`<Response><Errors><Error><Code>AuthFailure</Code></Error></Errors></Response>`))
			return
		}
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		w.Write([]byte(`<DescribeVpnConnectionsResponse xmlns="http://ec2.amazonaws.com/doc/2016-11-15/"><requestId>x</requestId><vpnConnectionSet>` +
			items + `</vpnConnectionSet></DescribeVpnConnectionsResponse>`))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	tun := func(ip, st, msg string) string {
		return `<item><outsideIpAddress>` + ip + `</outsideIpAddress><status>` + st + `</status><statusMessage>` + msg + `</statusMessage><acceptedRouteCount>2</acceptedRouteCount></item>`
	}
	conn := func(id, state, name string, tunnels ...string) string {
		tags := ""
		if name != "" {
			tags = `<tagSet><item><key>Name</key><value>` + name + `</value></item></tagSet>`
		}
		return `<item><vpnConnectionId>` + id + `</vpnConnectionId><state>` + state + `</state><type>ipsec.1</type>` +
			`<vgwTelemetry>` + strings.Join(tunnels, "") + `</vgwTelemetry>` + tags + `</item>`
	}
	const a, b = "vpn-0123456789abcdef0", "vpn-1234abcd"
	ch := vpnChecker{}
	run := func(extra string) Result {
		cfg := `{"region":"eu-central-1","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"` + extra + `}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize %s: %v", cfg, err)
		}
		queries = nil
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }

	// İki tünel açık: başarılı, Name etiketi ve kimlik sorgusu.
	items = conn(a, "available", "ofis", tun("1.1.1.1", "UP", ""), tun("2.2.2.2", "UP", ""))
	r := run(`,"connections":"` + a + `"`)
	if !r.Up || !strings.Contains(r.Message, a+" ofis") || !strings.Contains(r.Message, "2/2 up") {
		t.Fatalf("iki tünel: %+v", r)
	}
	if !strings.Contains(queries[0], "Action=DescribeVpnConnections") || !strings.Contains(queries[0], "VpnConnectionId.1="+a) {
		t.Fatalf("sorgu: %v", queries)
	}
	if e := en(r); !strings.Contains(e, "tunnels up") {
		t.Fatalf("en: %s", e)
	}

	// Bir tünel kapalı: varsayılan sınır 1, başarılı + yedeklilik notu.
	items = conn(a, "available", "", tun("1.1.1.1", "DOWN", "IPSEC IS DOWN"), tun("2.2.2.2", "UP", ""))
	r = run("")
	if !r.Up || !strings.Contains(r.Message, "yedeklilik yok") || !strings.Contains(r.Message, "1.1.1.1 DOWN: IPSEC IS DOWN") {
		t.Fatalf("tek tünel: %+v", r)
	}
	if strings.Contains(queries[0], "VpnConnectionId") {
		t.Fatalf("boş liste kimlik göndermemeli: %v", queries)
	}
	if e := en(r); !strings.Contains(e, "no redundancy") {
		t.Fatalf("en: %s", e)
	}
	// min_tunnels 2: düşer.
	r = run(`,"min_tunnels":2`)
	if r.Up || !strings.Contains(r.Message, "1/1 bağlantı sorunlu") || !strings.Contains(r.Message, "1/2 up") {
		t.Fatalf("min 2: %+v", r)
	}
	if e := en(r); !strings.Contains(e, "connections have problems") {
		t.Fatalf("en: %s", e)
	}

	// İki tünel kapalı: düşer.
	items = conn(a, "available", "", tun("1.1.1.1", "DOWN", ""), tun("2.2.2.2", "DOWN", ""))
	if r = run(""); r.Up || !strings.Contains(r.Message, "0/2 up") {
		t.Fatalf("kapalı: %+v", r)
	}

	// pending beklenir; deleted tümü kipinde atlanır.
	items = conn(a, "pending", "") + conn(b, "available", "", tun("1.1.1.1", "UP", ""), tun("2.2.2.2", "UP", "")) + conn("vpn-deadbeef", "deleted", "")
	if r = run(""); !r.Up || !strings.Contains(r.Message, "1 bağlantı sağlıklı, 1 bağlantı bekleniyor") {
		t.Fatalf("pending: %+v", r)
	}
	// Adlı ama silinmiş bağlantı düşer.
	items = conn(a, "deleted", "")
	if r = run(`,"connections":"` + a + `"`); r.Up || !strings.Contains(r.Message, "deleted") {
		t.Fatalf("deleted: %+v", r)
	}
	// Adlı ama yanıtta yok.
	items = conn(a, "available", "", tun("1.1.1.1", "UP", ""), tun("2.2.2.2", "UP", ""))
	if r = run(`,"connections":"` + a + `\n` + b + `"`); r.Up || !strings.Contains(r.Message, "bulunamadı: "+b) {
		t.Fatalf("eksik: %+v", r)
	}
	// Bölgede hiç bağlantı yok.
	items = ""
	if r = run(""); r.Up || !strings.Contains(r.Message, "bağlantı yok") {
		t.Fatalf("boş: %+v", r)
	}

	// Hatalar.
	code, body = 400, `<Response><Errors><Error><Code>InvalidVpnConnectionID.NotFound</Code></Error></Errors></Response>`
	if r = run(`,"connections":"` + a + `"`); r.Up || !strings.Contains(r.Message, "bulunamadı") {
		t.Fatalf("notfound: %+v", r)
	}
	code, body = 403, `<Response><Errors><Error><Code>UnauthorizedOperation</Code></Error></Errors></Response>`
	if r = run(""); r.Up || !strings.Contains(r.Message, "ec2:DescribeVpnConnections") {
		t.Fatalf("403: %+v", r)
	}
	if e := en(r); strings.Contains(e, "erişim") {
		t.Fatalf("en 403: %s", e)
	}
	code, body = 0, ""
	items = "<bozuk"
	if r = run(""); r.Up {
		t.Fatalf("bozuk: %+v", r)
	}
}

func TestVPNNormalize(t *testing.T) {
	ch := vpnChecker{}
	base := `"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli"`
	n, err := ch.Normalize(json.RawMessage(`{` + base + `,"connections":"arn:aws:ec2:eu-west-1:123456789012:vpn-connection/vpn-0123456789ABCDEF0\nhttps://eu-west-1.console.aws.amazon.com/vpcconsole/home?region=eu-west-1#VpnConnectionDetails:VpnConnectionId=vpn-1234abcd, vpn-1234abcd"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c VPNConfig
	json.Unmarshal(n, &c)
	if c.Region != "eu-west-1" || c.Connections != "vpn-0123456789abcdef0\nvpn-1234abcd" || c.MinTunnels != 1 {
		t.Fatalf("normalize: %+v", c)
	}
	if got := ch.Target(n); got != "vpn-0123456789abcdef0 +1 (eu-west-1)" {
		t.Fatalf("target: %s", got)
	}
	for _, bad := range []string{
		`{` + base + `,"region":"eu-west-1","connections":"vpn-xyz"}`,
		`{` + base + `,"region":"eu-west-1","min_tunnels":3}`,
		`{` + base + `,"connections":"vpn-1234abcd"}`,
		`{` + base + `,"region":"eu-west-1","connections":"arn:aws:ec2:eu-west-1:1:instance/i-1234abcd"}`,
		`{` + base + `,"region":"eu-west-1","api_url":"https://x/yol"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		} else if i18n.Message("en", err.Error()) == err.Error() && strings.ContainsAny(err.Error(), "ğışçöüı") {
			t.Fatalf("çevirisiz hata: %s", err)
		}
	}
}
