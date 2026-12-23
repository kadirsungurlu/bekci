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

// Amazon EMR küme durumu izleyicisi. Küme ElasticMapReduce.DescribeCluster
// (JSON 1.1 POST, AWS imza sürümü 4, hizmet elasticmapreduce) ile okunur.
// RUNNING ve WAITING başarılı; STARTING ve BOOTSTRAPPING beklenir
// (transient_max_min verilirse bundan uzun süren başlangıç düşürür);
// TERMINATED_WITH_ERRORS düşürür, ileti StateChangeReason kodunu ve iletisini
// verir. TERMINATING ve TERMINATED varsayılan olarak düşürür; terminated_ok
// açıkken olağan kapanış (hata kodu olmayan) başarılı sayılır. Küme: j-…
// kimliği + bölge, ARN (arn:aws:elasticmapreduce:<bölge>:<hesap>:cluster/j-…)
// ya da konsol adresi. Yalnız okunur (elasticmapreduce:DescribeCluster);
// yönlendirme izlenmez.

var (
	emrIDRe  = regexp.MustCompile(`^j-[A-Z0-9]{8,32}$`)
	emrARNRe = regexp.MustCompile(`^arn:aws[a-z-]*:elasticmapreduce:([a-z]{2}(?:-[a-z]+)+-[0-9]{1,2}):[0-9]{12}:cluster/(j-[A-Z0-9]{8,32})$`)
	emrURLRe = regexp.MustCompile(`#/[A-Za-z/]*?(j-[A-Z0-9]{8,32})(?:[/?&]|$)`)
)

