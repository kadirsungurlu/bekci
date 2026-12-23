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

// Amazon SageMaker uç noktası durumu izleyicisi. Uç nokta
// SageMaker.DescribeEndpoint (JSON 1.1 POST, AWS imza sürümü 4, hizmet
// sagemaker) ile okunur. InService başarılı; Creating, Updating,
// SystemUpdating ve RollingBack beklenir (transient_max_min verilirse bundan
// uzun süren geçici durum düşürür); Failed, OutOfService, UpdateRollbackFailed
// ve Deleting düşürür, ileti FailureReason değerini verir. InService iken
// istenen örnek sayısı sıfırdan büyük olup hiç örneği çalışmayan üretim
// varyantı düşürür; eksik örnek yalnız iletide yazılır. Uç nokta: ad + bölge,
// ARN (arn:aws:sagemaker:<bölge>:<hesap>:endpoint/<ad>) ya da konsol adresi.
// Yalnız okunur (sagemaker:DescribeEndpoint); yönlendirme izlenmez.

var (
	smNameRe = regexp.MustCompile(`^[a-zA-Z0-9](-*[a-zA-Z0-9]){0,62}$`)
	smARNRe  = regexp.MustCompile(`^arn:aws[a-z-]*:sagemaker:([a-z]{2}(?:-[a-z]+)+-[0-9]{1,2}):[0-9]{12}:endpoint/([a-zA-Z0-9](?:-*[a-zA-Z0-9]){0,62})$`)
	smURLRe  = regexp.MustCompile(`#/endpoints/([a-zA-Z0-9](?:-*[a-zA-Z0-9]){0,62})(?:[/?]|$)`)
)

