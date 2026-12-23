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

func TestTGWCheck(t *testing.T) {
	var gws, atts, body string
	var pages []string // ek sayfaları; boşsa atts tek sayfa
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
		switch r.URL.Query().Get("Action") {
		case "DescribeTransitGateways":
			w.Write([]byte(`<DescribeTransitGatewaysResponse xmlns="http://ec2.amazonaws.com/doc/2016-11-15/"><requestId>x</requestId><transitGatewaySet>` +
				gws + `</transitGatewaySet></DescribeTransitGatewaysResponse>`))
		case "DescribeTransitGatewayAttachments":
			set, next := atts, ""
			if len(pages) > 0 {
				i := 0
				if tok := r.URL.Query().Get("NextToken"); tok != "" {
					i = int(tok[0] - '0')
				}
				set = pages[i]
				if i+1 < len(pages) {
					next = `<nextToken>` + string(rune('0'+i+1)) + `</nextToken>`
				}
			}
			w.Write([]byte(`<DescribeTransitGatewayAttachmentsResponse xmlns="http://ec2.amazonaws.com/doc/2016-11-15/"><requestId>x</requestId><transitGatewayAttachments>` +
				set + `</transitGatewayAttachments>` + next + `</DescribeTransitGatewayAttachmentsResponse>`))
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	gw := func(id, state, name string) string {
		tags := ""
		if name != "" {
			tags = `<tagSet><item><key>Name</key><value>` + name + `</value></item></tagSet>`
		}
		return `<item><transitGatewayId>` + id + `</transitGatewayId><state>` + state + `</state>` + tags + `</item>`
	}
	att := func(id, gwID, typ, res, state string) string {
		return `<item><transitGatewayAttachmentId>` + id + `</transitGatewayAttachmentId><transitGatewayId>` + gwID +
			`</transitGatewayId><resourceType>` + typ + `</resourceType><resourceId>` + res + `</resourceId><state>` + state + `</state></item>`
	}
	const a, b = "tgw-0123456789abcdef0", "tgw-1234abcd"
	ch := tgwChecker{}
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

	// Ağ geçidi ve ekler sağlıklı; silinen ek sayılmaz.
	gws = gw(a, "available", "merkez")
	atts = att("tgw-attach-1", a, "vpc", "vpc-1", "available") + att("tgw-attach-2", a, "vpn", "vpn-1", "available") + att("tgw-attach-3", a, "vpc", "vpc-2", "deleted")
	r := run(`,"gateways":"` + a + `"`)
	if !r.Up || !strings.Contains(r.Message, a+" merkez çalışıyor, 2 ek sağlıklı") {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if len(queries) != 2 || !strings.Contains(queries[0], "TransitGatewayIds.1="+a) || !strings.Contains(queries[1], "Filter.1.Name=transit-gateway-id") || !strings.Contains(queries[1], "Filter.1.Value.1="+a) {
		t.Fatalf("sorgu: %v", queries)
	}
	if e := en(r); !strings.Contains(e, "attachments healthy") {
		t.Fatalf("en: %s", e)
	}

	// Reddedilen ve başarısız ek düşürür.
	atts = att("tgw-attach-1", a, "vpc", "vpc-1", "failed") + att("tgw-attach-2", a, "peering", "tgw-9", "rejected")
	r = run("")
	if r.Up || !strings.Contains(r.Message, "2 sorun") || !strings.Contains(r.Message, "tgw-attach-1 [vpc vpc-1] (failed)") || !strings.Contains(r.Message, "(rejected)") {
		t.Fatalf("failed: %+v", r)
	}
	if strings.Contains(queries[0], "TransitGatewayIds") {
		t.Fatalf("boş liste kimlik göndermemeli: %v", queries)
	}
	if e := en(r); !strings.Contains(e, "2 problems") {
		t.Fatalf("en: %s", e)
	}

	// pendingAcceptance beklenir; seçenekle düşer.
	atts = att("tgw-attach-1", a, "peering", "tgw-9", "pendingAcceptance")
	if r = run(""); !r.Up || !strings.Contains(r.Message, "1 bekleniyor") {
		t.Fatalf("pendingAcceptance: %+v", r)
	}
	if r = run(`,"pending_accept_down":true`); r.Up {
		t.Fatalf("pending_accept_down: %+v", r)
	}

	// Silinen ağ geçidi: adlıysa düşer, tümü kipinde atlanır; ek sorgusu yapılmaz.
	gws = gw(a, "deleting", "") + gw(b, "available", "")
	atts = ""
	if r = run(`,"gateways":"` + a + `"`); r.Up || !strings.Contains(r.Message, "(deleting)") {
		t.Fatalf("deleting: %+v", r)
	}
	gws = gw(a, "deleted", "") + gw(b, "available", "")
	if r = run(""); !r.Up || !strings.Contains(r.Message, b+" çalışıyor, 0 ek") {
		t.Fatalf("deleted atla: %+v", r)
	}
	gws = gw(a, "pending", "")
	if r = run(""); !r.Up || !strings.Contains(r.Message, "bekleniyor") || len(queries) != 1 {
		t.Fatalf("pending: %+v %v", r, queries)
	}

	// Adlı ama yanıtta yok; bölgede hiç yok.
	gws = gw(a, "available", "")
	if r = run(`,"gateways":"` + a + `\n` + b + `"`); r.Up || !strings.Contains(r.Message, "bulunamadı: "+b) {
		t.Fatalf("eksik: %+v", r)
	}
	gws = ""
	if r = run(""); r.Up || !strings.Contains(r.Message, "ağ geçidi yok") {
		t.Fatalf("boş: %+v", r)
	}

	// Ek sayfalama.
	gws = gw(a, "available", "")
	pages = []string{att("tgw-attach-1", a, "vpc", "vpc-1", "available"), att("tgw-attach-2", a, "vpc", "vpc-2", "failing")}
	if r = run(""); r.Up || !strings.Contains(r.Message, "tgw-attach-2") || len(queries) != 3 {
		t.Fatalf("sayfa: %+v %v", r, queries)
	}
	pages = nil

	// Hatalar.
	code, body = 400, `<Response><Errors><Error><Code>InvalidTransitGatewayID.NotFound</Code></Error></Errors></Response>`
	if r = run(`,"gateways":"` + a + `"`); r.Up || !strings.Contains(r.Message, "bulunamadı") {
		t.Fatalf("notfound: %+v", r)
	}
	code, body = 403, `<Response><Errors><Error><Code>UnauthorizedOperation</Code></Error></Errors></Response>`
	if r = run(""); r.Up || !strings.Contains(r.Message, "ec2:DescribeTransitGateways") {
		t.Fatalf("403: %+v", r)
	}
	if e := en(r); strings.Contains(e, "erişim") {
		t.Fatalf("en 403: %s", e)
	}
	code, body = 0, ""
	gws = "<bozuk"
	if r = run(""); r.Up {
		t.Fatalf("bozuk: %+v", r)
	}
}

func TestTGWNormalize(t *testing.T) {
	ch := tgwChecker{}
	base := `"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli"`
	n, err := ch.Normalize(json.RawMessage(`{` + base + `,"gateways":"arn:aws:ec2:eu-west-1:123456789012:transit-gateway/tgw-0123456789ABCDEF0\nhttps://eu-west-1.console.aws.amazon.com/vpcconsole/home?region=eu-west-1#TransitGatewayDetails:transitGatewayId=tgw-1234abcd, tgw-1234abcd"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c TGWConfig
	json.Unmarshal(n, &c)
	if c.Region != "eu-west-1" || c.Gateways != "tgw-0123456789abcdef0\ntgw-1234abcd" {
		t.Fatalf("normalize: %+v", c)
	}
	if got := ch.Target(n); got != "tgw-0123456789abcdef0 +1 (eu-west-1)" {
		t.Fatalf("target: %s", got)
	}
	for _, bad := range []string{
		`{` + base + `,"region":"eu-west-1","gateways":"tgw-xyz"}`,
		`{` + base + `,"gateways":"tgw-1234abcd"}`,
		`{` + base + `,"region":"eu-west-1","gateways":"arn:aws:ec2:eu-west-1:1:vpn-connection/vpn-1234abcd"}`,
		`{` + base + `,"region":"eu-west-1","api_url":"https://x/yol"}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		} else if i18n.Message("en", err.Error()) == err.Error() && strings.ContainsAny(err.Error(), "ğışçöüı") {
			t.Fatalf("çevirisiz hata: %s", err)
		}
	}
}
