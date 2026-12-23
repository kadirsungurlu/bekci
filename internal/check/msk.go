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
	"sync"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS MSK (Managed Streaming for Apache Kafka) küme durumu izleyicisi. Küme
// DescribeClusterV2 (GET /api/v2/clusters/{arn}, AWS imza sürümü 4, hizmet
// kafka) ile okunur; hem sağlanan (PROVISIONED) hem sunucusuz (SERVERLESS)
// kümelerde çalışır. ACTIVE başarılıdır; FAILED ve DELETING düşürür (ileti
// stateInfo kodu ve iletisini verir). CREATING, UPDATING, MAINTENANCE,
// HEALING ve REBOOTING_BROKER geçicidir, beklenir ve iletide yazılır;
// transient_max_min verilirse (dakika) küme bu süreden uzun geçici durumda
// kalınca düşürür. Bulunamayan küme düşürür. Küme: ARN
// (arn:aws:kafka:<bölge>:<hesap>:cluster/<ad>/<kimlik>) ya da içinde ARN olan
// konsol adresi. Yalnız okunur (kafka:DescribeClusterV2 izni yeter);
// yönlendirme izlenmez.

var mskARNRe = regexp.MustCompile(`arn:aws[a-z-]*:kafka:([a-z]{2}(?:-[a-z]+)+-[0-9]{1,2}):[0-9]{12}:cluster/([A-Za-z0-9-]{1,64})/[A-Za-z0-9-]{8,80}`)

type MSKConfig struct {
	Cluster         string `json:"cluster"` // ARN
	AccessKey       string `json:"access_key"`
	SecretKey       string `json:"secret_key"`
	SessionToken    string `json:"session_token,omitempty"`
	TransientMaxMin int    `json:"transient_max_min,omitempty"`
	APIURL          string `json:"api_url,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type mskChecker struct{}

func init() { Register("aws_msk", mskChecker{}) }

// mskARN düz ARN'yi ya da konsol adresinin (kodlanmış) içindeki ARN'yi verir.
func mskARN(s string) (arn, region, name string, ok bool) {
	s = strings.TrimSpace(s)
	if d, err := url.QueryUnescape(s); err == nil && strings.Contains(s, "console.aws.amazon.com") {
		s = d
	}
	m := mskARNRe.FindStringSubmatchIndex(s)
	if m == nil {
		return "", "", "", false
	}
	full := s[m[0]:m[1]]
	// Düz giriş başka metin içermemeli; konsol adresinde ARN'den sonra / gelebilir.
	if !strings.Contains(s, "console.aws.amazon.com") && full != s {
		return "", "", "", false
	}
	return full, s[m[2]:m[3]], s[m[4]:m[5]], true
}

func (mskChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c MSKConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.Cluster) == "" {
		return nil, invalid("MSK küme ARN'si gerekli")
	}
	arn, _, _, ok := mskARN(c.Cluster)
	if !ok {
		return nil, invalid("MSK küme ARN'si ya da konsol adresinden alınamadı (ör. arn:aws:kafka:eu-central-1:123456789012:cluster/ad/…)")
	}
	c.Cluster = arn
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
			return nil, invalid("MSK uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (mskChecker) Target(raw json.RawMessage) string {
	var c MSKConfig
	json.Unmarshal(raw, &c)
	if _, _, name, ok := mskARN(c.Cluster); ok {
		return "MSK " + name
	}
	return "MSK " + c.Cluster
}

type mskCluster struct {
	ClusterName string `json:"clusterName"`
	ClusterType string `json:"clusterType"`
	State       string `json:"state"`
	StateInfo   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"stateInfo"`
	CurrentVersion string `json:"currentVersion"`
}

// mskTransient geçici (beklenen) küme durumları.
var mskTransient = map[string]string{
	"CREATING":         "oluşturuluyor",
	"UPDATING":         "güncelleniyor",
	"MAINTENANCE":      "bakımda",
	"HEALING":          "kendini onarıyor",
	"REBOOTING_BROKER": "aracı yeniden başlatılıyor",
}

func mskStateDetail(k mskCluster) string {
	if k.StateInfo == nil {
		return ""
	}
	var p []string
	if s := strings.TrimSpace(k.StateInfo.Code); s != "" {
		p = append(p, s)
	}
	if s := firstLine(k.StateInfo.Message); s != "" {
		p = append(p, s)
	}
	return strings.Join(p, ": ")
}

