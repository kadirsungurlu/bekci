package check

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS Certificate Manager sertifika durumu izleyicisi. Sertifika
// CertificateManager.DescribeCertificate (JSON 1.1 POST, AWS imza sürümü 4,
// hizmet acm) ile okunur. Status ISSUED değilse (PENDING_VALIDATION,
// EXPIRED, REVOKED, FAILED, VALIDATION_TIMED_OUT, INACTIVE) düşürür; ileti
// FailureReason ya da RevocationReason verir. Yönetilen yenileme
// (RenewalSummary.RenewalStatus) FAILED ya da PENDING_VALIDATION ise düşürür
// (neden RenewalStatusReason). NotAfter'a days günden (varsayılan 14) az
// kalmışsa düşürür; içe aktarılan (IMPORTED) sertifikalar kendiliğinden
// yenilenmediği için asıl uyarı budur. Hiçbir kaynakta kullanılmıyorsa
// (InUseBy boş) yalnız iletide yazılır. Sertifika: ARN ya da konsol adresi
// (o durumda hesap kimliği gerekir). Yalnız okunur (acm:DescribeCertificate
// izni yeter); yönlendirme izlenmez.

var (
	acmARNRe     = regexp.MustCompile(`^arn:aws[a-z-]*:acm:([a-z]{2}(?:-[a-z]+)+-[0-9]{1,2}):([0-9]{12}):certificate/([0-9a-fA-F-]{36})$`)
	acmIDRe      = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)
	acmAccountRe = regexp.MustCompile(`^[0-9]{12}$`)
)

