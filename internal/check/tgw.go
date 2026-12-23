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

// AWS Transit Gateway ve ek (attachment) durumu izleyicisi. Sorgu API'si
// (GET https://ec2.{bölge}.amazonaws.com/?Action=DescribeTransitGateways ve
// DescribeTransitGatewayAttachments, Version=2016-11-15) AWS imza sürümü 4 ile
// (hizmet ec2) imzalanır; yanıt XML. Ağ geçitleri TransitGatewayId.N ile
// istenir; liste boşsa bölgedeki tümü okunur (deleted olanlar atlanır).
// Ekler transit-gateway-id süzgeciyle, NextToken ile en çok tgwMaxPages sayfa
// okunur. available ağ geçidi ve ekler başarılıdır; ağ geçidi deleting/deleted
// ya da bulunamazsa, ek failed/failing/rejected/rejecting ise düşürür; ileti
// ekin kimliğini, türünü (vpc, vpn, peering, connect, direct-connect-gateway)
// ve kaynağını yazar. pending/modifying/initiating beklenir; pendingAcceptance
// (karşı hesabın onayını bekleyen eş bağlantı) beklenir, pending_accept_down
// ile düşürür. deleting/deleted ekler sayılmaz. Örnek: kimlik (tgw-…), ARN
// (arn:aws:ec2:<bölge>:<hesap>:transit-gateway/tgw-…) ya da konsol adresi
// (…/vpcconsole/home?region=x#TransitGatewayDetails:transitGatewayId=tgw-…).
// Yalnız okunur (ec2:DescribeTransitGateways ve
// ec2:DescribeTransitGatewayAttachments izinleri yeter); yönlendirme izlenmez.

const (
	tgwMaxGateways = 20
	tgwMaxPages    = 5
)

var tgwIDRe = regexp.MustCompile(`^tgw-([0-9a-f]{8}|[0-9a-f]{17})$`)

type TGWConfig struct {
	Gateways          string `json:"gateways,omitempty"` // satır başına bir kimlik; boş = bölgedeki tümü
	Region            string `json:"region"`
	AccessKey         string `json:"access_key"`
	SecretKey         string `json:"secret_key"`
	SessionToken      string `json:"session_token,omitempty"`
	PendingAcceptDown bool   `json:"pending_accept_down,omitempty"`
	APIURL            string `json:"api_url,omitempty"`
	IgnoreTLS         bool   `json:"ignore_tls"`
}

type tgwChecker struct{}

func init() { Register("aws_tgw", tgwChecker{}) }

