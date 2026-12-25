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

// AWS Elastic Beanstalk ortam sağlığı izleyicisi. Sorgu API'si
// (GET https://elasticbeanstalk.{bölge}.amazonaws.com/?Action=DescribeEnvironments
// &Version=2010-12-01&EnvironmentNames.member.1=… ya da EnvironmentIds.member.1=…)
// AWS imza sürümü 4 ile (hizmet elasticbeanstalk) imzalanır; yanıt XML.
// Status Terminated/Terminating ya da Health Red çalışmıyor (iletide
// HealthStatus: Severe, Degraded …); Yellow yalnız yellow_down açıkken düşer,
// kapalıyken başarılı ama iletide uyarı. Grey (güncelleniyor, bilinmiyor) ve
// Green başarılı. Ortam: ad, e-… kimliği ya da konsol adresi
// (…/elasticbeanstalk/home?region=x#/environment/dashboard?environmentId=e-…);
// adresten bölge de alınır. Yalnız okunur (elasticbeanstalk:DescribeEnvironments
// izni yeter); yönlendirme izlenmez.

var (
	ebEnvIDRe   = regexp.MustCompile(`^e-[a-z0-9]{10}$`)
	ebEnvNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{2,38}[A-Za-z0-9]$`)
	ebAppRe     = regexp.MustCompile(`^[^\x00-\x1f]{1,100}$`)
)

type BeanstalkConfig struct {
	Environment  string `json:"environment"`
	Application  string `json:"application,omitempty"`
	Region       string `json:"region"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	YellowDown   bool   `json:"yellow_down"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type beanstalkChecker struct{}

func init() { Register("aws_beanstalk", beanstalkChecker{}) }

// beanstalkFromURL konsol adresinden ortamı (kimlik ya da ad), uygulamayı ve
// bölgeyi ayıklar. Gezinme bilgisi parçada (#/environment/dashboard?…).
func beanstalkFromURL(s string) (env, app, region string, ok bool) {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", "", "", false
	}
	if m := amplifyConsoleRe.FindStringSubmatch(strings.ToLower(u.Hostname())); m != nil {
		region = m[1]
	}
	q := u.Query()
	if r := q.Get("region"); r != "" {
		region = r
	}
	frag := u.Fragment
	path := frag
	if i := strings.IndexByte(frag, '?'); i >= 0 {
		path = frag[:i]
		if fq, err := url.ParseQuery(frag[i+1:]); err == nil {
			for k, v := range fq {
				q[k] = v
			}
		}
	}
	app = q.Get("applicationName")
	if id := strings.ToLower(q.Get("environmentId")); ebEnvIDRe.MatchString(id) {
		return id, app, region, true
	}
	if n := q.Get("environmentName"); n != "" {
		return n, app, region, true
	}
	// Yeni konsol: #/environment/e-…/… ya da yol içinde e-… kimliği.
	for _, p := range strings.Split(u.Path+"/"+path, "/") {
		if p = strings.ToLower(p); ebEnvIDRe.MatchString(p) {
			return p, app, region, true
		}
	}
	return "", "", "", false
}

func beanstalkEndpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://elasticbeanstalk." + region + ".amazonaws.com.cn"
	}
	return "https://elasticbeanstalk." + region + ".amazonaws.com"
}

const ebEnvMsg = "Elastic Beanstalk ortamı ad (ör. web-prod), e-… kimliği ya da konsol adresi olmalı"

func (beanstalkChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c BeanstalkConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Environment = strings.TrimSpace(c.Environment)
	c.Application = strings.TrimSpace(c.Application)
	if strings.Contains(c.Environment, "://") {
		e, a, r, ok := beanstalkFromURL(c.Environment)
		if !ok {
			return nil, invalid(ebEnvMsg)
		}
		c.Environment = e
		if c.Application == "" {
			c.Application = a
		}
		if strings.TrimSpace(c.Region) == "" {
			c.Region = r
		}
	}
	if l := strings.ToLower(c.Environment); ebEnvIDRe.MatchString(l) {
		c.Environment = l
	} else if !ebEnvNameRe.MatchString(c.Environment) {
		return nil, invalid(ebEnvMsg)
	}
	if c.Application != "" && !ebAppRe.MatchString(c.Application) {
		return nil, invalid("Elastic Beanstalk uygulama adı geçersiz")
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
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("Elastic Beanstalk uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (beanstalkChecker) Target(raw json.RawMessage) string {
	var c BeanstalkConfig
	json.Unmarshal(raw, &c)
	return c.Environment + " (" + c.Region + ")"
}

type ebEnv struct {
	EnvironmentName string `xml:"EnvironmentName"`
	EnvironmentID   string `xml:"EnvironmentId"`
	Status          string `xml:"Status"`
	Health          string `xml:"Health"`
	HealthStatus    string `xml:"HealthStatus"`
	VersionLabel    string `xml:"VersionLabel"`
}

// beanstalkVerdict ortam bilgisini değerlendirir (saf).
func beanstalkVerdict(envs []ebEnv, c BeanstalkConfig) (bool, string) {
	// Uç süzgeci yok sayıp başka ortam döndürürse (moto 5.2.7 böyle) o ortam sayılmaz.
	keep := envs[:0:0]
	for _, x := range envs {
		if (x.EnvironmentName == "" && x.EnvironmentID == "") || strings.EqualFold(x.EnvironmentName, c.Environment) || x.EnvironmentID == c.Environment {
			keep = append(keep, x)
		}
	}
	envs = keep
	var e *ebEnv
	for i := range envs {
		if !strings.HasPrefix(envs[i].Status, "Terminat") {
			e = &envs[i]
			break
		}
	}
	if e == nil && len(envs) > 0 {
		e = &envs[0]
	}
	if e == nil {
		return false, fmt.Sprintf("Elastic Beanstalk: %s ortamı %s bölgesinde bulunamadı", c.Environment, c.Region)
	}
	name := e.EnvironmentName
	if name == "" {
		name = c.Environment
	}
	hs := e.HealthStatus
	if hs == "" {
		hs = e.Health
	}
	ver := ""
	if e.VersionLabel != "" {
		ver = ", " + e.VersionLabel
	}
	switch {
	case e.Status == "Terminated" || e.Status == "Terminating":
		return false, fmt.Sprintf("Elastic Beanstalk: %s ortamı sonlandırıldı (%s)", name, e.Status)
	case e.Health == "Red":
		return false, fmt.Sprintf("Elastic Beanstalk: %s sağlık kırmızı (%s), durum %s%s", name, hs, e.Status, ver)
	case e.Health == "Yellow" && c.YellowDown:
		return false, fmt.Sprintf("Elastic Beanstalk: %s sağlık sarı (%s), durum %s%s", name, hs, e.Status, ver)
	case e.Health == "Yellow":
		return true, fmt.Sprintf("Elastic Beanstalk: %s sağlık sarı (%s), uyarı sayılıyor, durum %s%s", name, hs, e.Status, ver)
	case e.Health == "Grey":
		return true, fmt.Sprintf("Elastic Beanstalk: %s sağlık bilgisi yok (%s), durum %s%s", name, hs, e.Status, ver)
	}
	return true, fmt.Sprintf("Elastic Beanstalk: %s sağlıklı (%s), durum %s%s", name, hs, e.Status, ver)
}

func (beanstalkChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c BeanstalkConfig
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
		ep = beanstalkEndpoint(c.Region)
	}
	q := url.Values{}
	q.Set("Action", "DescribeEnvironments")
	q.Set("Version", "2010-12-01")
	q.Set("IncludeDeleted", "false")
	if ebEnvIDRe.MatchString(c.Environment) {
		q.Set("EnvironmentIds.member.1", c.Environment)
	} else {
		q.Set("EnvironmentNames.member.1", c.Environment)
	}
	if c.Application != "" {
		q.Set("ApplicationName", c.Application)
	}
	// url.Values.Encode boşluğu + yapar; SigV4 %20 ister.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep+"/?"+strings.ReplaceAll(q.Encode(), "+", "%20"), nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	awsSignV4(req, nil, c.Region, "elasticbeanstalk", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("Elastic Beanstalk yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Code string `xml:"Error>Code"`
		}
		xml.Unmarshal(b, &e)
		typ := e.Code
		switch {
		case typ == "InvalidClientTokenId", typ == "SignatureDoesNotMatch", typ == "IncompleteSignature", typ == "ExpiredToken",
			typ == "UnrecognizedClientException", typ == "InvalidSignatureException", typ == "ExpiredTokenException":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case typ == "AccessDenied", typ == "AccessDeniedException", typ == "UnauthorizedOperation", typ == "InsufficientPrivilegesException",
			typ == "" && resp.StatusCode == http.StatusForbidden:
			return res(false, "AWS erişim reddi: kimlikte elasticbeanstalk:DescribeEnvironments izni olmalı")
		case typ == "Throttling", typ == "ThrottlingException", typ == "RequestLimitExceeded", resp.StatusCode == http.StatusTooManyRequests:
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt Elastic Beanstalk API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		XMLName xml.Name `xml:"DescribeEnvironmentsResponse"`
		Result  *struct {
			Envs []ebEnv `xml:"Environments>member"`
		} `xml:"DescribeEnvironmentsResult"`
	}
	if xml.Unmarshal(b, &out) != nil || out.Result == nil {
		return res(false, fmt.Sprintf("Yanıt Elastic Beanstalk API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	up, m := beanstalkVerdict(out.Result.Envs, c)
	return res(up, m)
}