type SageMakerConfig struct {
	Endpoint        string `json:"endpoint"`
	Region          string `json:"region"`
	AccessKey       string `json:"access_key"`
	SecretKey       string `json:"secret_key"`
	SessionToken    string `json:"session_token,omitempty"`
	TransientMaxMin int    `json:"transient_max_min,omitempty"`
	APIURL          string `json:"api_url,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type sageMakerChecker struct{}

func init() { Register("aws_sagemaker", sageMakerChecker{}) }

// smRef uç nokta adını ve (varsa) bölgeyi döndürür.
func smRef(s string) (name, region string, ok bool) {
	switch {
	case strings.HasPrefix(s, "arn:"):
		m := smARNRe.FindStringSubmatch(s)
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
		m := smURLRe.FindStringSubmatch(s)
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
	if smNameRe.MatchString(s) {
		return s, "", true
	}
	return "", "", false
}

func (sageMakerChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c SageMakerConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Endpoint = strings.TrimSpace(c.Endpoint)
	if c.Endpoint == "" {
		return nil, invalid("SageMaker uç noktası adı gerekli")
	}
	name, region, ok := smRef(c.Endpoint)
	if !ok {
		return nil, invalid("SageMaker uç noktası adı, ARN ya da konsol adresinden alınamadı (ör. siparis-tahmin)")
	}
	c.Endpoint = name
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
			return nil, invalid("SageMaker uç noktası adresi http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (sageMakerChecker) Target(raw json.RawMessage) string {
	var c SageMakerConfig
	json.Unmarshal(raw, &c)
	return "SageMaker " + c.Endpoint + " (" + c.Region + ")"
}

type smVariant struct {
	VariantName          string `json:"VariantName"`
	CurrentInstanceCount *int   `json:"CurrentInstanceCount"`
	DesiredInstanceCount *int   `json:"DesiredInstanceCount"`
}

type smEndpoint struct {
	EndpointName       string      `json:"EndpointName"`
	EndpointStatus     string      `json:"EndpointStatus"`
	FailureReason      string      `json:"FailureReason"`
	ProductionVariants []smVariant `json:"ProductionVariants"`
}

// smTransient geçici (beklenen) uç nokta durumları.
var smTransient = map[string]string{
	"Creating":       "oluşturuluyor",
	"Updating":       "güncelleniyor",
	"SystemUpdating": "sistem güncellemesi yapılıyor",
	"RollingBack":    "güncelleme geri alınıyor",
}

// smReason FailureReason değerini tek satıra ve 200 karaktere indirir.
func smReason(s string) string {
	s = strings.TrimSpace(strings.SplitN(s, "\n", 2)[0])
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200]) + "…"
	}
	return s
}

// smVerdict uç nokta durumunu değerlendirir (saf). since: geçici durumun ilk
// görülme anı (sıfır = bilinmiyor).
func smVerdict(e smEndpoint, c SageMakerConfig, since, now time.Time) (bool, string) {
	name := e.EndpointName
	if name == "" {
		name = c.Endpoint
	}
	st := strings.TrimSpace(e.EndpointStatus)
	switch {
	case st == "InService":
	case smTransient[st] != "":
		if c.TransientMaxMin > 0 && !since.IsZero() {
			if d := now.Sub(since); d >= time.Duration(c.TransientMaxMin)*time.Minute {
				return false, fmt.Sprintf("SageMaker: %s uç noktası %d dakikadır %s durumunda (%s)", name, int(d.Minutes()), st, smTransient[st])
			}
		}
		return true, fmt.Sprintf("SageMaker: %s uç noktası %s (%s), bekleniyor", name, smTransient[st], st)
	default:
		if r := smReason(e.FailureReason); r != "" {
			return false, fmt.Sprintf("SageMaker: %s uç noktası %s durumunda: %s", name, st, r)
		}
		return false, fmt.Sprintf("SageMaker: %s uç noktası %s durumunda", name, st)
	}
	var short []string
	for _, v := range e.ProductionVariants {
		if v.DesiredInstanceCount == nil || v.CurrentInstanceCount == nil || *v.DesiredInstanceCount <= 0 {
			continue
		}
		if *v.CurrentInstanceCount <= 0 {
			return false, fmt.Sprintf("SageMaker: %s uç noktasının %s varyantında çalışan örnek yok (0/%d)", name, v.VariantName, *v.DesiredInstanceCount)
		}
		if *v.CurrentInstanceCount < *v.DesiredInstanceCount {
			short = append(short, fmt.Sprintf("%s %d/%d", v.VariantName, *v.CurrentInstanceCount, *v.DesiredInstanceCount))
		}
	}
	if len(short) > 0 {
		return true, fmt.Sprintf("SageMaker: %s uç noktası hizmette, eksik örnek: %s", name, strings.Join(short, ", "))
	}
	return true, fmt.Sprintf("SageMaker: %s uç noktası hizmette (%d varyant)", name, len(e.ProductionVariants))
}

var smSince = &mskClock{m: map[string]mskSeen{}}

func (sageMakerChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c SageMakerConfig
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
	if !smNameRe.MatchString(c.Endpoint) || !awsRegionRe.MatchString(c.Region) {
		return res(false, "SageMaker uç noktası adı geçersiz")
	}
	ep := c.APIURL
	if ep == "" {
		ep = "https://api.sagemaker." + c.Region + ".amazonaws.com"
	}
	body, _ := json.Marshal(map[string]string{"EndpointName": c.Endpoint})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", "SageMaker.DescribeEndpoint")
	awsSignV4(req, body, c.Region, "sagemaker", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("SageMaker yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		switch typ := sfnErrType(resp, b); typ {
		case "ValidationException", "ResourceNotFound", "ResourceNotFoundException":
			if bytes.Contains(bytes.ToLower(b), []byte("could not find")) || typ != "ValidationException" {
				return res(false, fmt.Sprintf("SageMaker: %s uç noktası %s bölgesinde bulunamadı", c.Endpoint, c.Region))
			}
		case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "IncompleteSignatureException", "ExpiredTokenException", "InvalidClientTokenId", "MissingAuthenticationToken":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case "AccessDeniedException":
			return res(false, "AWS erişim reddi: kimlikte sagemaker:DescribeEndpoint izni olmalı")
		case "ThrottlingException", "RequestLimitExceeded", "LimitExceededException":
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt SageMaker API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var e smEndpoint
	if json.Unmarshal(b, &e) != nil || e.EndpointStatus == "" {
		return res(false, fmt.Sprintf("Yanıt SageMaker API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	now := time.Now()
	st := strings.TrimSpace(e.EndpointStatus)
	since := smSince.mark(c.Region+"/"+c.Endpoint, st, smTransient[st] != "", now)
	return res(smVerdict(e, c, since, now))
}
