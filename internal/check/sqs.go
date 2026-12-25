package check

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS SQS kuyruk derinliği izleyicisi. Sorgu API'si
// (GET https://sqs.{bölge}.amazonaws.com/{hesap}/{kuyruk}/?Action=GetQueueAttributes
// &Version=2012-11-05) AWS imza sürümü 4 ile (hizmet sqs) imzalanır; yanıt
// XML. ApproximateNumberOfMessages (bekleyen), ...NotVisible (işlenen) ve
// ...Delayed (gecikmeli) okunur. Bekleyen ileti max_messages'ı ya da işlenen
// ileti max_in_flight'ı aşarsa düşürür; dead_letter açıkken (ölü mektup
// kuyruğu) tek bir bekleyen ileti bile düşürür. Kuyruk yoksa düşürür.
// Kuyruk: adres (https://sqs.<bölge>.amazonaws.com/<hesap>/<ad>), ARN
// (arn:aws:sqs:<bölge>:<hesap>:<ad>) ya da konsol adresi (…/sqs/v3/home
// ?region=x#/queues/<kodlanmış adres>). Yalnız okunur (sqs:GetQueueAttributes
// izni yeter); yönlendirme izlenmez.

var (
	sqsNameRe    = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}(\.fifo)?$`)
	sqsAccountRe = regexp.MustCompile(`^[0-9]{12}$`)
	sqsHostRe    = regexp.MustCompile(`^sqs\.([a-z]{2}(-[a-z]+)+-[0-9]{1,2})\.amazonaws\.com(\.cn)?$`)
	sqsLegacyRe  = regexp.MustCompile(`^([a-z]{2}(-[a-z]+)+-[0-9]{1,2})\.queue\.amazonaws\.com(\.cn)?$`)
)

const sqsMaxLimit = 1_000_000_000

type SQSConfig struct {
	Queue        string `json:"queue"` // <hesap>/<ad>
	Region       string `json:"region"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	MaxMessages  int    `json:"max_messages,omitempty"`
	MaxInFlight  int    `json:"max_in_flight,omitempty"`
	DeadLetter   bool   `json:"dead_letter"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type sqsChecker struct{}

func init() { Register("aws_sqs", sqsChecker{}) }

// sqsFromRef kuyruk adresinden, ARN'den ya da konsol adresinden hesap,
// kuyruk adı ve bölgeyi ayıklar.
func sqsFromRef(s string) (account, name, region string, ok bool) {
	if strings.HasPrefix(s, "arn:") {
		p := strings.Split(s, ":")
		if len(p) != 6 || p[2] != "sqs" {
			return "", "", "", false
		}
		return p[4], p[5], p[3], true
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", "", "", false
	}
	host := strings.ToLower(u.Hostname())
	if m := amplifyConsoleRe.FindStringSubmatch(host); m != nil {
		// Konsol: #/queues/<kodlanmış kuyruk adresi>
		f := u.EscapedFragment()
		i := strings.Index(f, "/queues/")
		if i < 0 {
			return "", "", "", false
		}
		f = f[i+len("/queues/"):]
		if j := strings.IndexAny(f, "/?#"); j >= 0 {
			f = f[:j]
		}
		inner, err := url.QueryUnescape(f)
		if err != nil || !strings.Contains(inner, "://") {
			return "", "", "", false
		}
		return sqsFromRef(inner)
	}
	if m := sqsHostRe.FindStringSubmatch(host); m != nil {
		region = m[1]
	} else if m := sqsLegacyRe.FindStringSubmatch(host); m != nil {
		region = m[1]
	}
	p := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(p) != 2 {
		return "", "", "", false
	}
	return p[0], p[1], region, true
}

func sqsEndpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://sqs." + region + ".amazonaws.com.cn"
	}
	return "https://sqs." + region + ".amazonaws.com"
}

func (sqsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c SQSConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	q := strings.TrimSpace(c.Queue)
	if q == "" {
		return nil, invalid("SQS kuyruk adresi gerekli")
	}
	var acct, name string
	if strings.HasPrefix(q, "arn:") || strings.Contains(q, "://") {
		a, n, r, ok := sqsFromRef(q)
		if !ok {
			return nil, invalid("SQS kuyruğu adres, ARN ya da konsol adresinden alınamadı")
		}
		acct, name = a, n
		if strings.TrimSpace(c.Region) == "" {
			c.Region = r
		}
	} else {
		p := strings.Split(strings.Trim(q, "/"), "/")
		if len(p) != 2 {
			return nil, invalid("SQS kuyruğu adres, ARN ya da konsol adresinden alınamadı")
		}
		acct, name = p[0], p[1]
	}
	if !sqsAccountRe.MatchString(acct) {
		return nil, invalid("AWS hesap numarası geçersiz (12 rakam)")
	}
	if !sqsNameRe.MatchString(name) {
		return nil, invalid("SQS kuyruk adı geçersiz (1-80 harf, rakam, tire ya da alt çizgi; FIFO için .fifo)")
	}
	c.Queue = acct + "/" + name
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
	if c.MaxMessages < 0 || c.MaxMessages > sqsMaxLimit || c.MaxInFlight < 0 || c.MaxInFlight > sqsMaxLimit {
		return nil, invalid("SQS ileti sınırı 0 ile %d arasında olmalı", sqsMaxLimit)
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("SQS uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func sqsName(c SQSConfig) string {
	if i := strings.IndexByte(c.Queue, '/'); i >= 0 {
		return c.Queue[i+1:]
	}
	return c.Queue
}

func (sqsChecker) Target(raw json.RawMessage) string {
	var c SQSConfig
	json.Unmarshal(raw, &c)
	return sqsName(c) + " (" + c.Region + ")"
}

type sqsCounts struct {
	Visible, InFlight, Delayed int64
}

// sqsVerdict kuyruk sayılarını değerlendirir (saf).
func sqsVerdict(n sqsCounts, c SQSConfig) (bool, string) {
	name := sqsName(c)
	switch {
	case c.DeadLetter && n.Visible > 0:
		return false, fmt.Sprintf("SQS: ölü mektup kuyruğu %s içinde %d ileti var", name, n.Visible)
	case c.MaxMessages > 0 && n.Visible > int64(c.MaxMessages):
		return false, fmt.Sprintf("SQS: %s kuyruğunda %d ileti bekliyor (sınır %d)", name, n.Visible, c.MaxMessages)
	case c.MaxInFlight > 0 && n.InFlight > int64(c.MaxInFlight):
		return false, fmt.Sprintf("SQS: %s kuyruğunda %d ileti işleniyor (sınır %d)", name, n.InFlight, c.MaxInFlight)
	}
	return true, fmt.Sprintf("SQS: %s kuyruğunda %d ileti bekliyor, %d işleniyor, %d gecikmeli", name, n.Visible, n.InFlight, n.Delayed)
}

func (sqsChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c SQSConfig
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
		ep = sqsEndpoint(c.Region)
	}
	q := url.Values{}
	q.Set("Action", "GetQueueAttributes")
	q.Set("Version", "2012-11-05")
	q.Set("AttributeName.1", "ApproximateNumberOfMessages")
	q.Set("AttributeName.2", "ApproximateNumberOfMessagesNotVisible")
	q.Set("AttributeName.3", "ApproximateNumberOfMessagesDelayed")
	// Query API isteği POST form gövdesiyle gider (SDK'ların yolu); GET + sorgu dizesini
	// her uyumlu uç kabul etmiyor (moto 5.2.7: 404).
	body := []byte(q.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/"+c.Queue, bytes.NewReader(body))
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
	awsSignV4(req, body, c.Region, "sqs", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("SQS yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Code string `xml:"Error>Code"`
		}
		xml.Unmarshal(b, &e)
		typ := e.Code
		switch {
		case typ == "InvalidClientTokenId", typ == "SignatureDoesNotMatch", typ == "IncompleteSignature", typ == "InvalidSecurity",
			typ == "ExpiredToken", typ == "RequestExpired", typ == "MissingAuthenticationToken", typ == "UnrecognizedClientException":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case typ == "AccessDenied", typ == "AccessDeniedException", typ == "" && resp.StatusCode == http.StatusForbidden:
			return res(false, "AWS erişim reddi: kimlikte sqs:GetQueueAttributes izni olmalı")
		case typ == "Throttling", typ == "RequestThrottled", resp.StatusCode == http.StatusTooManyRequests:
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		case typ == "AWS.SimpleQueueService.NonExistentQueue", typ == "QueueDoesNotExist":
			return res(false, fmt.Sprintf("SQS: %s kuyruğu %s bölgesinde bulunamadı", sqsName(c), c.Region))
		}
		return res(false, fmt.Sprintf("Yanıt SQS API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		XMLName xml.Name `xml:"GetQueueAttributesResponse"`
		Attrs   []struct {
			Name  string `xml:"Name"`
			Value string `xml:"Value"`
		} `xml:"GetQueueAttributesResult>Attribute"`
	}
	if xml.Unmarshal(b, &out) != nil {
		return res(false, fmt.Sprintf("Yanıt SQS API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var n sqsCounts
	seen := false
	for _, a := range out.Attrs {
		v, err := strconv.ParseInt(strings.TrimSpace(a.Value), 10, 64)
		if err != nil {
			continue
		}
		switch a.Name {
		case "ApproximateNumberOfMessages":
			n.Visible, seen = v, true
		case "ApproximateNumberOfMessagesNotVisible":
			n.InFlight = v
		case "ApproximateNumberOfMessagesDelayed":
			n.Delayed = v
		}
	}
	if !seen {
		return res(false, fmt.Sprintf("Yanıt SQS API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	return res(sqsVerdict(n, c))
}
