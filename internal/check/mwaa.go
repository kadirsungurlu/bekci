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

// Amazon MWAA (Managed Workflows for Apache Airflow) ortam durumu izleyicisi.
// Ortam GetEnvironment (GET /environments/{Name}, AWS imza sürümü 4, hizmet
// airflow) ile okunur. AVAILABLE başarılıdır; CREATE_FAILED, UPDATE_FAILED,
// UNAVAILABLE, DELETING ve DELETED düşürür. CREATING, UPDATING,
// ROLLING_BACK, CREATING_SNAPSHOT, PENDING ve MAINTENANCE beklenir;
// transient_max_min verilirse (dakika) bundan uzun süren geçici durum
// düşürür. AVAILABLE iken son güncelleme (LastUpdate.Status) FAILED ise
// ortam geri alınmış olsa da düşürür (hata kodu ve iletisiyle);
// last_update_ok bunu yalnız iletiye yazar. Bulunamayan ortam düşürür.
// Ortam: ad + bölge, ARN (arn:aws:airflow:<bölge>:<hesap>:environment/<ad>)
// ya da konsol adresi. Yalnız okunur (airflow:GetEnvironment); yönlendirme
// izlenmez.

var (
	mwaaNameRe = regexp.MustCompile(`^[a-zA-Z][0-9a-zA-Z_-]{0,79}$`)
	mwaaARNRe  = regexp.MustCompile(`^arn:aws[a-z-]*:airflow:([a-z]{2}(?:-[a-z]+)+-[0-9]{1,2}):[0-9]{12}:environment/([a-zA-Z][0-9a-zA-Z_-]{0,79})$`)
	mwaaURLRe  = regexp.MustCompile(`#/?environments/([a-zA-Z][0-9a-zA-Z_-]{0,79})(?:[/?]|$)`)
)