// tgwFromRef ARN ya da konsol adresinden ağ geçidi kimliğini ve bölgeyi ayıklar.
func tgwFromRef(s string) (id, region string, ok bool) {
	if strings.HasPrefix(s, "arn:") {
		p := strings.Split(s, ":")
		if len(p) != 6 || p[2] != "ec2" || !strings.HasPrefix(p[5], "transit-gateway/") {
			return "", "", false
		}
		id = strings.TrimPrefix(p[5], "transit-gateway/")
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
	i := strings.Index(strings.ToLower(f), "transitgatewayid=")
	if i < 0 {
		return "", "", false
	}
	f = f[i+len("transitgatewayid="):]
	if j := strings.IndexAny(f, ";&?"); j >= 0 {
		f = f[:j]
	}
	f = strings.TrimSpace(f)
	return f, region, f != ""
}

func (tgwChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c TGWConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	var ids []string
	seen := map[string]bool{}
	for _, p := range strings.FieldsFunc(c.Gateways, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' }) {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, "arn:") || strings.Contains(p, "://") {
			n, r, ok := tgwFromRef(p)
			if !ok {
				return nil, invalid("Transit Gateway kimliği ARN ya da konsol adresinden alınamadı (…#TransitGatewayDetails:transitGatewayId=tgw-…)")
			}
			p = n
			if strings.TrimSpace(c.Region) == "" {
				c.Region = r
			}
		}
		p = strings.ToLower(p)
		if !tgwIDRe.MatchString(p) {
			return nil, invalid("Transit Gateway kimliği geçersiz (tgw- ve 8 ya da 17 onaltılık karakter)")
		}
		if !seen[p] {
			seen[p] = true
			ids = append(ids, p)
		}
	}
	if len(ids) > tgwMaxGateways {
		return nil, invalid("En çok %d Transit Gateway yazılabilir", tgwMaxGateways)
	}
	c.Gateways = strings.Join(ids, "\n")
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
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("EC2 uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func tgwIDs(c TGWConfig) []string {
	if c.Gateways == "" {
		return nil
	}
	return strings.Split(c.Gateways, "\n")
}

func (tgwChecker) Target(raw json.RawMessage) string {
	var c TGWConfig
	json.Unmarshal(raw, &c)
	ids := tgwIDs(c)
	switch len(ids) {
	case 0:
		return "Transit Gateway (" + c.Region + ")"
	case 1:
		return ids[0] + " (" + c.Region + ")"
	}
	return ids[0] + " +" + strconv.Itoa(len(ids)-1) + " (" + c.Region + ")"
}

type tgwGateway struct {
	ID    string   `xml:"transitGatewayId"`
	State string   `xml:"state"`
	Tags  []vpnTag `xml:"tagSet>item"`
}

type tgwAttachment struct {
	ID           string   `xml:"transitGatewayAttachmentId"`
	Gateway      string   `xml:"transitGatewayId"`
	ResourceType string   `xml:"resourceType"`
	ResourceID   string   `xml:"resourceId"`
	State        string   `xml:"state"`
	Tags         []vpnTag `xml:"tagSet>item"`
}

func tgwName(id string, tags []vpnTag) string {
	for _, t := range tags {
		if t.Key == "Name" && strings.TrimSpace(t.Value) != "" {
			return id + " " + strings.TrimSpace(t.Value)
		}
	}
	return id
}

func (a tgwAttachment) label() string {
	s := tgwName(a.ID, a.Tags)
	d := a.ResourceType
	if a.ResourceID != "" {
		if d != "" {
			d += " "
		}
		d += a.ResourceID
	}
	if d != "" {
		s += " [" + d + "]"
	}
	return s
}

// tgwAttachKind ekin durumunu sınıflar: "down", "wait", "skip" ya da "" (sağlıklı).
func tgwAttachKind(state string, pendingAcceptDown bool) string {
	switch state {
	case "available":
		return ""
	case "deleting", "deleted":
		return "skip"
	case "pendingAcceptance":
		if pendingAcceptDown {
			return "down"
		}
		return "wait"
	case "pending", "modifying", "initiating", "initiatingRequest", "rollingBack":
		return "wait"
	}
	return "down" // failed, failing, rejected, rejecting, bilinmeyen
}

// tgwVerdict ağ geçidi ve ek durumlarını değerlendirir (saf).
func tgwVerdict(gws []tgwGateway, atts []tgwAttachment, c TGWConfig) (bool, string) {
	ids := tgwIDs(c)
	if len(ids) == 0 {
		var live []tgwGateway
		for _, g := range gws {
			if g.State != "deleted" {
				live = append(live, g)
			}
		}
		gws = live
	}
	if len(gws) == 0 {
		if len(ids) == 0 {
			return false, fmt.Sprintf("Transit Gateway: %s bölgesinde ağ geçidi yok", c.Region)
		}
		return false, fmt.Sprintf("Transit Gateway: %s bölgesinde bulunamadı: %s", c.Region, strings.Join(ids, ", "))
	}
	var missing []string
	if len(ids) > 0 {
		have := map[string]bool{}
		for _, g := range gws {
			have[g.ID] = true
		}
		for _, n := range ids {
			if !have[n] {
				missing = append(missing, n)
			}
		}
	}
	var bad, wait []string
	gwOK := map[string]bool{}
	for _, g := range gws {
		switch g.State {
		case "available":
			gwOK[g.ID] = true
		case "pending", "modifying":
			wait = append(wait, tgwName(g.ID, g.Tags)+" ("+g.State+")")
		default:
			st := g.State
			if st == "" {
				st = "?"
			}
			bad = append(bad, tgwName(g.ID, g.Tags)+" ("+st+")")
		}
	}
	nAtt := 0
	for _, a := range atts {
		if !gwOK[a.Gateway] {
			continue
		}
		switch tgwAttachKind(a.State, c.PendingAcceptDown) {
		case "skip":
			continue
		case "down":
			bad = append(bad, a.label()+" ("+a.State+")")
		case "wait":
			wait = append(wait, a.label()+" ("+a.State+")")
		}
		nAtt++
	}
	switch {
	case len(bad) > 0:
		return false, fmt.Sprintf("Transit Gateway: %d sorun: %s", len(bad), ec2Join(bad))
	case len(missing) > 0:
		return false, fmt.Sprintf("Transit Gateway: %s bölgesinde bulunamadı: %s", c.Region, strings.Join(missing, ", "))
	case len(wait) > 0:
		return true, fmt.Sprintf("Transit Gateway: %d bekleniyor: %s", len(wait), ec2Join(wait))
	case len(gws) == 1:
		return true, fmt.Sprintf("Transit Gateway: %s çalışıyor, %d ek sağlıklı", tgwName(gws[0].ID, gws[0].Tags), nAtt)
	}
	return true, fmt.Sprintf("Transit Gateway: %d ağ geçidi çalışıyor, %d ek sağlıklı", len(gws), nAtt)
}

func (tgwChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c TGWConfig
	json.Unmarshal(raw, &c)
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
	ids := tgwIDs(c)
	// call isteği gönderir; hata iletisi boş değilse sonuç odur.
	call := func(q url.Values, perm string) ([]byte, string) {
		q.Set("Version", "2016-11-15")
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep+"/?"+strings.ReplaceAll(q.Encode(), "+", "%20"), nil)
		if err != nil {
			return nil, describeErr(ctx, err)
		}
		awsSignV4(req, nil, c.Region, "ec2", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
		resp, err := client.Do(req)
		if err != nil {
			return nil, describeErr(ctx, err)
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return nil, fmt.Sprintf("EC2 yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode)
		}
		if resp.StatusCode == http.StatusOK {
			return b, ""
		}
		var e struct {
			Code string `xml:"Errors>Error>Code"`
		}
		xml.Unmarshal(b, &e)
		typ := e.Code
		switch {
		case typ == "AuthFailure", typ == "InvalidClientTokenId", typ == "SignatureDoesNotMatch", typ == "IncompleteSignature",
			typ == "ExpiredToken", typ == "RequestExpired":
			return nil, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ)
		case typ == "UnauthorizedOperation", typ == "AccessDenied", typ == "AccessDeniedException",
			typ == "" && resp.StatusCode == http.StatusForbidden:
			return nil, fmt.Sprintf("AWS erişim reddi: kimlikte %s izni olmalı", perm)
		case typ == "RequestLimitExceeded", typ == "Throttling", resp.StatusCode == http.StatusTooManyRequests:
			return nil, "AWS istek sınırı aşıldı: denetim aralığını artırın"
		case typ == "InvalidTransitGatewayID.NotFound", typ == "InvalidTransitGatewayID.Malformed":
			return nil, fmt.Sprintf("Transit Gateway: %s bölgesinde bulunamadı: %s", c.Region, strings.Join(ids, ", "))
		}
		return nil, fmt.Sprintf("Yanıt EC2 API'si gibi görünmüyor (HTTP %d)", resp.StatusCode)
	}
	notEC2 := fmt.Sprintf("Yanıt EC2 API'si gibi görünmüyor (HTTP %d)", http.StatusOK)

	q := url.Values{}
	q.Set("Action", "DescribeTransitGateways")
	for i, n := range ids {
		q.Set("TransitGatewayIds."+strconv.Itoa(i+1), n)
	}
	b, m := call(q, "ec2:DescribeTransitGateways")
	if m != "" {
		return res(false, m)
	}
	var gout struct {
		XMLName xml.Name     `xml:"DescribeTransitGatewaysResponse"`
		Set     []tgwGateway `xml:"transitGatewaySet>item"`
	}
	if xml.Unmarshal(b, &gout) != nil {
		return res(false, notEC2)
	}
	var live []string
	for _, g := range gout.Set {
		if g.State == "available" {
			live = append(live, g.ID)
		}
	}
	var atts []tgwAttachment
	if len(live) > 0 {
		token := ""
		for page := 0; page < tgwMaxPages; page++ {
			q := url.Values{}
			q.Set("Action", "DescribeTransitGatewayAttachments")
			q.Set("MaxResults", "1000")
			q.Set("Filter.1.Name", "transit-gateway-id")
			for i, n := range live {
				q.Set("Filter.1.Value."+strconv.Itoa(i+1), n)
			}
			if token != "" {
				q.Set("NextToken", token)
			}
			b, m := call(q, "ec2:DescribeTransitGatewayAttachments")
			if m != "" {
				return res(false, m)
			}
			var aout struct {
				XMLName xml.Name        `xml:"DescribeTransitGatewayAttachmentsResponse"`
				Set     []tgwAttachment `xml:"transitGatewayAttachments>item"`
				Next    string          `xml:"nextToken"`
			}
			if xml.Unmarshal(b, &aout) != nil {
				return res(false, notEC2)
			}
			atts = append(atts, aout.Set...)
			token = strings.TrimSpace(aout.Next)
			if token == "" {
				break
			}
		}
	}
	return res(tgwVerdict(gout.Set, atts, c))
}
