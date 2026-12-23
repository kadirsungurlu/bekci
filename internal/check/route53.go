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
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS Route 53 sağlık denetimi durumu izleyicisi. Route 53'ün dünyanın
// dört bir yanındaki denetleyicilerinin son gözlemleri
// (GET https://route53.amazonaws.com/2013-04-01/healthcheck/{kimlik}/status)
// AWS imza sürümü 4 ile (bölge us-east-1, hizmet route53) okunur; yanıt XML.
// Her gözlemin StatusReport.Status metni "Success: …" ya da "Failure: …"
// ile başlar. Başarısız denetleyici oranı fail_pct'nin (varsayılan %50)
// üstündeyse düşürür; ileti başarısız denetleyici sayısını, ilk bölgeyi ve
// Route 53'ün nedenini verir. Gözlem yoksa ya da denetim bulunamazsa düşürür.
// Hesaplanan (calculated) ve CloudWatch alarmına bağlı denetimler bu API ile
// okunamaz. Denetim: kimlik (UUID) ya da konsol adresi. Yalnız okunur
// (route53:GetHealthCheckStatus izni yeter); yönlendirme izlenmez.

var r53IDRe = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)

const r53Region = "us-east-1"

type Route53HealthConfig struct {
	HealthCheck  string `json:"health_check"` // kimlik
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	FailPct      int    `json:"fail_pct,omitempty"`
	Name         string `json:"name,omitempty"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type r53Checker struct{}

func init() { Register("aws_route53_health", r53Checker{}) }

// r53FromRef kimlikten ya da konsol adresinden sağlık denetimi kimliğini ayıklar.
func r53FromRef(s string) (string, bool) {
	if !strings.Contains(s, "/") {
		if r53IDRe.FindString(s) == s {
			return strings.ToLower(s), true
		}
		return "", false
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || !strings.HasSuffix(strings.ToLower(u.Hostname()), "console.aws.amazon.com") {
		return "", false
	}
	if id := r53IDRe.FindString(u.Path + "#" + u.Fragment); id != "" {
		return strings.ToLower(id), true
	}
	return "", false
}

func (r53Checker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c Route53HealthConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	hc := strings.TrimSpace(c.HealthCheck)
	if hc == "" {
		return nil, invalid("Sağlık denetimi kimliği gerekli")
	}
	id, ok := r53FromRef(hc)
	if !ok {
		return nil, invalid("Sağlık denetimi kimliği ya da konsol adresinden alınamadı (ör. abcdef12-3456-7890-abcd-ef1234567890)")
	}
	c.HealthCheck = id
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
	if c.FailPct < 0 || c.FailPct > 99 {
		return nil, invalid("Başarısız denetleyici oranı 0 ile 99 arasında olmalı")
	}
	c.Name = strings.TrimSpace(c.Name)
	if len([]rune(c.Name)) > 80 {
		return nil, invalid("Görünen ad en çok 80 karakter olmalı")
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("Route 53 uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func r53Name(c Route53HealthConfig) string {
	if c.Name != "" {
		return c.Name
	}
	return c.HealthCheck
}

func (r53Checker) Target(raw json.RawMessage) string {
	var c Route53HealthConfig
	json.Unmarshal(raw, &c)
	return "Route 53 " + r53Name(c)
}

type r53Obs struct{ Region, IP, Status string }

// r53Verdict denetleyici gözlemlerini değerlendirir (saf).
func r53Verdict(obs []r53Obs, c Route53HealthConfig) (bool, string) {
	name := r53Name(c)
	pct := c.FailPct
	if pct <= 0 {
		pct = 50
	}
	if len(obs) == 0 {
		return false, fmt.Sprintf("Route 53: %s sağlık denetiminde henüz denetleyici gözlemi yok", name)
	}
	var bad []r53Obs
	for _, o := range obs {
		if !strings.HasPrefix(strings.TrimSpace(o.Status), "Success") {
			bad = append(bad, o)
		}
	}
	if len(bad) == 0 {
		return true, fmt.Sprintf("Route 53: %s sağlık denetiminde %d denetleyicinin tümü başarılı", name, len(obs))
	}
	why := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(bad[0].Status), "Failure:"))
	why = firstLine(why)
	where := bad[0].Region
	if where == "" {
		where = bad[0].IP
	}
	if len(bad)*100 > pct*len(obs) {
		return false, fmt.Sprintf("Route 53: %s sağlık denetiminde %d/%d denetleyici başarısız (%s: %s)", name, len(bad), len(obs), where, why)
	}
	return true, fmt.Sprintf("Route 53: %s sağlık denetiminde %d/%d denetleyici başarısız, sınırın altında (%s: %s)", name, len(bad), len(obs), where, why)
}

func (r53Checker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c Route53HealthConfig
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
		ep = "https://route53.amazonaws.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep+"/2013-04-01/healthcheck/"+url.PathEscape(c.HealthCheck)+"/status", nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	awsSignV4(req, nil, r53Region, "route53", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("Route 53 yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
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
			return res(false, "AWS erişim reddi: kimlikte route53:GetHealthCheckStatus izni olmalı")
		case typ == "Throttling", typ == "ThrottlingException", typ == "PriorRequestNotComplete", resp.StatusCode == http.StatusTooManyRequests:
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		case typ == "NoSuchHealthCheck":
			return res(false, fmt.Sprintf("Route 53: %s sağlık denetimi bulunamadı", r53Name(c)))
		case typ == "InvalidInput":
			return res(false, fmt.Sprintf("Route 53: %s sağlık denetiminin durumu okunamadı (hesaplanan ya da CloudWatch alarmına bağlı denetimler desteklenmez)", r53Name(c)))
		}
		return res(false, fmt.Sprintf("Yanıt Route 53 API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		XMLName xml.Name `xml:"GetHealthCheckStatusResponse"`
		Obs     []struct {
			Region string `xml:"Region"`
			IP     string `xml:"IPAddress"`
			Status string `xml:"StatusReport>Status"`
		} `xml:"HealthCheckObservations>HealthCheckObservation"`
	}
	if xml.Unmarshal(b, &out) != nil {
		return res(false, fmt.Sprintf("Yanıt Route 53 API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	obs := make([]r53Obs, 0, len(out.Obs))
	for _, o := range out.Obs {
		obs = append(obs, r53Obs{Region: strings.TrimSpace(o.Region), IP: strings.TrimSpace(o.IP), Status: o.Status})
	}
	return res(r53Verdict(obs, c))
}
