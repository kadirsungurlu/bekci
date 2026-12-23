package check

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestNetworkFirewallCheck(t *testing.T) {
	var desc, body, gotBody string
	code := 0
	h := func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-amz-json-1.0" || r.Header.Get("X-Amz-Target") != "NetworkFirewall_20201112.DescribeFirewall" || !strings.Contains(r.Header.Get("Authorization"), "/eu-central-1/network-firewall/aws4_request") {
			w.WriteHeader(400)
			w.Write([]byte(`{"__type":"UnrecognizedClientException"}`))
			return
		}
		if code != 0 {
			w.WriteHeader(code)
			w.Write([]byte(body))
			return
		}
		w.Write([]byte(desc))
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	ch := networkFirewallChecker{}
	run := func(extra string) Result {
		cfg := `{"firewall":"arn:aws:network-firewall:eu-central-1:123456789012:firewall/ana-gd","access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli","api_url":"` + srv.URL + `"` + extra + `}`
		n, err := ch.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatalf("normalize: %v", err)
		}
		return ch.Check(context.Background(), n)
	}
	en := func(r Result) string { return i18n.Message("en", r.Message) }
	fw := `{"Firewall":{"FirewallName":"ana-gd","VpcId":"vpc-0abc"},"FirewallStatus":`
	att := func(z, st, msg string) string {
		return `"` + z + `":{"Attachment":{"SubnetId":"subnet-1","EndpointId":"vpce-1","Status":"` + st + `","StatusMessage":"` + msg + `"}}`
	}

	desc = fw + `{"Status":"READY","ConfigurationSyncStateSummary":"IN_SYNC","SyncStates":{` + att("eu-central-1a", "READY", "") + `,` + att("eu-central-1b", "READY", "") + `}}}`
	r := run("")
	if !r.Up || !strings.Contains(r.Message, "ana-gd hazır (vpc-0abc), 2 uç nokta etkin") || !strings.Contains(gotBody, `"FirewallName":"ana-gd"`) {
		t.Fatalf("hazır: %+v %s", r, gotBody)
	}
	if e := en(r); !strings.Contains(e, "ana-gd is ready (vpc-0abc), 2 endpoints active") {
		t.Fatalf("en: %s", e)
	}
	desc = fw + `{"Status":"READY","ConfigurationSyncStateSummary":"IN_SYNC","SyncStates":{` + att("eu-central-1a", "READY", "") + `,` + att("eu-central-1b", "FAILED", "Subnet has no free IP\\nikinci") + `}}}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "uç noktası eu-central-1b bölgesinde FAILED durumunda: Subnet has no free IP") || strings.Contains(r.Message, "ikinci") {
		t.Fatalf("eşleme: %+v", r)
	}
	if e := en(r); !strings.Contains(e, "endpoint of ana-gd in zone eu-central-1b is in state FAILED: Subnet") {
		t.Fatalf("en: %s", e)
	}
	desc = fw + `{"Status":"READY","ConfigurationSyncStateSummary":"IN_SYNC","SyncStates":{` + att("eu-central-1a", "READY", "") + `,` + att("eu-central-1b", "SCALING", "") + `}}}`
	if r = run(""); !r.Up || !strings.Contains(r.Message, "1 uç nokta etkin; süren: eu-central-1b SCALING") {
		t.Fatalf("ölçekleniyor: %+v", r)
	}
	if e := en(r); !strings.Contains(e, "1 endpoints active; in progress: eu-central-1b SCALING") {
		t.Fatalf("en: %s", e)
	}
	desc = fw + `{"Status":"READY","ConfigurationSyncStateSummary":"CAPACITY_CONSTRAINED","SyncStates":{` + att("eu-central-1a", "READY", "") + `}}}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "yapılandırma eşitlemesi CAPACITY_CONSTRAINED durumunda") {
		t.Fatalf("kapasite: %+v", r)
	}
	desc = fw + `{"Status":"READY","ConfigurationSyncStateSummary":"PENDING","SyncStates":{` + att("eu-central-1a", "READY", "") + `}}}`
	if r = run(`,"transient_max_min":5`); !r.Up || !strings.Contains(r.Message, "yapılandırma eşitleniyor") {
		t.Fatalf("eşitleniyor: %+v", r)
	}
	desc = fw + `{"Status":"DELETING","ConfigurationSyncStateSummary":"PENDING"}}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "ana-gd DELETING durumunda") {
		t.Fatalf("siliniyor: %+v", r)
	}
	if e := en(r); !strings.Contains(e, "ana-gd is in state DELETING") {
		t.Fatalf("en: %s", e)
	}
	desc = fw + `{"Status":"PROVISIONING","ConfigurationSyncStateSummary":"PENDING"}}`
	if r = run(""); !r.Up || !strings.Contains(r.Message, "hazırlanıyor, bekleniyor") {
		t.Fatalf("hazırlanıyor: %+v", r)
	}
	desc = fw + `{"Status":"READY","ConfigurationSyncStateSummary":"IN_SYNC","SyncStates":{}}}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "hiç uç noktası yok") {
		t.Fatalf("uçsuz: %+v", r)
	}
	code, body = 400, `{"__type":"ResourceNotFoundException","Message":"not found"}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "ana-gd güvenlik duvarı eu-central-1 bölgesinde bulunamadı") {
		t.Fatalf("bulunamadı: %+v", r)
	}
	if e := en(r); !strings.Contains(e, "firewall ana-gd was not found in region eu-central-1") {
		t.Fatalf("en: %s", e)
	}
	body = `{"__type":"AccessDeniedException"}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "network-firewall:DescribeFirewall") {
		t.Fatalf("erişim: %+v", r)
	}
	code, body = 302, ""
	if r = run(""); r.Up || !strings.Contains(r.Message, "yönlendirme") {
		t.Fatalf("yönlendirme: %+v", r)
	}
	code, body = 500, "<html>"
	if r = run(""); r.Up || !strings.Contains(r.Message, "Network Firewall API'si gibi görünmüyor (HTTP 500)") {
		t.Fatalf("yabancı: %+v", r)
	}
	code, desc = 0, `{}`
	if r = run(""); r.Up || !strings.Contains(r.Message, "HTTP 200") {
		t.Fatalf("boş: %+v", r)
	}
}

