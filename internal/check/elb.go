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

// AWS Elastic Load Balancing hedef grubu sağlığı izleyicisi (ALB, NLB, GWLB).
// Sorgu API'si (GET https://elasticloadbalancing.{bölge}.amazonaws.com/
// ?Action=DescribeTargetHealth&Version=2015-12-01&TargetGroupArn=…) AWS imza
// sürümü 4 ile (hizmet elasticloadbalancing) imzalanır; yanıt XML. Sağlıklı
// hedef sayısı min_healthy'nin (varsayılan 1) altına inerse ya da
// unhealthy_ok kapalıyken tek bir hedef sağlıksızsa düşürür; ileti ilk
// sorunlu hedefleri, AWS'nin neden kodunu ve açıklamasını verir. initial
// (kaydoluyor) ve draining hedefler sayılmaz; yalnız kaydolan hedef varken
// beklenir. unavailable (sağlık denetimi kapalı) sağlıklı sayılır; unused
// (kullanılmayan bölge, durdurulmuş örnek) iletide yazılır. Hedef grubu
// yoksa düşürür. Hedef grubu: ARN ya da konsol adresi (…#TargetGroup:
// targetGroupArn=…). Yalnız okunur (elasticloadbalancing:DescribeTargetHealth
// izni yeter); yönlendirme izlenmez.

var elbTGArnRe = regexp.MustCompile(`^arn:aws(-cn|-us-gov)?:elasticloadbalancing:([a-z]{2}(-[a-z]+)+-[0-9]{1,2}):([0-9]{12}):targetgroup/([A-Za-z0-9-]{1,32})/([0-9a-f]{16})$`)

const elbMaxHealthy = 10000

type ELBTargetsConfig struct {
	TargetGroup  string `json:"target_group"` // ARN
	Region       string `json:"region"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	MinHealthy   int    `json:"min_healthy,omitempty"`
	UnhealthyOK  bool   `json:"unhealthy_ok"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type elbChecker struct{}

func init() { Register("aws_elb_targets", elbChecker{}) }

// elbFromRef ARN'den ya da konsol adresinden hedef grubu ARN'sini ayıklar.
func elbFromRef(s string) (string, bool) {
	if strings.HasPrefix(s, "arn:") {
		return s, elbTGArnRe.MatchString(s)
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || !amplifyConsoleRe.MatchString(strings.ToLower(u.Hostname())) {
		return "", false
	}
	f, err := url.QueryUnescape(u.EscapedFragment())
	if err != nil {
		return "", false
	}
	i := strings.Index(f, "targetGroupArn=")
	if i < 0 {
		return "", false
	}
	f = f[i+len("targetGroupArn="):]
	if j := strings.IndexAny(f, ";&#?"); j >= 0 {
		f = f[:j]
	}
	return f, elbTGArnRe.MatchString(f)
}

func elbEndpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://elasticloadbalancing." + region + ".amazonaws.com.cn"
	}
	return "https://elasticloadbalancing." + region + ".amazonaws.com"
}