type ACMConfig struct {
	Certificate  string `json:"certificate"` // ARN
	Account      string `json:"account,omitempty"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	Days         int    `json:"days,omitempty"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type acmChecker struct{}

func init() { Register("aws_acm", acmChecker{}) }

// acmFromConsole konsol adresinden bölgeyi ve sertifika kimliğini ayıklar.
func acmFromConsole(s string) (region, id string, ok bool) {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || !strings.HasSuffix(strings.ToLower(u.Hostname()), "console.aws.amazon.com") {
		return "", "", false
	}
	region = u.Query().Get("region")
	if h := strings.SplitN(u.Hostname(), ".", 2); region == "" && len(h) == 2 && strings.HasPrefix(h[1], "console.aws.amazon.com") {
		region = h[0]
	}
	id = acmIDRe.FindString(u.Path + "#" + u.Fragment)
	if id == "" || !awsRegionRe.MatchString(region) {
		return "", "", false
	}
	return region, strings.ToLower(id), true
}

func (acmChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ACMConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	ref := strings.TrimSpace(c.Certificate)
	c.Account = strings.TrimSpace(c.Account)
	if ref == "" {
		return nil, invalid("Sertifika ARN'si gerekli")
	}
	if m := acmARNRe.FindStringSubmatch(ref); m != nil {
		c.Certificate = ref
	} else if region, id, ok := acmFromConsole(ref); ok {
		if !acmAccountRe.MatchString(c.Account) {
			return nil, invalid("Konsol adresiyle birlikte 12 haneli AWS hesap kimliği gerekli")
		}
		c.Certificate = "arn:aws:acm:" + region + ":" + c.Account + ":certificate/" + id
	} else {
		return nil, invalid("Sertifika ARN'si ya da konsol adresinden alınamadı (ör. arn:aws:acm:eu-central-1:123456789012:certificate/…)")
	}
	c.Account = ""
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
	if c.Days < 0 || c.Days > 365 {
		return nil, invalid("Kalan gün sınırı 0 ile 365 arasında olmalı")
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("ACM uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func acmParts(arn string) (region, id string) {
	if m := acmARNRe.FindStringSubmatch(arn); m != nil {
		return m[1], strings.ToLower(m[3])
	}
	return "", arn
}

func (acmChecker) Target(raw json.RawMessage) string {
	var c ACMConfig
	json.Unmarshal(raw, &c)
	_, id := acmParts(c.Certificate)
	return "ACM " + id
}

type acmCert struct {
	DomainName       string   `json:"DomainName"`
	Status           string   `json:"Status"`
	Type             string   `json:"Type"`
	FailureReason    string   `json:"FailureReason"`
	RevocationReason string   `json:"RevocationReason"`
	NotAfter         *float64 `json:"NotAfter"`
	InUseBy          []string `json:"InUseBy"`
	RenewalSummary   *struct {
		RenewalStatus       string `json:"RenewalStatus"`
		RenewalStatusReason string `json:"RenewalStatusReason"`
	} `json:"RenewalSummary"`
}

// acmVerdict sertifika ayrıntısını değerlendirir (saf).
func acmVerdict(cert acmCert, c ACMConfig, now time.Time) (bool, string) {
	name := strings.TrimSpace(cert.DomainName)
	if name == "" {
		_, name = acmParts(c.Certificate)
	}
	days := c.Days
	if days <= 0 {
		days = 14
	}
	st := strings.ToUpper(strings.TrimSpace(cert.Status))
	if st != "ISSUED" {
		why := firstLine(strings.TrimSpace(cert.FailureReason))
		if why == "" {
			why = firstLine(strings.TrimSpace(cert.RevocationReason))
		}
		if why != "" {
			return false, fmt.Sprintf("ACM: %s sertifikası %s durumunda (%s)", name, st, why)
		}
		return false, fmt.Sprintf("ACM: %s sertifikası %s durumunda", name, st)
	}
	if rs := cert.RenewalSummary; rs != nil {
		rst := strings.ToUpper(strings.TrimSpace(rs.RenewalStatus))
		if rst == "FAILED" || rst == "PENDING_VALIDATION" {
			if why := firstLine(strings.TrimSpace(rs.RenewalStatusReason)); why != "" {
				return false, fmt.Sprintf("ACM: %s sertifikasının yenilemesi %s (%s)", name, rst, why)
			}
			return false, fmt.Sprintf("ACM: %s sertifikasının yenilemesi %s: doğrulama kayıtlarını denetleyin", name, rst)
		}
	}
	if cert.NotAfter == nil {
		return false, fmt.Sprintf("ACM: %s sertifikasının bitiş tarihi okunamadı", name)
	}
	sec, frac := math.Modf(*cert.NotAfter)
	end := time.Unix(int64(sec), int64(frac*1e9)).UTC()
	left := int(math.Floor(end.Sub(now).Hours() / 24))
	date := end.Format("2006-01-02")
	if left < days {
		if strings.EqualFold(cert.Type, "IMPORTED") {
			return false, fmt.Sprintf("ACM: %s içe aktarılan sertifikasının bitişine %d gün kaldı (%s); kendiliğinden yenilenmez", name, left, date)
		}
		return false, fmt.Sprintf("ACM: %s sertifikasının bitişine %d gün kaldı (%s)", name, left, date)
	}
	if len(cert.InUseBy) == 0 {
		return true, fmt.Sprintf("ACM: %s sertifikası geçerli, bitişine %d gün var (%s); hiçbir kaynakta kullanılmıyor", name, left, date)
	}
	return true, fmt.Sprintf("ACM: %s sertifikası geçerli, bitişine %d gün var (%s), %d kaynakta kullanılıyor", name, left, date, len(cert.InUseBy))
}

func (acmChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ACMConfig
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
	region, id := acmParts(c.Certificate)
	ep := c.APIURL
	if ep == "" {
		ep = "https://acm." + region + ".amazonaws.com"
	}
	body, _ := json.Marshal(map[string]string{"CertificateArn": c.Certificate})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", "CertificateManager.DescribeCertificate")
	awsSignV4(req, body, region, "acm", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("ACM yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Type string `json:"__type"`
		}
		json.Unmarshal(b, &e)
		typ := e.Type
		if i := strings.LastIndex(typ, "#"); i >= 0 {
			typ = typ[i+1:]
		}
		switch typ {
		case "ResourceNotFoundException":
			return res(false, fmt.Sprintf("ACM: %s sertifikası %s bölgesinde bulunamadı", id, region))
		case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "ExpiredTokenException", "InvalidClientTokenId":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case "AccessDeniedException":
			return res(false, "AWS erişim reddi: kimlikte acm:DescribeCertificate izni olmalı")
		case "ThrottlingException":
			return res(false, "AWS istek sınırı aşıldı (ThrottlingException): denetim aralığını artırın")
		case "InvalidArnException":
			return res(false, fmt.Sprintf("ACM: %s sertifika ARN'si geçersiz", id))
		}
		return res(false, fmt.Sprintf("Yanıt ACM API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		Certificate *acmCert `json:"Certificate"`
	}
	if json.Unmarshal(b, &out) != nil || out.Certificate == nil {
		return res(false, fmt.Sprintf("Yanıt ACM API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	return res(acmVerdict(*out.Certificate, c, time.Now()))
}
