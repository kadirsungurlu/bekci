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
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS Transfer Family sunucu durumu izleyicisi. Sunucu
// TransferService.DescribeServer (JSON 1.1 POST, AWS imza sürümü 4, hizmet
// transfer) ile okunur. ONLINE başarılı; START_FAILED ve STOP_FAILED düşürür,
// OFFLINE offline_ok yoksa düşer. STARTING ve STOPPING beklenir
// (transient_max_min). Sunucu: s-… kimliği + bölge, ARN
// (arn:aws:transfer:<bölge>:<hesap>:server/s-…) ya da konsol adresi. Yalnız
// okunur (transfer:DescribeServer).

var (
	transferIDRe  = regexp.MustCompile(`^s-[0-9a-f]{17}$`)
	transferARNRe = regexp.MustCompile(`^arn:aws[a-z-]*:transfer:([a-z]{2}(?:-[a-z]+)+-[0-9]{1,2}):[0-9]{12}:server/(s-[0-9a-f]{17})$`)
	transferURLRe = regexp.MustCompile(`/servers/(s-[0-9a-fA-F]{17})(?:[/?&#]|$)`)
)

type TransferConfig struct {
	Server          string `json:"server"`
	Region          string `json:"region"`
	AccessKey       string `json:"access_key"`
	SecretKey       string `json:"secret_key"`
	SessionToken    string `json:"session_token,omitempty"`
	OfflineOK       bool   `json:"offline_ok,omitempty"`
	TransientMaxMin int    `json:"transient_max_min,omitempty"`
	APIURL          string `json:"api_url,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type transferChecker struct{}

func init() { Register("aws_transfer", transferChecker{}) }

// transferRef sunucu kimliğini ve (varsa) bölgeyi döndürür.
func transferRef(s string) (id, region string, ok bool) {
	switch {
	case strings.HasPrefix(s, "arn:"):
		m := transferARNRe.FindStringSubmatch(s)
		if m == nil {
			return "", "", false
		}
		return m[2], m[1], true
	case strings.Contains(s, "://"):
		if !strings.Contains(s, ".console.aws.amazon.com/") && !strings.Contains(s, "://console.aws.amazon.com/") {
			return "", "", false
		}
		if d, err := url.QueryUnescape(s); err == nil {
			s = d
		}
		m := transferURLRe.FindStringSubmatch(s)
		if m == nil {
			return "", "", false
		}
		return strings.ToLower(m[1]), dmsRegionOf(s), true
	}
	s = strings.ToLower(s)
	if transferIDRe.MatchString(s) {
		return s, "", true
	}
	return "", "", false
}

func (transferChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c TransferConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Server = strings.TrimSpace(c.Server)
	if c.Server == "" {
		return nil, invalid("Transfer Family sunucusu gerekli")
	}
	id, region, ok := transferRef(c.Server)
	if !ok {
		return nil, invalid("Transfer Family sunucu kimliği, ARN ya da konsol adresinden alınamadı (ör. s-0123456789abcdef0)")
	}
	c.Server = id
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
			return nil, invalid("Transfer Family uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (transferChecker) Target(raw json.RawMessage) string {
	var c TransferConfig
	json.Unmarshal(raw, &c)
	return "Transfer " + c.Server + " (" + c.Region + ")"
}

type transferServer struct {
	ServerId     string   `json:"ServerId"`
	State        string   `json:"State"`
	Protocols    []string `json:"Protocols"`
	EndpointType string   `json:"EndpointType"`
	Tags         []struct {
		Key   string `json:"Key"`
		Value string `json:"Value"`
	} `json:"Tags"`
}

// transferTransient beklenen geçici durumlar.
var transferTransient = map[string]string{
	"STARTING": "başlatılıyor",
	"STOPPING": "durduruluyor",
}

// transferVerdict sunucu durumunu değerlendirir (saf). since: geçici durumun
// ilk görülme anı (sıfır = bilinmiyor).
func transferVerdict(s transferServer, c TransferConfig, since, now time.Time) (bool, string) {
	name := s.ServerId
	if name == "" {
		name = c.Server
	}
	for _, t := range s.Tags {
		if t.Key == "Name" && strings.TrimSpace(t.Value) != "" {
			name += " (" + smReason(t.Value) + ")"
			break
		}
	}
	if len(s.Protocols) > 0 {
		name += " [" + strings.Join(s.Protocols, ", ") + "]"
	}
	st := strings.ToUpper(strings.TrimSpace(s.State))
	switch {
	case st == "ONLINE":
		return true, fmt.Sprintf("Transfer Family: %s sunucusu çevrimiçi", name)
	case st == "OFFLINE":
		if c.OfflineOK {
			return true, fmt.Sprintf("Transfer Family: %s sunucusu durduruldu, hata sayılmıyor", name)
		}
		return false, fmt.Sprintf("Transfer Family: %s sunucusu çevrimdışı (OFFLINE)", name)
	case st == "START_FAILED":
		return false, fmt.Sprintf("Transfer Family: %s sunucusu başlatılamadı (START_FAILED)", name)
	case st == "STOP_FAILED":
		return false, fmt.Sprintf("Transfer Family: %s sunucusu durdurulamadı (STOP_FAILED)", name)
	case transferTransient[st] != "":
		if c.TransientMaxMin > 0 && !since.IsZero() {
			if d := now.Sub(since); d >= time.Duration(c.TransientMaxMin)*time.Minute {
				return false, fmt.Sprintf("Transfer Family: %s sunucusu %d dakikadır %s durumunda (%s)", name, int(d.Minutes()), st, transferTransient[st])
			}
		}
		return true, fmt.Sprintf("Transfer Family: %s sunucusu %s (%s), bekleniyor", name, transferTransient[st], st)
	}
	return false, fmt.Sprintf("Transfer Family: %s sunucusu %s durumunda", name, st)
}

var transferSince = &mskClock{m: map[string]mskSeen{}}

func (transferChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c TransferConfig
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
	if !transferIDRe.MatchString(c.Server) || !awsRegionRe.MatchString(c.Region) {
		return res(false, "Transfer Family sunucu kimliği geçersiz")
	}
	ep := c.APIURL
	if ep == "" {
		ep = "https://transfer." + c.Region + ".amazonaws.com"
	}
	body, _ := json.Marshal(struct {
		ServerId string `json:"ServerId"`
	}{c.Server})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", "TransferService.DescribeServer")
	awsSignV4(req, body, c.Region, "transfer", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("Transfer Family yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		switch typ := sfnErrType(resp, b); typ {
		case "ResourceNotFoundException":
			return res(false, fmt.Sprintf("Transfer Family: %s sunucusu %s bölgesinde bulunamadı", c.Server, c.Region))
		case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "IncompleteSignatureException", "ExpiredTokenException", "InvalidClientTokenId", "MissingAuthenticationToken":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case "AccessDeniedException":
			return res(false, "AWS erişim reddi: kimlikte transfer:DescribeServer izni olmalı")
		case "ThrottlingException", "RequestLimitExceeded", "LimitExceededException":
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		case "ServiceUnavailableException", "InternalServiceError":
			return res(false, fmt.Sprintf("Transfer Family API'si geçici olarak yanıt vermiyor (%s)", typ))
		}
		return res(false, fmt.Sprintf("Yanıt Transfer Family API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		Server *transferServer `json:"Server"`
	}
	if json.Unmarshal(b, &out) != nil || out.Server == nil || strings.TrimSpace(out.Server.State) == "" {
		return res(false, fmt.Sprintf("Yanıt Transfer Family API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	now := time.Now()
	st := strings.ToUpper(strings.TrimSpace(out.Server.State))
	since := transferSince.mark(c.Region+"/"+c.Server, st, transferTransient[st] != "", now)
	return res(transferVerdict(*out.Server, c, since, now))
}