func TestNetworkFirewallVerdictTransient(t *testing.T) {
	now := time.Now()
	c := NetworkFirewallConfig{Firewall: "a", TransientMaxMin: 10}
	d := nfwDesc{Status: &nfwStatus{Status: "PROVISIONING"}}
	if up, m := nfwVerdict(d, c, now.Add(-11*time.Minute), now); up || !strings.Contains(m, "11 dakikadır hazırlanıyor") {
		t.Fatalf("uzun: %v %s", up, m)
	}
	if e := i18n.Message("en", "Network Firewall: a 11 dakikadır hazırlanıyor"); !strings.Contains(e, "has been provisioning for 11 minutes") {
		t.Fatalf("en: %s", e)
	}
	if up, _ := nfwVerdict(d, c, now.Add(-3*time.Minute), now); !up {
		t.Fatal("kısa düşmemeli")
	}
	d = nfwDesc{Status: &nfwStatus{Status: "READY", SyncSummary: "PENDING"}}
	if up, m := nfwVerdict(d, c, now.Add(-12*time.Minute), now); up || !strings.Contains(m, "12 dakikadır eşitlenmedi") {
		t.Fatalf("eşitleme uzun: %v %s", up, m)
	}
}

func TestNetworkFirewallNormalize(t *testing.T) {
	ch := networkFirewallChecker{}
	base := `,"access_key":"AKIAIOSFODNN7EXAMPLE","secret_key":"gizli"}`
	ok := map[string][2]string{
		`{"firewall":"ana-gd","region":"eu-west-1"`:                                   {"ana-gd", "eu-west-1"},
		`{"firewall":"arn:aws:network-firewall:us-east-1:123456789012:firewall/Gd-2"`: {"Gd-2", "us-east-1"},
		`{"firewall":"https://eu-central-1.console.aws.amazon.com/vpcconsole/home?region=eu-central-1#NetworkFirewallDetails:arn=arn%3Aaws%3Anetwork-firewall%3Aeu-central-1%3A123456789012%3Afirewall%2Fgd-3"`: {"gd-3", "eu-central-1"},
		`{"firewall":"https://console.aws.amazon.com/vpcconsole/home?region=ap-south-1#NetworkFirewallDetails:firewallName=gd-4"`:                                                                               {"gd-4", "ap-south-1"},
	}
	for in, want := range ok {
		n, err := ch.Normalize(json.RawMessage(in + base))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c NetworkFirewallConfig
		json.Unmarshal(n, &c)
		if c.Firewall != want[0] || c.Region != want[1] {
			t.Fatalf("%s: %+v", in, c)
		}
	}
	bad := []string{
		`{"firewall":""`,
		`{"firewall":"ana gd","region":"eu-west-1"`,
		`{"firewall":"gd_1","region":"eu-west-1"`,
		`{"firewall":"gd"`,
		`{"firewall":"arn:aws:network-firewall:us-east-1:123456789012:firewall-policy/p"`,
		`{"firewall":"https://example.com/#firewallName=a","region":"eu-west-1"`,
		`{"firewall":"a","region":"eu-west-1","transient_max_min":20000`,
		`{"firewall":"a","region":"eu-west-1","api_url":"https://x/yol"`,
	}
	for _, in := range bad {
		if _, err := ch.Normalize(json.RawMessage(in + base)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", in)
		}
	}
	if got := ch.Target(json.RawMessage(`{"firewall":"a","region":"eu-west-1"}`)); got != "Network Firewall a (eu-west-1)" {
		t.Fatal(got)
	}
}
