package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS Site-to-Site VPN tünel durumu izleyicisi. Sorgu API'si
// (GET https://ec2.{bölge}.amazonaws.com/?Action=DescribeVpnConnections
// &Version=2016-11-15) AWS imza sürümü 4 ile (hizmet ec2) imzalanır; yanıt
// XML. Bağlantılar VpnConnectionId.N ile istenir; liste boşsa bölgedeki tüm
// bağlantılar okunur (deleted olanlar atlanır; API sayfalama yapmaz).
// available bağlantıda açık (UP) tünel sayısı min_tunnels altındaysa (varsayılan
// 1) düşürür; ileti ilk kapalı tünelin dış IP'sini ve AWS iletisini yazar.
// Tünellerden biri kapalı ama sınırın üstündeyse başarılı sayılır, iletide
// "yedeklilik yok" notu geçer. pending beklenir; deleting/deleted ve adı
// verilen ama bulunamayan bağlantı düşürür. Örnek: kimlik (vpn-…), ARN
// (arn:aws:ec2:<bölge>:<hesap>:vpn-connection/vpn-…) ya da konsol adresi
// (…/vpcconsole/home?region=x#VpnConnectionDetails:VpnConnectionId=vpn-…).
// Yalnız okunur (ec2:DescribeVpnConnections izni yeter); yönlendirme izlenmez.

const vpnMaxConnections = 50

var vpnIDRe = regexp.MustCompile(`^vpn-([0-9a-f]{8}|[0-9a-f]{17})$`)

