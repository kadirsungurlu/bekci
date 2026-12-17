package kanal

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

// snsEndpoint bölgenin SNS adresi; testte değiştirilir.
var snsEndpoint = func(region string) string {
	host := "sns." + region + ".amazonaws.com"
	if strings.HasPrefix(region, "cn-") {
		host += ".cn"
	}
	return "https://" + host + "/"
}

var snsNow = time.Now

var (
	snsARNRe    = regexp.MustCompile(`^arn:aws[a-z-]*:sns:([a-z0-9-]+):[0-9]{12}:[A-Za-z0-9_.-]{1,256}$`)
	snsRegionRe = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-[0-9]$`)
)

func init() { Register("sns", sns{}) }

type snsConfig struct {
	TopicARN     string `json:"topic_arn"`
	Region       string `json:"region"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
}

type sns struct{}

func (sns) Secrets() []string { return []string{"secret_key", "session_token"} }

func (sns) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c snsConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.TopicARN = strings.TrimSpace(c.TopicARN)
	c.Region = strings.TrimSpace(c.Region)
	c.AccessKey = strings.TrimSpace(c.AccessKey)
	c.SecretKey = strings.TrimSpace(c.SecretKey)
	c.SessionToken = strings.TrimSpace(c.SessionToken)
	if err := required("Konu ARN", c.TopicARN); err != nil {
		return nil, err
	}
	m := snsARNRe.FindStringSubmatch(c.TopicARN)
	if m == nil {
		return nil, invalid("Konu ARN geçersiz (arn:aws:sns:<bölge>:<hesap>:<konu>)")
	}
	if c.Region == "" {
		c.Region = m[1]
	}
	if !snsRegionRe.MatchString(c.Region) {
		return nil, invalid("Bölge geçersiz (ör. eu-central-1)")
	}
	if err := required("Erişim anahtarı", c.AccessKey); err != nil {
		return nil, err
	}
	if err := required("Gizli anahtar", c.SecretKey); err != nil {
		return nil, err
	}
	if strings.ContainsAny(c.AccessKey+c.SecretKey+c.SessionToken, " \r\n") {
		return nil, invalid("Anahtar geçersiz")
	}
	return encode(c), nil
}

// snsSubject SNS konu satırı kuralı: en çok 100 karakter, yalnız yazdırılabilir
// ASCII, satır sonu yok (e-posta aboneleri için kullanılır).
func snsSubject(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 0x20 && r < 0x7f:
			b.WriteRune(r)
		default:
			if tr := asciiFold(r); tr != 0 {
				b.WriteRune(tr)
			}
		}
		if b.Len() >= 100 {
			break
		}
	}
	out := strings.TrimSpace(b.String())
	if len(out) > 100 {
		out = out[:100]
	}
	return out
}

func asciiFold(r rune) rune {
	switch r {
	case 'ç':
		return 'c'
	case 'Ç':
		return 'C'
	case 'ğ':
		return 'g'
	case 'Ğ':
		return 'G'
	case 'ı':
		return 'i'
	case 'İ':
		return 'I'
	case 'ö':
		return 'o'
	case 'Ö':
		return 'O'
	case 'ş':
		return 's'
	case 'Ş':
		return 'S'
	case 'ü':
		return 'u'
	case 'Ü':
		return 'U'
	case '\t', '\n', '\r':
		return ' '
	}
	return 0
}

func (sns) Send(ctx context.Context, raw json.RawMessage, ev Event) error {
	var c snsConfig
	json.Unmarshal(raw, &c)
	msg := ev.Text()
	if u := ev.DetailURL(); u != "" {
		msg += "\n\n" + u
	}
	form := url.Values{}
	form.Set("Action", "Publish")
	form.Set("Version", "2010-03-31")
	form.Set("TopicArn", c.TopicARN)
	form.Set("Message", msg)
	if s := snsSubject(ev.Title()); s != "" {
		form.Set("Subject", s)
	}
	body := form.Encode()
	endpoint := snsEndpoint(c.Region)
	u, err := url.Parse(endpoint)
	if err != nil {
		return err
	}
	amzDate := snsNow().UTC().Format("20060102T150405Z")
	h := map[string]string{
		"content-type": "application/x-www-form-urlencoded; charset=utf-8",
		"host":         u.Host,
		"x-amz-date":   amzDate,
	}
	if c.SessionToken != "" {
		h["x-amz-security-token"] = c.SessionToken
	}
	auth := sigV4(http.MethodPost, u.Host, "/", "", h, []byte(body), c.Region, "sns", c.AccessKey, c.SecretKey, amzDate)
	headers := map[string]string{
		"Content-Type":  h["content-type"],
		"X-Amz-Date":    amzDate,
		"Authorization": auth,
	}
	if c.SessionToken != "" {
		headers["X-Amz-Security-Token"] = c.SessionToken
	}
	return doRequest(ctx, http.MethodPost, endpoint, strings.NewReader(body), headers)
}

// sigV4 AWS Signature Version 4 Authorization başlığını üretir. headers küçük
// harfli ad -> değer; hepsi imzalanır (host dahil olmalı). query zaten kanonik
// (sıralı, kodlanmış) olmalıdır.
func sigV4(method, host, path, query string, headers map[string]string, payload []byte, region, service, akid, secret, amzDate string) string {
	names := make([]string, 0, len(headers))
	for k := range headers {
		names = append(names, k)
	}
	sort.Strings(names)
	var ch strings.Builder
	for _, k := range names {
		ch.WriteString(k + ":" + strings.TrimSpace(headers[k]) + "\n")
	}
	signed := strings.Join(names, ";")
	ph := sha256.Sum256(payload)
	canon := method + "\n" + path + "\n" + query + "\n" + ch.String() + "\n" + signed + "\n" + hex.EncodeToString(ph[:])
	day := amzDate[:8]
	scope := day + "/" + region + "/" + service + "/aws4_request"
	ch2 := sha256.Sum256([]byte(canon))
	sts := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + hex.EncodeToString(ch2[:])
	mac := func(k []byte, s string) []byte {
		m := hmac.New(sha256.New, k)
		m.Write([]byte(s))
		return m.Sum(nil)
	}
	k := mac(mac(mac(mac([]byte("AWS4"+secret), day), region), service), "aws4_request")
	sig := hex.EncodeToString(mac(k, sts))
	return "AWS4-HMAC-SHA256 Credential=" + akid + "/" + scope + ", SignedHeaders=" + signed + ", Signature=" + sig
}
