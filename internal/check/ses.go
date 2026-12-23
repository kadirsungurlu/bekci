package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS SES hesap gönderim durumu izleyicisi. Hesap SES v2 GetAccount
// (GET /v2/email/account, AWS imza sürümü 4, hizmet ses) ile okunur.
// SendingEnabled false (gönderim duraklatılmış) ya da EnforcementStatus
// SHUTDOWN ise düşürür; PROBATION (gözetim: geri dönme/şikayet oranı yüksek)
// varsayılan düşürür, probation_ok ile yalnız iletide yazılır. Son 24 saatte
// gönderilen ileti günlük kotanın quota_pct yüzdesine (varsayılan 90)
// ulaşırsa düşürür. Hesap korumalı alandaysa (ProductionAccessEnabled false)
// iletide yazılır. Yalnız okunur (ses:GetAccount izni yeter); yönlendirme
// izlenmez.

type SESConfig struct {
	Region       string `json:"region"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	QuotaPct     int    `json:"quota_pct,omitempty"`
	ProbationOK  bool   `json:"probation_ok,omitempty"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type sesChecker struct{}

func init() { Register("aws_ses", sesChecker{}) }

func (sesChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c SESConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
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
	if c.QuotaPct < 0 || c.QuotaPct > 100 {
		return nil, invalid("Kota sınırı 0 ile 100 arasında olmalı")
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("SES uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (sesChecker) Target(raw json.RawMessage) string {
	var c SESConfig
	json.Unmarshal(raw, &c)
	return "SES " + c.Region
}

type sesAccount struct {
	SendingEnabled          *bool  `json:"SendingEnabled"`
	EnforcementStatus       string `json:"EnforcementStatus"`
	ProductionAccessEnabled bool   `json:"ProductionAccessEnabled"`
	SendQuota               *struct {
		Max24HourSend   float64 `json:"Max24HourSend"`
		SentLast24Hours float64 `json:"SentLast24Hours"`
	} `json:"SendQuota"`
}

// sesVerdict hesap durumunu değerlendirir (saf).
func sesVerdict(a sesAccount, c SESConfig) (bool, string) {
	pct := c.QuotaPct
	if pct <= 0 {
		pct = 90
	}
	st := strings.ToUpper(strings.TrimSpace(a.EnforcementStatus))
	if a.SendingEnabled != nil && !*a.SendingEnabled {
		if st != "" && st != "HEALTHY" {
			return false, fmt.Sprintf("SES: %s bölgesinde gönderim duraklatılmış (yaptırım durumu %s)", c.Region, st)
		}
		return false, fmt.Sprintf("SES: %s bölgesinde gönderim duraklatılmış", c.Region)
	}
	if st == "SHUTDOWN" {
		return false, fmt.Sprintf("SES: %s bölgesinde hesap kapatılmış (SHUTDOWN): AWS ile iletişime geçin", c.Region)
	}
	if st == "PROBATION" && !c.ProbationOK {
		return false, fmt.Sprintf("SES: %s bölgesinde hesap gözetimde (PROBATION): geri dönme ve şikayet oranlarını düşürün", c.Region)
	}
	var used string
	if q := a.SendQuota; q != nil && q.Max24HourSend > 0 {
		p := q.SentLast24Hours * 100 / q.Max24HourSend
		if p >= float64(pct) {
			return false, fmt.Sprintf("SES: %s bölgesinde günlük kotanın %%%d kadarı kullanıldı (%.0f / %.0f ileti)", c.Region, int(math.Floor(p)), q.SentLast24Hours, q.Max24HourSend)
		}
		used = fmt.Sprintf("%.0f / %.0f", q.SentLast24Hours, q.Max24HourSend)
	}
	var notes []string
	if st == "PROBATION" {
		notes = append(notes, "hesap gözetimde (PROBATION)")
	}
	if !a.ProductionAccessEnabled {
		notes = append(notes, "korumalı alanda (sandbox)")
	}
	m := fmt.Sprintf("SES: %s bölgesinde gönderim açık", c.Region)
	if used != "" {
		m = fmt.Sprintf("SES: %s bölgesinde gönderim açık, son 24 saatte %s ileti", c.Region, used)
	}
	if len(notes) > 0 {
		m += "; " + strings.Join(notes, ", ")
	}
	return true, m
}

func (sesChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c SESConfig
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
		ep = "https://email." + c.Region + ".amazonaws.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep+"/v2/email/account", nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	awsSignV4(req, nil, c.Region, "ses", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("SES yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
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
		case typ == "UnrecognizedClientException", typ == "InvalidSignatureException", typ == "SignatureDoesNotMatch", typ == "IncompleteSignatureException",
			typ == "ExpiredTokenException", typ == "InvalidClientTokenId", typ == "UnauthorizedException":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case typ == "AccessDeniedException" || (typ == "" && resp.StatusCode == http.StatusForbidden):
			return res(false, "AWS erişim reddi: kimlikte ses:GetAccount izni olmalı")
		case typ == "TooManyRequestsException", typ == "ThrottlingException", resp.StatusCode == http.StatusTooManyRequests:
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt SES API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var a sesAccount
	if json.Unmarshal(b, &a) != nil || (a.SendingEnabled == nil && a.EnforcementStatus == "") {
		return res(false, fmt.Sprintf("Yanıt SES API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	return res(sesVerdict(a, c))
}
