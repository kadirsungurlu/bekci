package check

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS Network Firewall durumu izleyicisi. Güvenlik duvarı
// NetworkFirewall_20201112.DescribeFirewall (JSON 1.0 POST, AWS imza sürümü 4,
// hizmet network-firewall) ile okunur. FirewallStatus.Status READY ve
// ConfigurationSyncStateSummary IN_SYNC başarılı; PROVISIONING ve PENDING
// beklenir (transient_max_min verilirse bundan uzun süren durum düşürür);
// DELETING ve CAPACITY_CONSTRAINED düşürür. SyncStates altındaki her
// erişilebilirlik bölgesinin uç nokta eşlemesi (Attachment) FAILED ya da
// ERROR ise de düşer (StatusMessage iletide); CREATING/SCALING/DELETING not
// olur. Güvenlik duvarı: ad + bölge, ARN
// (arn:aws:network-firewall:<bölge>:<hesap>:firewall/<ad>) ya da ARN içeren
// konsol adresi. Yalnız okunur (network-firewall:DescribeFirewall);
// yönlendirme izlenmez.

var nfwNameRe = regexp.MustCompile(`^[A-Za-z0-9-]{1,128}$`)

var nfwARNRe = regexp.MustCompile(`arn:aws[a-z-]*:network-firewall:([a-z]{2}(?:-[a-z]+)+-[0-9]{1,2}):[0-9]{12}:firewall/([A-Za-z0-9-]{1,128})`)

var nfwSepRe = regexp.MustCompile(`[#:;&?]`)