type EMRConfig struct {
	Cluster         string `json:"cluster"`
	Region          string `json:"region"`
	AccessKey       string `json:"access_key"`
	SecretKey       string `json:"secret_key"`
	SessionToken    string `json:"session_token,omitempty"`
	TerminatedOK    bool   `json:"terminated_ok,omitempty"`
	TransientMaxMin int    `json:"transient_max_min,omitempty"`
	APIURL          string `json:"api_url,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type emrChecker struct{}

func init() { Register("aws_emr", emrChecker{}) }

// emrRef küme kimliğini ve (varsa) bölgeyi döndürür.
func emrRef(s string) (id, region string, ok bool) {
	switch {
	case strings.HasPrefix(s, "arn:"):
		m := emrARNRe.FindStringSubmatch(s)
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
		m := emrURLRe.FindStringSubmatch(s)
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
	if emrIDRe.MatchString(s) {
		return s, "", true
	}
	return "", "", false
}

func (emrChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c EMRConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Cluster = strings.TrimSpace(c.Cluster)
	if c.Cluster == "" {
		return nil, invalid("EMR küme kimliği gerekli")
	}
	id, region, ok := emrRef(c.Cluster)
	if !ok {
		return nil, invalid("EMR küme kimliği, ARN ya da konsol adresinden alınamadı (ör. j-2AXXXXXXGAPLF)")
	}
	c.Cluster = id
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
			return nil, invalid("EMR uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (emrChecker) Target(raw json.RawMessage) string {
	var c EMRConfig
	json.Unmarshal(raw, &c)
	return "EMR " + c.Cluster + " (" + c.Region + ")"
}

type emrCluster struct {
	Id     string `json:"Id"`
	Name   string `json:"Name"`
	Status struct {
		State             string `json:"State"`
		StateChangeReason struct {
			Code    string `json:"Code"`
			Message string `json:"Message"`
		} `json:"StateChangeReason"`
	} `json:"Status"`
}

// emrTransient beklenen başlangıç durumları.
var emrTransient = map[string]string{
	"STARTING":      "başlatılıyor",
	"BOOTSTRAPPING": "önyükleme eylemleri çalışıyor",
}

// emrUserCodes olağan (hata olmayan) kapanış nedeni kodları.
var emrUserCodes = map[string]bool{"": true, "USER_REQUEST": true, "ALL_STEPS_COMPLETED": true}

// emrWhy StateChangeReason kodunu ve iletisini tek satır, 200 karakter yapar.
func emrWhy(code, msg string) string {
	msg = smReason(msg)
	switch {
	case code != "" && msg != "":
		return code + ": " + msg
	case code != "":
		return code
	}
	return msg
}

// emrVerdict küme durumunu değerlendirir (saf). since: başlangıç durumunun
// ilk görülme anı (sıfır = bilinmiyor).
func emrVerdict(k emrCluster, c EMRConfig, since, now time.Time) (bool, string) {
	name := k.Name
	if name == "" {
		name = c.Cluster
	} else {
		name += " (" + c.Cluster + ")"
	}
	st := strings.TrimSpace(k.Status.State)
	code := strings.TrimSpace(k.Status.StateChangeReason.Code)
	why := emrWhy(code, k.Status.StateChangeReason.Message)
	switch {
	case st == "RUNNING" || st == "WAITING":
		return true, fmt.Sprintf("EMR: %s kümesi çalışıyor (%s)", name, st)
	case emrTransient[st] != "":
		if c.TransientMaxMin > 0 && !since.IsZero() {
			if d := now.Sub(since); d >= time.Duration(c.TransientMaxMin)*time.Minute {
				return false, fmt.Sprintf("EMR: %s kümesi %d dakikadır %s durumunda (%s)", name, int(d.Minutes()), st, emrTransient[st])
			}
		}
		return true, fmt.Sprintf("EMR: %s kümesi %s (%s), bekleniyor", name, emrTransient[st], st)
	case (st == "TERMINATED" || st == "TERMINATING") && c.TerminatedOK && emrUserCodes[code]:
		if why != "" {
			return true, fmt.Sprintf("EMR: %s kümesi %s durumunda (%s), kapanış hata sayılmıyor", name, st, why)
		}
		return true, fmt.Sprintf("EMR: %s kümesi %s durumunda, kapanış hata sayılmıyor", name, st)
	}
	if why != "" {
		return false, fmt.Sprintf("EMR: %s kümesi %s durumunda: %s", name, st, why)
	}
	return false, fmt.Sprintf("EMR: %s kümesi %s durumunda", name, st)
}

var emrSince = &mskClock{m: map[string]mskSeen{}}

func (emrChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c EMRConfig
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
	if !emrIDRe.MatchString(c.Cluster) || !awsRegionRe.MatchString(c.Region) {
		return res(false, "EMR küme kimliği geçersiz")
	}
	ep := c.APIURL
	if ep == "" {
		ep = "https://elasticmapreduce." + c.Region + ".amazonaws.com"
	}
	body, _ := json.Marshal(map[string]string{"ClusterId": c.Cluster})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Content-Type", "application/x-amz-json-1.1")
	req.Header.Set("X-Amz-Target", "ElasticMapReduce.DescribeCluster")
	awsSignV4(req, body, c.Region, "elasticmapreduce", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("EMR yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		switch typ := sfnErrType(resp, b); typ {
		case "InvalidRequestException", "ResourceNotFoundException":
			return res(false, fmt.Sprintf("EMR: %s kümesi %s bölgesinde bulunamadı", c.Cluster, c.Region))
		case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "IncompleteSignatureException", "ExpiredTokenException", "InvalidClientTokenId", "MissingAuthenticationToken":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case "AccessDeniedException":
			return res(false, "AWS erişim reddi: kimlikte elasticmapreduce:DescribeCluster izni olmalı")
		case "ThrottlingException", "RequestLimitExceeded", "LimitExceededException":
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt EMR API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		Cluster emrCluster `json:"Cluster"`
	}
	if json.Unmarshal(b, &out) != nil || out.Cluster.Status.State == "" {
		return res(false, fmt.Sprintf("Yanıt EMR API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	now := time.Now()
	st := strings.TrimSpace(out.Cluster.Status.State)
	since := emrSince.mark(c.Region+"/"+c.Cluster, st, emrTransient[st] != "", now)
	return res(emrVerdict(out.Cluster, c, since, now))
}