// mskVerdict küme durumunu değerlendirir (saf). since: geçici durumun ilk
// görüldüğü an (sıfırsa süre denetlenmez).
func mskVerdict(k mskCluster, c MSKConfig, since, now time.Time) (bool, string) {
	name := k.ClusterName
	if name == "" {
		_, _, name, _ = mskARN(c.Cluster)
	}
	st := strings.ToUpper(strings.TrimSpace(k.State))
	detail := mskStateDetail(k)
	switch {
	case st == "ACTIVE":
		if k.CurrentVersion != "" {
			return true, fmt.Sprintf("MSK: %s kümesi etkin (sürüm %s)", name, k.CurrentVersion)
		}
		return true, fmt.Sprintf("MSK: %s kümesi etkin", name)
	case mskTransient[st] != "":
		if c.TransientMaxMin > 0 && !since.IsZero() {
			if d := now.Sub(since); d >= time.Duration(c.TransientMaxMin)*time.Minute {
				return false, fmt.Sprintf("MSK: %s kümesi %d dakikadır %s durumunda (%s)", name, int(d.Minutes()), st, mskTransient[st])
			}
		}
		return true, fmt.Sprintf("MSK: %s kümesi %s (%s), bekleniyor", name, mskTransient[st], st)
	case detail != "":
		return false, fmt.Sprintf("MSK: %s kümesi %s durumunda (%s)", name, st, detail)
	}
	return false, fmt.Sprintf("MSK: %s kümesi %s durumunda", name, st)
}

// mskClock küme başına geçici durumun ilk görüldüğü anı bellekte tutar
// (panel yeniden başlayınca süre sıfırdan sayılır).
type mskClock struct {
	mu sync.Mutex
	m  map[string]mskSeen
}

type mskSeen struct {
	state string
	at    time.Time
}

// mark geçici durumda ilk görülme anını verir; geçici değilse kaydı siler.
func (k *mskClock) mark(key, state string, transient bool, now time.Time) time.Time {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !transient {
		delete(k.m, key)
		return time.Time{}
	}
	if s, ok := k.m[key]; ok && s.state == state {
		return s.at
	}
	if len(k.m) > 10000 {
		k.m = map[string]mskSeen{}
	}
	k.m[key] = mskSeen{state, now}
	return now
}

var mskSince = &mskClock{m: map[string]mskSeen{}}

func (mskChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c MSKConfig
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
	arn, region, _, ok := mskARN(c.Cluster)
	if !ok {
		return res(false, "MSK küme ARN'si geçersiz")
	}
	ep := c.APIURL
	if ep == "" {
		ep = "https://kafka." + region + ".amazonaws.com"
	}
	// ARN tek yol parçası: / ve : kodlanır (AWS SDK'ları gibi).
	u, err := url.Parse(ep + "/api/v2/clusters/" + strings.ReplaceAll(url.PathEscape(arn), ":", "%3A"))
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	awsSignV4(req, nil, region, "kafka", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("MSK yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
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
			return res(false, "MSK kümesi bulunamadı: ARN'yi ve bölgeyi denetleyin")
		case typ == "UnrecognizedClientException", typ == "InvalidSignatureException", typ == "SignatureDoesNotMatch", typ == "IncompleteSignatureException",
			typ == "ExpiredTokenException", typ == "InvalidClientTokenId", typ == "UnauthorizedException" || (typ == "" && resp.StatusCode == http.StatusUnauthorized):
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case typ == "AccessDeniedException", typ == "ForbiddenException", typ == "" && resp.StatusCode == http.StatusForbidden:
			return res(false, "AWS erişim reddi: kimlikte kafka:DescribeClusterV2 izni olmalı")
		case typ == "TooManyRequestsException", typ == "ThrottlingException", resp.StatusCode == http.StatusTooManyRequests:
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt MSK API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		ClusterInfo *mskCluster `json:"clusterInfo"`
	}
	if json.Unmarshal(b, &out) != nil || out.ClusterInfo == nil || out.ClusterInfo.State == "" {
		return res(false, fmt.Sprintf("Yanıt MSK API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	now := time.Now()
	st := strings.ToUpper(out.ClusterInfo.State)
	since := mskSince.mark(arn, st, mskTransient[st] != "", now)
	return res(mskVerdict(*out.ClusterInfo, c, since, now))
}
