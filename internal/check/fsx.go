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

// Amazon FSx dosya sistemi durumu izleyicisi. Dosya sistemi
// AWSSimbaAPIService_v20180301.DescribeFileSystems (JSON 1.1 POST, AWS imza
// sürümü 4, hizmet fsx) ile okunur. Lifecycle AVAILABLE başarılı; CREATING ve
// UPDATING beklenir (transient_max_min verilirse bundan uzun süren durum
// düşürür); FAILED, MISCONFIGURED, MISCONFIGURED_UNAVAILABLE ve DELETING
// düşürür, ileti FailureDetails.Message'ı verir. Dosya sistemi: fs-… kimliği
// + bölge, ARN (arn:aws:fsx:<bölge>:<hesap>:file-system/fs-…) ya da konsol
// adresi. Yalnız okunur (fsx:DescribeFileSystems); yönlendirme izlenmez.

var (
	fsxIDRe  = regexp.MustCompile(`^fs-[0-9a-f]{8,17}$`)
	fsxARNRe = regexp.MustCompile(`^arn:aws[a-z-]*:fsx:([a-z]{2}(?:-[a-z]+)+-[0-9]{1,2}):[0-9]{12}:file-system/(fs-[0-9a-f]{8,17})$`)
	fsxURLRe = regexp.MustCompile(`#/?[A-Za-z/-]*?(fs-[0-9a-f]{8,17})(?:[/?&]|$)`)
)

type FSxConfig struct {
	FileSystem      string `json:"file_system"`
	Region          string `json:"region"`
	AccessKey       string `json:"access_key"`
	SecretKey       string `json:"secret_key"`
	SessionToken    string `json:"session_token,omitempty"`
	TransientMaxMin int    `json:"transient_max_min,omitempty"`
	APIURL          string `json:"api_url,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type fsxChecker struct{}

func init() { Register("aws_fsx", fsxChecker{}) }

// fsxRef dosya sistemi kimliğini ve (varsa) bölgeyi döndürür.
func fsxRef(s string) (id, region string, ok bool) {
	switch {
	case strings.HasPrefix(s, "arn:"):
		m := fsxARNRe.FindStringSubmatch(s)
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
		m := fsxURLRe.FindStringSubmatch(s)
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
	if fsxIDRe.MatchString(s) {
		return s, "", true
	}
	return "", "", false
}

func (fsxChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c FSxConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.FileSystem = strings.TrimSpace(c.FileSystem)
	if c.FileSystem == "" {
		return nil, invalid("FSx dosya sistemi kimliği gerekli")
	}
	id, region, ok := fsxRef(c.FileSystem)
	if !ok {
		return nil, invalid("FSx dosya sistemi kimliği, ARN ya da konsol adresinden alınamadı (ör. fs-0123456789abcdef0)")
	}
	c.FileSystem = id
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
			return nil, invalid("FSx uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (fsxChecker) Target(raw json.RawMessage) string {
	var c FSxConfig
	json.Unmarshal(raw, &c)
	return "FSx " + c.FileSystem + " (" + c.Region + ")"
}

type fsxFileSystem struct {
	FileSystemId   string `json:"FileSystemId"`
	FileSystemType string `json:"FileSystemType"`
	Lifecycle      string `json:"Lifecycle"`
	FailureDetails struct {
		Message string `json:"Message"`
	} `json:"FailureDetails"`
	Tags []struct {
		Key   string `json:"Key"`
		Value string `json:"Value"`
	} `json:"Tags"`
}

// fsxTransient beklenen geçici durumlar.
var fsxTransient = map[string]string{
	"CREATING": "oluşturuluyor",
	"UPDATING": "güncelleniyor",
}

// fsxVerdict dosya sistemi durumunu değerlendirir (saf). since: geçici
// durumun ilk görülme anı (sıfır = bilinmiyor).
func fsxVerdict(f fsxFileSystem, c FSxConfig, since, now time.Time) (bool, string) {
	name := c.FileSystem
	for _, t := range f.Tags {
		if t.Key == "Name" && strings.TrimSpace(t.Value) != "" {
			name = smReason(t.Value) + " (" + c.FileSystem + ")"
			break
		}
	}
	if typ := strings.TrimSpace(f.FileSystemType); typ != "" {
		name += " [" + typ + "]"
	}
	st := strings.TrimSpace(f.Lifecycle)
	why := smReason(f.FailureDetails.Message)
	switch {
	case st == "AVAILABLE":
		return true, fmt.Sprintf("FSx: %s dosya sistemi kullanılabilir", name)
	case fsxTransient[st] != "":
		if c.TransientMaxMin > 0 && !since.IsZero() {
			if d := now.Sub(since); d >= time.Duration(c.TransientMaxMin)*time.Minute {
				return false, fmt.Sprintf("FSx: %s dosya sistemi %d dakikadır %s durumunda (%s)", name, int(d.Minutes()), st, fsxTransient[st])
			}
		}
		return true, fmt.Sprintf("FSx: %s dosya sistemi %s (%s), bekleniyor", name, fsxTransient[st], st)
	}
	if why != "" {
		return false, fmt.Sprintf("FSx: %s dosya sistemi %s durumunda: %s", name, st, why)
	}
	return false, fmt.Sprintf("FSx: %s dosya sistemi %s durumunda", name, st)
}

var fsxSince = &mskClock{m: map[string]mskSeen{}}

func (fsxChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c FSxConfig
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
	if !fsxIDRe.MatchString(c.FileSystem) || !awsRegionRe.MatchString(c.Region) {
		return res(false, "FSx dosya sistemi kimliği geçersiz")
	}
	ep := c.APIURL
	if ep == "" {
		ep = "https://fsx." + c.Region + ".amazonaws.com"
	}
	body, _ := json.Marshal(map[string][]string{"FileSystemIds": {c.FileSystem}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", "AWSSimbaAPIService_v20180301.DescribeFileSystems")
	awsSignV4(req, body, c.Region, "fsx", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	notFound := fmt.Sprintf("FSx: %s dosya sistemi %s bölgesinde bulunamadı", c.FileSystem, c.Region)
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("FSx yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		switch typ := sfnErrType(resp, b); typ {
		case "FileSystemNotFound", "ResourceNotFoundException":
			return res(false, notFound)
		case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "IncompleteSignatureException", "ExpiredTokenException", "InvalidClientTokenId", "MissingAuthenticationToken":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case "AccessDeniedException":
			return res(false, "AWS erişim reddi: kimlikte fsx:DescribeFileSystems izni olmalı")
		case "ThrottlingException", "RequestLimitExceeded", "LimitExceededException":
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt FSx API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		FileSystems *[]fsxFileSystem `json:"FileSystems"`
	}
	if json.Unmarshal(b, &out) != nil || out.FileSystems == nil {
		return res(false, fmt.Sprintf("Yanıt FSx API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var fs *fsxFileSystem
	for i := range *out.FileSystems {
		if (*out.FileSystems)[i].FileSystemId == c.FileSystem {
			fs = &(*out.FileSystems)[i]
			break
		}
	}
	if fs == nil {
		return res(false, notFound)
	}
	if strings.TrimSpace(fs.Lifecycle) == "" {
		return res(false, fmt.Sprintf("Yanıt FSx API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	now := time.Now()
	st := strings.TrimSpace(fs.Lifecycle)
	since := fsxSince.mark(c.Region+"/"+c.FileSystem, st, fsxTransient[st] != "", now)
	return res(fsxVerdict(*fs, c, since, now))
}