type NetworkFirewallConfig struct {
	Firewall        string `json:"firewall"`
	Region          string `json:"region"`
	AccessKey       string `json:"access_key"`
	SecretKey       string `json:"secret_key"`
	SessionToken    string `json:"session_token,omitempty"`
	TransientMaxMin int    `json:"transient_max_min,omitempty"`
	APIURL          string `json:"api_url,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type networkFirewallChecker struct{}

func init() { Register("aws_network_firewall", networkFirewallChecker{}) }

// nfwRef ARN'den ya da ARN içeren konsol adresinden
// (…/vpcconsole/home?region=x#NetworkFirewallDetails:arn=<ARN>) ya da
// firewallName=<ad> parçasından adı ve bölgeyi ayıklar.
func nfwRef(s string) (name, region string, ok bool) {
	if strings.HasPrefix(s, "arn:") {
		m := nfwARNRe.FindStringSubmatch(s)
		if m == nil || m[0] != s {
			return "", "", false
		}
		return m[2], m[1], true
	}
	u, err := url.Parse(s)
	if err != nil || !strings.Contains(u.Hostname(), "console.aws.amazon.com") {
		return "", "", false
	}
	dec, _ := url.QueryUnescape(u.Fragment)
	if m := nfwARNRe.FindStringSubmatch(dec); m != nil {
		return m[2], m[1], true
	}
	for _, p := range nfwSepRe.Split(dec, -1) {
		if k, v, found := strings.Cut(p, "="); found && strings.EqualFold(k, "firewallName") && nfwNameRe.MatchString(v) {
			name = v
		}
	}
	if name == "" {
		return "", "", false
	}
	region = u.Query().Get("region")
	if region == "" {
		if h := strings.SplitN(u.Hostname(), ".", 2); len(h) == 2 && strings.HasPrefix(h[1], "console.aws.amazon.com") && awsRegionRe.MatchString(h[0]) {
			region = h[0]
		}
	}
	return name, region, true
}

func (networkFirewallChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c NetworkFirewallConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Firewall = strings.TrimSpace(c.Firewall)
	if c.Firewall == "" {
		return nil, invalid("Network Firewall güvenlik duvarı adı gerekli")
	}
	if strings.HasPrefix(c.Firewall, "arn:") || strings.Contains(c.Firewall, "://") {
		n, r, ok := nfwRef(c.Firewall)
		if !ok {
			return nil, invalid("Network Firewall adı, ARN ya da konsol adresinden alınamadı (ör. ana-guvenlik-duvari)")
		}
		c.Firewall = n
		if strings.TrimSpace(c.Region) == "" {
			c.Region = r
		}
	}
	if !nfwNameRe.MatchString(c.Firewall) {
		return nil, invalid("Network Firewall güvenlik duvarı adı geçersiz")
	}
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
	if c.TransientMaxMin < 0 || c.TransientMaxMin > 10080 {
		return nil, invalid("Geçici durum sınırı 0 ile 10080 dakika arasında olmalı")
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("Network Firewall uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (networkFirewallChecker) Target(raw json.RawMessage) string {
	var c NetworkFirewallConfig
	json.Unmarshal(raw, &c)
	return "Network Firewall " + c.Firewall + " (" + c.Region + ")"
}

type nfwAttachment struct {
	SubnetId      string `json:"SubnetId"`
	EndpointId    string `json:"EndpointId"`
	Status        string `json:"Status"`
	StatusMessage string `json:"StatusMessage"`
}

type nfwStatus struct {
	Status      string `json:"Status"`
	SyncSummary string `json:"ConfigurationSyncStateSummary"`
	SyncStates  map[string]struct {
		Attachment *nfwAttachment `json:"Attachment"`
	} `json:"SyncStates"`
}

type nfwDesc struct {
	Firewall *struct {
		FirewallName string `json:"FirewallName"`
		VpcId        string `json:"VpcId"`
	} `json:"Firewall"`
	Status *nfwStatus `json:"FirewallStatus"`
}

// nfwVerdict güvenlik duvarı durumunu değerlendirir (saf). since: geçici
// durumun ilk görülme anı (sıfır = bilinmiyor).
func nfwVerdict(d nfwDesc, c NetworkFirewallConfig, since, now time.Time) (bool, string) {
	name, vpc := c.Firewall, ""
	if d.Firewall != nil {
		if d.Firewall.FirewallName != "" {
			name = d.Firewall.FirewallName
		}
		vpc = d.Firewall.VpcId
	}
	st := strings.ToUpper(strings.TrimSpace(d.Status.Status))
	sync := strings.ToUpper(strings.TrimSpace(d.Status.SyncSummary))
	long := func() (bool, int) {
		if c.TransientMaxMin > 0 && !since.IsZero() {
			if x := now.Sub(since); x >= time.Duration(c.TransientMaxMin)*time.Minute {
				return true, int(x.Minutes())
			}
		}
		return false, 0
	}
	switch st {
	case "READY":
	case "PROVISIONING":
		if l, m := long(); l {
			return false, fmt.Sprintf("Network Firewall: %s %d dakikadır hazırlanıyor", name, m)
		}
		return true, fmt.Sprintf("Network Firewall: %s hazırlanıyor, bekleniyor", name)
	default:
		return false, fmt.Sprintf("Network Firewall: %s %s durumunda", name, st)
	}
	zones := make([]string, 0, len(d.Status.SyncStates))
	for z := range d.Status.SyncStates {
		zones = append(zones, z)
	}
	sort.Strings(zones)
	ready, notes := 0, []string{}
	for _, z := range zones {
		a := d.Status.SyncStates[z].Attachment
		if a == nil {
			continue
		}
		as := strings.ToUpper(strings.TrimSpace(a.Status))
		switch as {
		case "READY":
			ready++
		case "FAILED", "ERROR":
			if why := smReason(a.StatusMessage); why != "" {
				return false, fmt.Sprintf("Network Firewall: %s uç noktası %s bölgesinde %s durumunda: %s", name, z, as, why)
			}
			return false, fmt.Sprintf("Network Firewall: %s uç noktası %s bölgesinde %s durumunda", name, z, as)
		default:
			notes = append(notes, z+" "+as)
		}
	}
	switch sync {
	case "IN_SYNC", "":
	case "PENDING":
		if l, m := long(); l {
			return false, fmt.Sprintf("Network Firewall: %s yapılandırması %d dakikadır eşitlenmedi", name, m)
		}
		return true, fmt.Sprintf("Network Firewall: %s hazır, yapılandırma eşitleniyor", name)
	default:
		return false, fmt.Sprintf("Network Firewall: %s yapılandırma eşitlemesi %s durumunda", name, sync)
	}
	if ready == 0 && len(notes) == 0 {
		return false, fmt.Sprintf("Network Firewall: %s hazır ama hiç uç noktası yok", name)
	}
	run := strings.Join(notes, ", ")
	switch {
	case vpc != "" && run != "":
		return true, fmt.Sprintf("Network Firewall: %s hazır (%s), %d uç nokta etkin; süren: %s", name, vpc, ready, run)
	case vpc != "":
		return true, fmt.Sprintf("Network Firewall: %s hazır (%s), %d uç nokta etkin", name, vpc, ready)
	case run != "":
		return true, fmt.Sprintf("Network Firewall: %s hazır, %d uç nokta etkin; süren: %s", name, ready, run)
	}
	return true, fmt.Sprintf("Network Firewall: %s hazır, %d uç nokta etkin", name, ready)
}

var nfwSince = &mskClock{m: map[string]mskSeen{}}

func (networkFirewallChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c NetworkFirewallConfig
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
	if !nfwNameRe.MatchString(c.Firewall) || !awsRegionRe.MatchString(c.Region) {
		return res(false, "Network Firewall güvenlik duvarı adı geçersiz")
	}
	ep := c.APIURL
	if ep == "" {
		ep = "https://network-firewall." + c.Region + ".amazonaws.com"
		if strings.HasPrefix(c.Region, "cn-") {
			ep += ".cn"
		}
	}
	body, _ := json.Marshal(map[string]any{"FirewallName": c.Firewall})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.0")
	req.Header.Set("X-Amz-Target", "NetworkFirewall_20201112.DescribeFirewall")
	awsSignV4(req, body, c.Region, "network-firewall", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("Network Firewall yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		switch typ := sfnErrType(resp, b); typ {
		case "ResourceNotFoundException":
			return res(false, fmt.Sprintf("Network Firewall: %s güvenlik duvarı %s bölgesinde bulunamadı", c.Firewall, c.Region))
		case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "IncompleteSignatureException", "ExpiredTokenException", "InvalidClientTokenId", "MissingAuthenticationToken":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case "AccessDeniedException":
			return res(false, "AWS erişim reddi: kimlikte network-firewall:DescribeFirewall izni olmalı")
		case "ThrottlingException":
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt Network Firewall API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out nfwDesc
	if json.Unmarshal(b, &out) != nil || out.Status == nil || out.Status.Status == "" {
		return res(false, fmt.Sprintf("Yanıt Network Firewall API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	now := time.Now()
	st := strings.ToUpper(strings.TrimSpace(out.Status.Status)) + "/" + strings.ToUpper(strings.TrimSpace(out.Status.SyncSummary))
	tr := strings.HasPrefix(st, "PROVISIONING/") || st == "READY/PENDING"
	since := nfwSince.mark(c.Region+"/"+c.Firewall, st, tr, now)
	return res(nfwVerdict(out, c, since, now))
}
