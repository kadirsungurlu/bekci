package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Amazon MQ aracı (broker) durumu izleyicisi. Aracı DescribeBroker
// (GET /v1/brokers/{kimlik}, AWS imza sürümü 4, hizmet mq) ile okunur;
// ActiveMQ ve RabbitMQ araçlarında çalışır. RUNNING başarılıdır; REPLICA
// (bölgeler arası yedek aracı) da başarılıdır, iletide yazılır.
// CRITICAL_ACTION_REQUIRED, DELETION_IN_PROGRESS ve CREATION_FAILED düşürür;
// ileti AWS'nin istediği eylemleri (actionsRequired kod + açıklama) verir.
// CREATION_IN_PROGRESS ve REBOOT_IN_PROGRESS geçicidir, beklenir;
// transient_max_min verilirse (dakika) aracı bu süreden uzun geçici durumda
// kalınca düşürür (süre aws_msk ile aynı bellek saatinde tutulur). Bulunamayan
// aracı düşürür. Aracı: kimlik (b-<uuid>) + bölge, ARN
// (arn:aws:mq:<bölge>:<hesap>:broker:<ad>:b-<uuid>) ya da konsol adresi.
// Yalnız okunur (mq:DescribeBroker izni yeter); yönlendirme izlenmez.

var (
	mqIDRe     = regexp.MustCompile(`(?i)\bb-[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	mqARNRe    = regexp.MustCompile(`^arn:aws[a-z-]*:mq:([a-z]{2}(?:-[a-z]+)+-[0-9]{1,2}):[0-9]{12}:broker:([A-Za-z0-9_-]{1,50}):(b-[0-9a-fA-F-]{36})$`)
	mqRegionQS = regexp.MustCompile(`[?&#]region=([a-z]{2}(?:-[a-z]+)+-[0-9]{1,2})`)
	mqRegionHo = regexp.MustCompile(`^https?://([a-z]{2}(?:-[a-z]+)+-[0-9]{1,2})\.console\.aws\.amazon\.com`)
)

type AmazonMQConfig struct {
	Broker          string `json:"broker"` // b-<uuid>
	Region          string `json:"region"`
	AccessKey       string `json:"access_key"`
	SecretKey       string `json:"secret_key"`
	SessionToken    string `json:"session_token,omitempty"`
	TransientMaxMin int    `json:"transient_max_min,omitempty"`
	APIURL          string `json:"api_url,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type amazonMQChecker struct{}

func init() { Register("aws_mq", amazonMQChecker{}) }

// mqRef kimliği, ARN'yi ya da konsol adresini çözer: aracı kimliği (küçük
// harf), bölge (bulunamazsa boş).
func mqRef(s string) (id, region string, ok bool) {
	s = strings.TrimSpace(s)
	switch {
	case strings.HasPrefix(s, "arn:"):
		m := mqARNRe.FindStringSubmatch(s)
		if m == nil || !mqIDRe.MatchString(m[3]) {
			return "", "", false
		}
		return strings.ToLower(m[3]), m[1], true
	case strings.Contains(s, "://"):
		if !strings.Contains(s, ".console.aws.amazon.com") && !strings.Contains(s, "://console.aws.amazon.com") {
			return "", "", false
		}
		if d, err := url.QueryUnescape(s); err == nil {
			s = d
		}
		id := mqIDRe.FindString(s)
		if id == "" {
			return "", "", false
		}
		if m := mqRegionQS.FindStringSubmatch(s); m != nil {
			region = m[1]
		} else if m := mqRegionHo.FindStringSubmatch(s); m != nil {
			region = m[1]
		}
		return strings.ToLower(id), region, true
	}
	if id := mqIDRe.FindString(s); id != "" && id == s {
		return strings.ToLower(id), "", true
	}
	return "", "", false
}

func (amazonMQChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c AmazonMQConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.Broker) == "" {
		return nil, invalid("Amazon MQ aracı kimliği gerekli")
	}
	id, region, ok := mqRef(c.Broker)
	if !ok {
		return nil, invalid("Amazon MQ aracı kimliği, ARN ya da konsol adresinden alınamadı (ör. b-1234abcd-56ef-78ab-90cd-1234567890ab)")
	}
	c.Broker = id
	c.Region = strings.ToLower(strings.TrimSpace(c.Region))
	if c.Region == "" {
		c.Region = region
	}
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
			return nil, invalid("Amazon MQ uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (amazonMQChecker) Target(raw json.RawMessage) string {
	var c AmazonMQConfig
	json.Unmarshal(raw, &c)
	return "Amazon MQ " + c.Broker + " (" + c.Region + ")"
}

type mqBroker struct {
	BrokerName      string `json:"brokerName"`
	BrokerState     string `json:"brokerState"`
	EngineType      string `json:"engineType"`
	EngineVersion   string `json:"engineVersion"`
	ActionsRequired []struct {
		Code string `json:"actionRequiredCode"`
		Info string `json:"actionRequiredInfo"`
	} `json:"actionsRequired"`
}

// mqTransient geçici (beklenen) aracı durumları.
var mqTransient = map[string]string{
	"CREATION_IN_PROGRESS": "oluşturuluyor",
	"REBOOT_IN_PROGRESS":   "yeniden başlatılıyor",
}

// mqActions istenen eylemleri tek satırda verir (en çok 3).
func mqActions(b mqBroker) string {
	var p []string
	for i, a := range b.ActionsRequired {
		if i == 3 {
			p = append(p, fmt.Sprintf("+%d", len(b.ActionsRequired)-3))
			break
		}
		s := strings.TrimSpace(a.Code)
		if info := firstLine(a.Info); info != "" {
			if s != "" {
				s += ": "
			}
			s += info
		}
		if s != "" {
			p = append(p, s)
		}
	}
	return strings.Join(p, "; ")
}

// mqVerdict aracı durumunu değerlendirir (saf). since: geçici durumun ilk
// görüldüğü an (sıfırsa süre denetlenmez).
func mqVerdict(b mqBroker, c AmazonMQConfig, since, now time.Time) (bool, string) {
	name := b.BrokerName
	if name == "" {
		name = c.Broker
	}
	st := strings.ToUpper(strings.TrimSpace(b.BrokerState))
	act := mqActions(b)
	eng := strings.TrimSpace(b.EngineType + " " + b.EngineVersion)
	switch {
	case st == "RUNNING" && act != "":
		return true, fmt.Sprintf("Amazon MQ: %s aracı çalışıyor, istenen eylem: %s", name, act)
	case st == "RUNNING" && eng != "":
		return true, fmt.Sprintf("Amazon MQ: %s aracı çalışıyor (%s)", name, eng)
	case st == "RUNNING":
		return true, fmt.Sprintf("Amazon MQ: %s aracı çalışıyor", name)
	case st == "REPLICA":
		return true, fmt.Sprintf("Amazon MQ: %s yedek (REPLICA) aracı, bölgeler arası kopya olarak bekliyor", name)
	case mqTransient[st] != "":
		if c.TransientMaxMin > 0 && !since.IsZero() {
			if d := now.Sub(since); d >= time.Duration(c.TransientMaxMin)*time.Minute {
				return false, fmt.Sprintf("Amazon MQ: %s aracı %d dakikadır %s durumunda (%s)", name, int(d.Minutes()), st, mqTransient[st])
			}
		}
		return true, fmt.Sprintf("Amazon MQ: %s aracı %s (%s), bekleniyor", name, mqTransient[st], st)
	case act != "":
		return false, fmt.Sprintf("Amazon MQ: %s aracı %s durumunda, istenen eylem: %s", name, st, act)
	}
	return false, fmt.Sprintf("Amazon MQ: %s aracı %s durumunda", name, st)
}

var mqSince = &mskClock{m: map[string]mskSeen{}}

func (amazonMQChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c AmazonMQConfig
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
	if !mqIDRe.MatchString(c.Broker) || !awsRegionRe.MatchString(c.Region) {
		return res(false, "Amazon MQ aracı kimliği geçersiz")
	}
	ep := c.APIURL
	if ep == "" {
		ep = "https://mq." + c.Region + ".amazonaws.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep+"/v1/brokers/"+url.PathEscape(c.Broker), nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	awsSignV4(req, nil, c.Region, "mq", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("Amazon MQ yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		typ := resp.Header.Get("X-Amzn-Errortype")
		if typ == "" {
			var e struct {
				Type string `json:"__type"`
			}
			json.Unmarshal(b, &e)
			typ = e.Type
		}
		if i := strings.IndexAny(typ, ":"); i >= 0 {
			typ = typ[:i]
		}
		if i := strings.LastIndex(typ, "#"); i >= 0 {
			typ = typ[i+1:]
		}
		switch {
		case typ == "NotFoundException" || (typ == "" && resp.StatusCode == http.StatusNotFound):
			return res(false, "Amazon MQ aracı bulunamadı: kimliği ve bölgeyi denetleyin")
		case typ == "UnrecognizedClientException", typ == "InvalidSignatureException", typ == "SignatureDoesNotMatch", typ == "IncompleteSignatureException",
			typ == "ExpiredTokenException", typ == "InvalidClientTokenId", typ == "UnauthorizedException" || (typ == "" && resp.StatusCode == http.StatusUnauthorized):
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case typ == "AccessDeniedException", typ == "ForbiddenException", typ == "" && resp.StatusCode == http.StatusForbidden:
			return res(false, "AWS erişim reddi: kimlikte mq:DescribeBroker izni olmalı")
		case typ == "TooManyRequestsException", typ == "ThrottlingException", resp.StatusCode == http.StatusTooManyRequests:
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt Amazon MQ API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out mqBroker
	if json.Unmarshal(b, &out) != nil || out.BrokerState == "" {
		return res(false, fmt.Sprintf("Yanıt Amazon MQ API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	now := time.Now()
	st := strings.ToUpper(out.BrokerState)
	since := mqSince.mark(c.Region+"/"+c.Broker, st, mqTransient[st] != "", now)
	return res(mqVerdict(out, c, since, now))
}