type VPNConfig struct {
	Connections  string `json:"connections,omitempty"` // satır başına bir kimlik; boş = bölgedeki tümü
	Region       string `json:"region"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	MinTunnels   int    `json:"min_tunnels,omitempty"` // 1-2; 0 = 1
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type vpnChecker struct{}

func init() { Register("aws_vpn", vpnChecker{}) }

// vpnFromRef ARN ya da konsol adresinden bağlantı kimliğini ve bölgeyi ayıklar.
func vpnFromRef(s string) (id, region string, ok bool) {
	if strings.HasPrefix(s, "arn:") {
		p := strings.Split(s, ":")
		if len(p) != 6 || p[2] != "ec2" || !strings.HasPrefix(p[5], "vpn-connection/") {
			return "", "", false
		}
		id = strings.TrimPrefix(p[5], "vpn-connection/")
		return id, p[3], id != ""
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", "", false
	}
	if m := amplifyConsoleRe.FindStringSubmatch(strings.ToLower(u.Hostname())); m != nil {
		region = m[1]
	}
	if r := u.Query().Get("region"); r != "" {
		region = r
	}
	f := u.Fragment
	i := strings.Index(strings.ToLower(f), "vpnconnectionid=")
	if i < 0 {
		return "", "", false
	}
	f = f[i+len("vpnconnectionid="):]
	if j := strings.IndexAny(f, ";&?"); j >= 0 {
		f = f[:j]
	}
	f = strings.TrimSpace(f)
	return f, region, f != ""
}

func (vpnChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c VPNConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	var ids []string
	seen := map[string]bool{}
	for _, p := range strings.FieldsFunc(c.Connections, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' }) {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, "arn:") || strings.Contains(p, "://") {
			n, r, ok := vpnFromRef(p)
			if !ok {
				return nil, invalid("VPN bağlantı kimliği ARN ya da konsol adresinden alınamadı (…#VpnConnectionDetails:VpnConnectionId=vpn-…)")
			}
			p = n
			if strings.TrimSpace(c.Region) == "" {
				c.Region = r
			}
		}
		p = strings.ToLower(p)
		if !vpnIDRe.MatchString(p) {
			return nil, invalid("VPN bağlantı kimliği geçersiz (vpn- ve 8 ya da 17 onaltılık karakter)")
		}
		if !seen[p] {
			seen[p] = true
			ids = append(ids, p)
		}
	}
	if len(ids) > vpnMaxConnections {
		return nil, invalid("En çok %d VPN bağlantısı yazılabilir", vpnMaxConnections)
	}
	c.Connections = strings.Join(ids, "\n")
	c.Region = strings.ToLower(strings.TrimSpace(c.Region))
	if !awsRegionRe.MatchString(c.Region) {
		return nil, invalid("AWS bölgesi geçersiz (ör. eu-central-1)")
	}
	c.AccessKey = strings.TrimSpace(c.AccessKey)
	if !awsAccessKeyRe.MatchString(c.AccessKey) {
		return nil, invalid("AWS erişim anahtarı geçersiz")
	}
	c.SecretKey = strings.TrimSpace(c.SecretKey)
	if c.SecretKey == "" {
		return nil, invalid("AWS gizli anahtarı gerekli")
	}
	if len(c.SecretKey) > 200 || strings.ContainsAny(c.SecretKey, " \t\r\n") {
		return nil, invalid("AWS gizli anahtarı geçersiz")
	}
	c.SessionToken = strings.TrimSpace(c.SessionToken)
	if len(c.SessionToken) > 4096 || strings.ContainsAny(c.SessionToken, " \t\r\n") {
		return nil, invalid("AWS oturum belirteci geçersiz")
	}
	if c.MinTunnels == 0 {
		c.MinTunnels = 1
	}
	if c.MinTunnels < 1 || c.MinTunnels > 2 {
		return nil, invalid("En az açık tünel 1 ya da 2 olmalı")
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("EC2 uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func vpnIDs(c VPNConfig) []string {
	if c.Connections == "" {
		return nil
	}
	return strings.Split(c.Connections, "\n")
}

func (vpnChecker) Target(raw json.RawMessage) string {
	var c VPNConfig
	json.Unmarshal(raw, &c)
	ids := vpnIDs(c)
	switch len(ids) {
	case 0:
		return "VPN (" + c.Region + ")"
	case 1:
		return ids[0] + " (" + c.Region + ")"
	}
	return ids[0] + " +" + strconv.Itoa(len(ids)-1) + " (" + c.Region + ")"
}

type vpnTunnel struct {
	IP      string `xml:"outsideIpAddress"`
	Status  string `xml:"status"`
	Message string `xml:"statusMessage"`
}

type vpnTag struct {
	Key   string `xml:"key"`
	Value string `xml:"value"`
}

type vpnConn struct {
	ID      string      `xml:"vpnConnectionId"`
	State   string      `xml:"state"`
	Tunnels []vpnTunnel `xml:"vgwTelemetry>item"`
	Tags    []vpnTag    `xml:"tagSet>item"`
}

func (x vpnConn) label() string {
	for _, t := range x.Tags {
		if t.Key == "Name" && strings.TrimSpace(t.Value) != "" {
			return x.ID + " " + strings.TrimSpace(t.Value)
		}
	}
	return x.ID
}

// vpnProblem bağlantının sorununu döndürür: kind "down", "wait", "warn" ya da "" (sağlıklı).
func vpnProblem(x vpnConn, minUp int) (kind, why string) {
	switch x.State {
	case "available":
	case "pending":
		return "wait", "pending"
	case "":
		return "down", "?"
	default: // deleting, deleted
		return "down", x.State
	}
	up := 0
	var first *vpnTunnel
	for i, t := range x.Tunnels {
		if strings.EqualFold(t.Status, "UP") {
			up++
		} else if first == nil {
			first = &x.Tunnels[i]
		}
	}
	if minUp > len(x.Tunnels) && len(x.Tunnels) > 0 {
		minUp = len(x.Tunnels)
	}
	why = fmt.Sprintf("%d/%d up", up, len(x.Tunnels))
	if first != nil {
		why += "; " + first.IP + " " + strings.ToUpper(strings.TrimSpace(first.Status))
		if m := strings.TrimSpace(first.Message); m != "" {
			if len(m) > 120 {
				m = m[:120] + "…"
			}
			why += ": " + m
		}
	}
	switch {
	case len(x.Tunnels) == 0 || up < minUp:
		return "down", why
	case first != nil:
		return "warn", why
	}
	return "", why
}

// vpnVerdict bağlantı durumlarını değerlendirir (saf).
func vpnVerdict(conns []vpnConn, c VPNConfig) (bool, string) {
	ids := vpnIDs(c)
	if len(ids) == 0 {
		// Bölgedeki tümü: silinmiş bağlantılar bir süre listede kalır, sayılmaz.
		var live []vpnConn
		for _, x := range conns {
			if x.State != "deleted" {
				live = append(live, x)
			}
		}
		conns = live
	}
	if len(conns) == 0 {
		if len(ids) == 0 {
			return false, fmt.Sprintf("VPN: %s bölgesinde bağlantı yok", c.Region)
		}
		return false, fmt.Sprintf("VPN: bağlantı %s bölgesinde bulunamadı: %s", c.Region, strings.Join(ids, ", "))
	}
	var missing []string
	if len(ids) > 0 {
		have := map[string]bool{}
		for _, x := range conns {
			have[x.ID] = true
		}
		for _, n := range ids {
			if !have[n] {
				missing = append(missing, n)
			}
		}
	}
	var bad, wait, warn []string
	okWhy := ""
	for _, x := range conns {
		k, why := vpnProblem(x, c.MinTunnels)
		switch k {
		case "down":
			bad = append(bad, x.label()+" ("+why+")")
		case "wait":
			wait = append(wait, x.label()+" ("+why+")")
		case "warn":
			warn = append(warn, x.label()+" ("+why+")")
		default:
			okWhy = why
		}
	}
	switch {
	case len(bad) > 0:
		return false, fmt.Sprintf("VPN: %d/%d bağlantı sorunlu: %s", len(bad), len(conns), ec2Join(bad))
	case len(missing) > 0:
		return false, fmt.Sprintf("VPN: bağlantı %s bölgesinde bulunamadı: %s", c.Region, strings.Join(missing, ", "))
	case len(wait) > 0:
		return true, fmt.Sprintf("VPN: %d bağlantı sağlıklı, %d bağlantı bekleniyor: %s", len(conns)-len(wait), len(wait), ec2Join(wait))
	case len(warn) > 0:
		return true, fmt.Sprintf("VPN: %d bağlantı çalışıyor; yedeklilik yok: %s", len(conns), ec2Join(warn))
	case len(conns) == 1:
		return true, fmt.Sprintf("VPN: %s tüneller açık (%s)", conns[0].label(), okWhy)
	}
	return true, fmt.Sprintf("VPN: %d bağlantının tümünde tüneller açık", len(conns))
}

func (vpnChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c VPNConfig
	json.Unmarshal(raw, &c)
	if c.MinTunnels == 0 {
		c.MinTunnels = 1
	}
	client := &http.Client{
		Transport: &http.Transport{
			Proxy:             http.ProxyFromEnvironment,
			DialContext:       netguard.DialContext,
			DisableKeepAlives: true,
			TLSClientConfig:   &tls.Config{InsecureSkipVerify: c.IgnoreTLS},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	start := time.Now()
	res := func(up bool, m string) Result {
		return Result{Up: up, PingMs: time.Since(start).Milliseconds(), Message: m}
	}
	ep := c.APIURL
	if ep == "" {
		ep = ec2Endpoint(c.Region)
	}
	ids := vpnIDs(c)
	q := url.Values{}
	q.Set("Action", "DescribeVpnConnections")
	q.Set("Version", "2016-11-15")
	for i, n := range ids {
		q.Set("VpnConnectionId."+strconv.Itoa(i+1), n)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep+"/?"+strings.ReplaceAll(q.Encode(), "+", "%20"), nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	awsSignV4(req, nil, c.Region, "ec2", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("EC2 yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Code string `xml:"Errors>Error>Code"`
		}
		xml.Unmarshal(b, &e)
		typ := e.Code
		switch {
		case typ == "AuthFailure", typ == "InvalidClientTokenId", typ == "SignatureDoesNotMatch", typ == "IncompleteSignature",
			typ == "ExpiredToken", typ == "RequestExpired":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case typ == "UnauthorizedOperation", typ == "AccessDenied", typ == "AccessDeniedException",
			typ == "" && resp.StatusCode == http.StatusForbidden:
			return res(false, "AWS erişim reddi: kimlikte ec2:DescribeVpnConnections izni olmalı")
		case typ == "RequestLimitExceeded", typ == "Throttling", resp.StatusCode == http.StatusTooManyRequests:
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		case typ == "InvalidVpnConnectionID.NotFound", typ == "InvalidVpnConnectionID.Malformed":
			return res(false, fmt.Sprintf("VPN: bağlantı %s bölgesinde bulunamadı: %s", c.Region, strings.Join(ids, ", ")))
		}
		return res(false, fmt.Sprintf("Yanıt EC2 API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		XMLName xml.Name  `xml:"DescribeVpnConnectionsResponse"`
		Set     []vpnConn `xml:"vpnConnectionSet>item"`
	}
	if xml.Unmarshal(b, &out) != nil {
		return res(false, fmt.Sprintf("Yanıt EC2 API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	return res(vpnVerdict(out.Set, c))
}