func (elbChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ELBTargetsConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	tg := strings.TrimSpace(c.TargetGroup)
	if tg == "" {
		return nil, invalid("Hedef grubu ARN'si gerekli")
	}
	arn, ok := elbFromRef(tg)
	if !ok {
		return nil, invalid("Hedef grubu ARN ya da konsol adresinden alınamadı (arn:aws:elasticloadbalancing:<bölge>:<hesap>:targetgroup/<ad>/<kimlik>)")
	}
	c.TargetGroup = arn
	if strings.TrimSpace(c.Region) == "" {
		c.Region = elbTGArnRe.FindStringSubmatch(arn)[2]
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
	if c.MinHealthy < 0 || c.MinHealthy > elbMaxHealthy {
		return nil, invalid("En az sağlıklı hedef sayısı 0 ile %d arasında olmalı", elbMaxHealthy)
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("ELB uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func elbName(c ELBTargetsConfig) string {
	if m := elbTGArnRe.FindStringSubmatch(c.TargetGroup); m != nil {
		return m[5]
	}
	return c.TargetGroup
}

func (elbChecker) Target(raw json.RawMessage) string {
	var c ELBTargetsConfig
	json.Unmarshal(raw, &c)
	return elbName(c) + " (" + c.Region + ")"
}

type elbTarget struct {
	ID, State, Reason, Desc string
	Port                    int
}

func (t elbTarget) label() string {
	id := t.ID
	if strings.HasPrefix(id, "arn:") {
		if i := strings.LastIndexByte(id, ':'); i >= 0 {
			id = id[i+1:] // Lambda işlevi adı
		}
	}
	if t.Port > 0 {
		id += ":" + strconv.Itoa(t.Port)
	}
	return id
}

// elbVerdict hedef sağlıklarını değerlendirir (saf).
func elbVerdict(ts []elbTarget, c ELBTargetsConfig) (bool, string) {
	name := elbName(c)
	min := c.MinHealthy
	if min < 1 {
		min = 1
	}
	var healthy, initial, draining, unused int
	var bad []elbTarget
	for _, t := range ts {
		switch t.State {
		case "healthy", "unavailable":
			healthy++
		case "initial":
			initial++
		case "draining", "unhealthy.draining":
			draining++
		case "unused":
			unused++
		default: // unhealthy
			bad = append(bad, t)
		}
	}
	detail := ""
	if len(bad) > 0 {
		var p []string
		for i, t := range bad {
			if i == 3 {
				break
			}
			s := t.label()
			why := t.Reason
			if t.Desc != "" {
				why = strings.TrimSpace(why + " " + firstLine(t.Desc))
			}
			if why != "" {
				s += " (" + why + ")"
			}
			p = append(p, s)
		}
		detail = strings.Join(p, ", ")
		if len(bad) > 3 {
			detail += fmt.Sprintf(" +%d", len(bad)-3)
		}
	}
	switch {
	case len(ts) == 0:
		return false, fmt.Sprintf("ELB: %s hedef grubunda kayıtlı hedef yok", name)
	case healthy < min && len(bad) == 0 && initial > 0:
		return true, fmt.Sprintf("ELB: %s hedef grubunda %d hedef kaydoluyor, %d sağlıklı", name, initial, healthy)
	case healthy < min && len(bad) > 0:
		return false, fmt.Sprintf("ELB: %s hedef grubunda %d/%d hedef sağlıklı (en az %d); sağlıksız: %s", name, healthy, len(ts), min, detail)
	case healthy < min:
		return false, fmt.Sprintf("ELB: %s hedef grubunda %d/%d hedef sağlıklı (en az %d); kullanılmayan %d, boşaltılan %d", name, healthy, len(ts), min, unused, draining)
	case len(bad) > 0 && !c.UnhealthyOK:
		return false, fmt.Sprintf("ELB: %s hedef grubunda %d hedef sağlıksız: %s", name, len(bad), detail)
	}
	if len(bad)+initial+draining+unused == 0 {
		return true, fmt.Sprintf("ELB: %s hedef grubunda %d/%d hedef sağlıklı", name, healthy, len(ts))
	}
	return true, fmt.Sprintf("ELB: %s hedef grubunda %d/%d hedef sağlıklı; sağlıksız %d, kaydolan %d, boşaltılan %d, kullanılmayan %d", name, healthy, len(ts), len(bad), initial, draining, unused)
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	if len(s) > 160 {
		s = s[:160]
	}
	return s
}

func (elbChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ELBTargetsConfig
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
		ep = elbEndpoint(c.Region)
	}
	q := url.Values{}
	q.Set("Action", "DescribeTargetHealth")
	q.Set("Version", "2015-12-01")
	q.Set("TargetGroupArn", c.TargetGroup)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep+"/?"+strings.ReplaceAll(q.Encode(), "+", "%20"), nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	awsSignV4(req, nil, c.Region, "elasticloadbalancing", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("ELB yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Code string `xml:"Error>Code"`
		}
		xml.Unmarshal(b, &e)
		typ := e.Code
		switch {
		case typ == "InvalidClientTokenId", typ == "SignatureDoesNotMatch", typ == "IncompleteSignature", typ == "InvalidSecurity",
			typ == "ExpiredToken", typ == "RequestExpired", typ == "MissingAuthenticationToken", typ == "UnrecognizedClientException", typ == "AuthFailure":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case typ == "AccessDenied", typ == "AccessDeniedException", typ == "UnauthorizedOperation", typ == "" && resp.StatusCode == http.StatusForbidden:
			return res(false, "AWS erişim reddi: kimlikte elasticloadbalancing:DescribeTargetHealth izni olmalı")
		case typ == "Throttling", typ == "RequestThrottled", resp.StatusCode == http.StatusTooManyRequests:
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		case typ == "TargetGroupNotFound":
			return res(false, fmt.Sprintf("ELB: %s hedef grubu %s bölgesinde bulunamadı", elbName(c), c.Region))
		}
		return res(false, fmt.Sprintf("Yanıt ELB API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		XMLName xml.Name `xml:"DescribeTargetHealthResponse"`
		Members []struct {
			ID     string `xml:"Target>Id"`
			Port   string `xml:"Target>Port"`
			State  string `xml:"TargetHealth>State"`
			Reason string `xml:"TargetHealth>Reason"`
			Desc   string `xml:"TargetHealth>Description"`
		} `xml:"DescribeTargetHealthResult>TargetHealthDescriptions>member"`
	}
	if xml.Unmarshal(b, &out) != nil {
		return res(false, fmt.Sprintf("Yanıt ELB API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	ts := make([]elbTarget, 0, len(out.Members))
	for _, m := range out.Members {
		p, _ := strconv.Atoi(strings.TrimSpace(m.Port))
		ts = append(ts, elbTarget{ID: m.ID, Port: p, State: strings.TrimSpace(m.State), Reason: m.Reason, Desc: m.Desc})
	}
	return res(elbVerdict(ts, c))
}