type MWAAConfig struct {
	Environment     string `json:"environment"`
	Region          string `json:"region"`
	AccessKey       string `json:"access_key"`
	SecretKey       string `json:"secret_key"`
	SessionToken    string `json:"session_token,omitempty"`
	TransientMaxMin int    `json:"transient_max_min,omitempty"`
	LastUpdateOK    bool   `json:"last_update_ok,omitempty"`
	APIURL          string `json:"api_url,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type mwaaChecker struct{}

func init() { Register("aws_mwaa", mwaaChecker{}) }

// mwaaRef ortam adını ve (varsa) bölgeyi döndürür.
func mwaaRef(s string) (name, region string, ok bool) {
	switch {
	case strings.HasPrefix(s, "arn:"):
		m := mwaaARNRe.FindStringSubmatch(s)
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
		m := mwaaURLRe.FindStringSubmatch(s)
		if m == nil {
			return "", "", false
		}
		if r := mqRegionQS.FindStringSubmatch(s); r != nil {
			region = r[1]
		} else if r := mqRegionHo.FindStringSubmatch(s); r != nil {
			region = r[1]
		}
		return m[1], region, true
	}
	if mwaaNameRe.MatchString(s) {
		return s, "", true
	}
	return "", "", false
}

func (mwaaChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c MWAAConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Environment = strings.TrimSpace(c.Environment)
	if c.Environment == "" {
		return nil, invalid("MWAA ortam adı gerekli")
	}
	name, region, ok := mwaaRef(c.Environment)
	if !ok {
		return nil, invalid("MWAA ortam adı, ARN ya da konsol adresinden alınamadı (ör. veri-akisi)")
	}
	c.Environment = name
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
			return nil, invalid("MWAA uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (mwaaChecker) Target(raw json.RawMessage) string {
	var c MWAAConfig
	json.Unmarshal(raw, &c)
	return "MWAA " + c.Environment + " (" + c.Region + ")"
}

type mwaaEnv struct {
	Name           string `json:"Name"`
	Status         string `json:"Status"`
	AirflowVersion string `json:"AirflowVersion"`
	LastUpdate     *struct {
		Status string `json:"Status"`
		Error  *struct {
			ErrorCode    string `json:"ErrorCode"`
			ErrorMessage string `json:"ErrorMessage"`
		} `json:"Error"`
	} `json:"LastUpdate"`
}

// mwaaTransient geçici (beklenen) ortam durumları.
var mwaaTransient = map[string]string{
	"CREATING":          "oluşturuluyor",
	"UPDATING":          "güncelleniyor",
	"ROLLING_BACK":      "geri alınıyor",
	"CREATING_SNAPSHOT": "anlık görüntü alınıyor",
	"PENDING":           "bekliyor",
	"MAINTENANCE":       "bakımda",
}

// mwaaUpdateErr son güncellemenin hata kodunu ve iletisini verir.
func mwaaUpdateErr(e mwaaEnv) string {
	if e.LastUpdate == nil || e.LastUpdate.Error == nil {
		return ""
	}
	var p []string
	if s := strings.TrimSpace(e.LastUpdate.Error.ErrorCode); s != "" {
		p = append(p, s)
	}
	if s := firstLine(e.LastUpdate.Error.ErrorMessage); s != "" {
		p = append(p, s)
	}
	return strings.Join(p, ": ")
}

// mwaaVerdict ortam durumunu değerlendirir (saf). since: geçici durumun ilk
// görüldüğü an (sıfırsa süre denetlenmez).
func mwaaVerdict(e mwaaEnv, c MWAAConfig, since, now time.Time) (bool, string) {
	name := e.Name
	if name == "" {
		name = c.Environment
	}
	st := strings.ToUpper(strings.TrimSpace(e.Status))
	upd := ""
	if e.LastUpdate != nil {
		upd = strings.ToUpper(strings.TrimSpace(e.LastUpdate.Status))
	}
	errText := mwaaUpdateErr(e)
	switch {
	case st == "AVAILABLE":
		if upd == "FAILED" {
			if errText == "" {
				errText = "ayrıntı yok"
			}
			if !c.LastUpdateOK {
				return false, fmt.Sprintf("MWAA: %s ortamının son güncellemesi başarısız (%s)", name, errText)
			}
			return true, fmt.Sprintf("MWAA: %s ortamı kullanılabilir; son güncelleme başarısız (%s)", name, errText)
		}
		if e.AirflowVersion != "" {
			return true, fmt.Sprintf("MWAA: %s ortamı kullanılabilir (Airflow %s)", name, e.AirflowVersion)
		}
		return true, fmt.Sprintf("MWAA: %s ortamı kullanılabilir", name)
	case mwaaTransient[st] != "":
		if c.TransientMaxMin > 0 && !since.IsZero() {
			if d := now.Sub(since); d >= time.Duration(c.TransientMaxMin)*time.Minute {
				return false, fmt.Sprintf("MWAA: %s ortamı %d dakikadır %s durumunda (%s)", name, int(d.Minutes()), st, mwaaTransient[st])
			}
		}
		return true, fmt.Sprintf("MWAA: %s ortamı %s (%s), bekleniyor", name, mwaaTransient[st], st)
	case errText != "":
		return false, fmt.Sprintf("MWAA: %s ortamı %s durumunda (%s)", name, st, errText)
	}
	return false, fmt.Sprintf("MWAA: %s ortamı %s durumunda", name, st)
}

var mwaaSince = &mskClock{m: map[string]mskSeen{}}

func (mwaaChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c MWAAConfig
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
	if !mwaaNameRe.MatchString(c.Environment) || !awsRegionRe.MatchString(c.Region) {
		return res(false, "MWAA ortam adı ya da bölgesi geçersiz")
	}
	ep := c.APIURL
	if ep == "" {
		// Denetim düzlemi işlemleri "api." ön ekli uçtadır (botocore hostPrefix; SAĞLAM-81).
		ep = "https://api.airflow." + c.Region + ".amazonaws.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep+"/environments/"+url.PathEscape(c.Environment), nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	awsSignV4(req, nil, c.Region, "airflow", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("MWAA yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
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
		case typ == "ResourceNotFoundException" || (typ == "" && resp.StatusCode == http.StatusNotFound):
			return res(false, fmt.Sprintf("MWAA ortamı %s bölgesinde bulunamadı: %s", c.Region, c.Environment))
		case typ == "UnrecognizedClientException", typ == "InvalidSignatureException", typ == "SignatureDoesNotMatch", typ == "IncompleteSignatureException",
			typ == "ExpiredTokenException", typ == "InvalidClientTokenId", typ == "UnauthorizedException" || (typ == "" && resp.StatusCode == http.StatusUnauthorized):
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case typ == "AccessDeniedException", typ == "ForbiddenException", typ == "" && resp.StatusCode == http.StatusForbidden:
			return res(false, "AWS erişim reddi: kimlikte airflow:GetEnvironment izni olmalı")
		case typ == "TooManyRequestsException", typ == "ThrottlingException", resp.StatusCode == http.StatusTooManyRequests:
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt MWAA API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		Environment *mwaaEnv `json:"Environment"`
	}
	if json.Unmarshal(b, &out) != nil || out.Environment == nil || out.Environment.Status == "" {
		return res(false, fmt.Sprintf("Yanıt MWAA API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	now := time.Now()
	st := strings.ToUpper(out.Environment.Status)
	since := mwaaSince.mark(c.Region+"/"+c.Environment, st, mwaaTransient[st] != "", now)
	return res(mwaaVerdict(*out.Environment, c, since, now))
}
