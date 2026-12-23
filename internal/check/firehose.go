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

// Amazon Data Firehose teslim akışı durumu izleyicisi. Akış
// Firehose_20150804.DescribeDeliveryStream (JSON 1.1 POST, AWS imza sürümü 4,
// hizmet firehose) ile okunur. DeliveryStreamStatus ACTIVE başarılı; CREATING
// beklenir (transient_max_min verilirse bundan uzun süren durum düşürür);
// CREATING_FAILED, DELETING_FAILED ve DELETING düşürür (FailureDescription
// iletide). Akış etkinken sunucu taraflı şifreleme ENABLING_FAILED ya da
// DISABLING_FAILED durumundaysa da düşer; ENABLING/DISABLING iletide not olur.
// Akış: ad + bölge, ARN (arn:aws:firehose:<bölge>:<hesap>:deliverystream/<ad>)
// ya da konsol adresi. Yalnız okunur (firehose:DescribeDeliveryStream);
// yönlendirme izlenmez.

var fhNameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

var fhARNRe = regexp.MustCompile(`^arn:aws[a-z-]*:firehose:([a-z]{2}(?:-[a-z]+)+-[0-9]{1,2}):[0-9]{12}:deliverystream/([A-Za-z0-9_.-]{1,64})$`)

type FirehoseConfig struct {
	Stream          string `json:"stream"`
	Region          string `json:"region"`
	AccessKey       string `json:"access_key"`
	SecretKey       string `json:"secret_key"`
	SessionToken    string `json:"session_token,omitempty"`
	TransientMaxMin int    `json:"transient_max_min,omitempty"`
	APIURL          string `json:"api_url,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type firehoseChecker struct{}

func init() { Register("aws_firehose", firehoseChecker{}) }

// fhRef ARN'den ya da konsol adresinden (…/firehose/home?region=x#/details/<ad>/monitoring)
// akış adını ve bölgeyi ayıklar.
func fhRef(s string) (name, region string, ok bool) {
	if strings.HasPrefix(s, "arn:") {
		m := fhARNRe.FindStringSubmatch(s)
		if m == nil {
			return "", "", false
		}
		return m[2], m[1], true
	}
	u, err := url.Parse(s)
	if err != nil || !strings.Contains(u.Hostname(), "console.aws.amazon.com") {
		return "", "", false
	}
	f := u.Fragment
	if i := strings.IndexByte(f, '?'); i >= 0 {
		f = f[:i]
	}
	parts := strings.Split(strings.Trim(f, "/"), "/")
	for i := 0; i+1 < len(parts); i++ {
		if parts[i] == "details" {
			name, _ = url.PathUnescape(parts[i+1])
			break
		}
	}
	if !fhNameRe.MatchString(name) {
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

func (firehoseChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c FirehoseConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Stream = strings.TrimSpace(c.Stream)
	if c.Stream == "" {
		return nil, invalid("Firehose teslim akışı adı gerekli")
	}
	if strings.HasPrefix(c.Stream, "arn:") || strings.Contains(c.Stream, "://") {
		n, r, ok := fhRef(c.Stream)
		if !ok {
			return nil, invalid("Firehose akış adı, ARN ya da konsol adresinden alınamadı (ör. olay-akisi)")
		}
		c.Stream = n
		if strings.TrimSpace(c.Region) == "" {
			c.Region = r
		}
	}
	if !fhNameRe.MatchString(c.Stream) {
		return nil, invalid("Firehose teslim akışı adı geçersiz")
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
			return nil, invalid("Firehose uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (firehoseChecker) Target(raw json.RawMessage) string {
	var c FirehoseConfig
	json.Unmarshal(raw, &c)
	return "Firehose " + c.Stream + " (" + c.Region + ")"
}

type fhFailure struct {
	Type    string `json:"Type"`
	Details string `json:"Details"`
}

type fhStream struct {
	DeliveryStreamName   string     `json:"DeliveryStreamName"`
	DeliveryStreamStatus string     `json:"DeliveryStreamStatus"`
	DeliveryStreamType   string     `json:"DeliveryStreamType"`
	FailureDescription   *fhFailure `json:"FailureDescription"`
	Encryption           *struct {
		Status             string     `json:"Status"`
		FailureDescription *fhFailure `json:"FailureDescription"`
	} `json:"DeliveryStreamEncryptionConfiguration"`
	Destinations []json.RawMessage `json:"Destinations"`
}

// fhWhy hata açıklamasını "TÜR: ayrıntı" biçiminde tek satıra indirir.
func fhWhy(f *fhFailure) string {
	if f == nil {
		return ""
	}
	t, d := strings.TrimSpace(f.Type), smReason(f.Details)
	switch {
	case t != "" && d != "":
		return t + ": " + d
	case d != "":
		return d
	}
	return t
}

// fhVerdict akış durumunu değerlendirir (saf). since: CREATING durumunun ilk
// görülme anı (sıfır = bilinmiyor).
func fhVerdict(s fhStream, c FirehoseConfig, since, now time.Time) (bool, string) {
	name := s.DeliveryStreamName
	if name == "" {
		name = c.Stream
	}
	st := strings.ToUpper(strings.TrimSpace(s.DeliveryStreamStatus))
	switch st {
	case "ACTIVE":
	case "CREATING":
		if c.TransientMaxMin > 0 && !since.IsZero() {
			if d := now.Sub(since); d >= time.Duration(c.TransientMaxMin)*time.Minute {
				return false, fmt.Sprintf("Firehose: %s akışı %d dakikadır oluşturuluyor", name, int(d.Minutes()))
			}
		}
		return true, fmt.Sprintf("Firehose: %s akışı oluşturuluyor, bekleniyor", name)
	default:
		if why := fhWhy(s.FailureDescription); why != "" {
			return false, fmt.Sprintf("Firehose: %s akışı %s durumunda: %s", name, st, why)
		}
		return false, fmt.Sprintf("Firehose: %s akışı %s durumunda", name, st)
	}
	if s.Encryption != nil {
		es := strings.ToUpper(strings.TrimSpace(s.Encryption.Status))
		switch es {
		case "ENABLING_FAILED", "DISABLING_FAILED":
			if why := fhWhy(s.Encryption.FailureDescription); why != "" {
				return false, fmt.Sprintf("Firehose: %s akışının şifrelemesi %s durumunda: %s", name, es, why)
			}
			return false, fmt.Sprintf("Firehose: %s akışının şifrelemesi %s durumunda", name, es)
		case "ENABLING":
			return true, fmt.Sprintf("Firehose: %s akışı etkin, şifreleme açılıyor", name)
		case "DISABLING":
			return true, fmt.Sprintf("Firehose: %s akışı etkin, şifreleme kapatılıyor", name)
		}
	}
	if typ := strings.TrimSpace(s.DeliveryStreamType); typ != "" {
		return true, fmt.Sprintf("Firehose: %s akışı etkin (%s, %d hedef)", name, typ, len(s.Destinations))
	}
	return true, fmt.Sprintf("Firehose: %s akışı etkin, %d hedef", name, len(s.Destinations))
}

var fhSince = &mskClock{m: map[string]mskSeen{}}

func (firehoseChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c FirehoseConfig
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
	if !fhNameRe.MatchString(c.Stream) || !awsRegionRe.MatchString(c.Region) {
		return res(false, "Firehose teslim akışı adı geçersiz")
	}
	ep := c.APIURL
	if ep == "" {
		ep = "https://firehose." + c.Region + ".amazonaws.com"
		if strings.HasPrefix(c.Region, "cn-") {
			ep += ".cn"
		}
	}
	body, _ := json.Marshal(map[string]any{"DeliveryStreamName": c.Stream, "Limit": 1})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", "Firehose_20150804.DescribeDeliveryStream")
	awsSignV4(req, body, c.Region, "firehose", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("Firehose yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		switch typ := sfnErrType(resp, b); typ {
		case "ResourceNotFoundException":
			return res(false, fmt.Sprintf("Firehose: %s akışı %s bölgesinde bulunamadı", c.Stream, c.Region))
		case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "IncompleteSignatureException", "ExpiredTokenException", "InvalidClientTokenId", "MissingAuthenticationToken":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case "AccessDeniedException":
			return res(false, "AWS erişim reddi: kimlikte firehose:DescribeDeliveryStream izni olmalı")
		case "ThrottlingException", "LimitExceededException":
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt Firehose API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		Desc *fhStream `json:"DeliveryStreamDescription"`
	}
	if json.Unmarshal(b, &out) != nil || out.Desc == nil || out.Desc.DeliveryStreamStatus == "" {
		return res(false, fmt.Sprintf("Yanıt Firehose API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	now := time.Now()
	st := strings.ToUpper(strings.TrimSpace(out.Desc.DeliveryStreamStatus))
	since := fhSince.mark(c.Region+"/"+c.Stream, st, st == "CREATING", now)
	return res(fhVerdict(*out.Desc, c, since, now))
}
