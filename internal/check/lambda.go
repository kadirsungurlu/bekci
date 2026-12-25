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

// AWS Lambda işlev durumu izleyicisi.
// GET https://lambda.{bölge}.amazonaws.com/2015-03-31/functions/{ad}/configuration
// (AWS imza sürümü 4, hizmet lambda) ile işlevin yapılandırması okunur.
// State Failed ya da LastUpdateStatus Failed ise çalışmıyor (AWS nedeni
// iletide); State Inactive ise çalışmıyor (inactive_ok ile yalnız bilgi);
// Pending ve LastUpdateStatus InProgress beklenir. Yalnız okunur
// (lambda:GetFunctionConfiguration izni yeter); yönlendirme izlenmez.

var (
	lambdaNameRe      = regexp.MustCompile(`^[A-Za-z0-9_-]{1,140}$`)
	lambdaQualifierRe = regexp.MustCompile(`^(\$LATEST|[A-Za-z0-9_-]{1,128})$`)
)

type LambdaConfig struct {
	Region       string `json:"region"`
	Function     string `json:"function"`
	Qualifier    string `json:"qualifier,omitempty"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	InactiveOK   bool   `json:"inactive_ok"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type lambdaChecker struct{}

func init() { Register("aws_lambda", lambdaChecker{}) }

// lambdaFromRef işlev ARN'sinden (arn:aws:lambda:{bölge}:{hesap}:function:{ad}[:{nitelik}])
// ya da konsol adresinden (…/lambda/home?region=x#/functions/{ad}?tab=code)
// ad, nitelik ve bölgeyi ayıklar.
func lambdaFromRef(s string) (name, qualifier, region string, ok bool) {
	if strings.HasPrefix(s, "arn:") {
		p := strings.Split(s, ":")
		if (len(p) != 7 && len(p) != 8) || p[2] != "lambda" || p[5] != "function" || !lambdaNameRe.MatchString(p[6]) {
			return "", "", "", false
		}
		if len(p) == 8 {
			if !lambdaQualifierRe.MatchString(p[7]) {
				return "", "", "", false
			}
			qualifier = p[7]
		}
		return p[6], qualifier, p[3], true
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", "", "", false
	}
	frag := u.Fragment
	if i := strings.IndexByte(frag, '?'); i >= 0 {
		frag = frag[:i]
	}
	p := strings.Split(strings.Trim(frag, "/"), "/")
	if len(p) < 2 || p[0] != "functions" {
		return "", "", "", false
	}
	n, _ := url.PathUnescape(p[1])
	if !lambdaNameRe.MatchString(n) {
		return "", "", "", false
	}
	if len(p) >= 4 && (p[2] == "versions" || p[2] == "aliases") && lambdaQualifierRe.MatchString(p[3]) {
		qualifier = p[3]
	}
	region = u.Query().Get("region")
	if region == "" {
		if h := strings.SplitN(u.Hostname(), ".", 2); len(h) == 2 && strings.HasPrefix(h[1], "console.aws.amazon.com") && awsRegionRe.MatchString(h[0]) {
			region = h[0]
		}
	}
	return n, qualifier, region, true
}

func lambdaEndpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://lambda." + region + ".amazonaws.com.cn"
	}
	return "https://lambda." + region + ".amazonaws.com"
}

func (lambdaChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c LambdaConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Function = strings.TrimSpace(c.Function)
	if strings.HasPrefix(c.Function, "arn:") || strings.Contains(c.Function, "://") {
		if n, q, r, ok := lambdaFromRef(c.Function); ok {
			c.Function = n
			if strings.TrimSpace(c.Qualifier) == "" {
				c.Qualifier = q
			}
			if strings.TrimSpace(c.Region) == "" {
				c.Region = r
			}
		}
	}
	c.Region = strings.ToLower(strings.TrimSpace(c.Region))
	if !awsRegionRe.MatchString(c.Region) {
		return nil, invalid("AWS bölgesi geçersiz (ör. eu-central-1)")
	}
	if !lambdaNameRe.MatchString(c.Function) {
		return nil, invalid("Lambda işlev adı geçersiz")
	}
	c.Qualifier = strings.TrimSpace(c.Qualifier)
	if c.Qualifier != "" && !lambdaQualifierRe.MatchString(c.Qualifier) {
		return nil, invalid("Lambda sürümü ya da takma adı geçersiz")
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
			return nil, invalid("Lambda uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (lambdaChecker) Target(raw json.RawMessage) string {
	var c LambdaConfig
	json.Unmarshal(raw, &c)
	n := c.Function
	if c.Qualifier != "" {
		n += ":" + c.Qualifier
	}
	return n + " (" + c.Region + ")"
}

type lambdaFunction struct {
	FunctionName               string `json:"FunctionName"`
	Runtime                    string `json:"Runtime"`
	Version                    string `json:"Version"`
	State                      string `json:"State"`
	StateReason                string `json:"StateReason"`
	StateReasonCode            string `json:"StateReasonCode"`
	LastUpdateStatus           string `json:"LastUpdateStatus"`
	LastUpdateStatusReason     string `json:"LastUpdateStatusReason"`
	LastUpdateStatusReasonCode string `json:"LastUpdateStatusReasonCode"`
	PackageType                string `json:"PackageType"`
}

// lambdaWhy "kod: neden" biçiminde kısa açıklama döndürür.
func lambdaWhy(code, reason string) string {
	reason = cpFirstLine(reason)
	switch {
	case code != "" && reason != "":
		return code + ": " + reason
	case reason != "":
		return reason
	}
	return code
}

// lambdaVerdict işlevi değerlendirir (saf).
func lambdaVerdict(f lambdaFunction, c LambdaConfig) (bool, string) {
	name := c.Function
	if c.Qualifier != "" {
		name += ":" + c.Qualifier
	}
	switch strings.ToLower(f.State) {
	case "failed":
		if why := lambdaWhy(f.StateReasonCode, f.StateReason); why != "" {
			return false, fmt.Sprintf("Lambda: %s işlevi hatalı durumda (Failed): %s", name, why)
		}
		return false, fmt.Sprintf("Lambda: %s işlevi hatalı durumda (Failed)", name)
	}
	if strings.EqualFold(f.LastUpdateStatus, "Failed") {
		if why := lambdaWhy(f.LastUpdateStatusReasonCode, f.LastUpdateStatusReason); why != "" {
			return false, fmt.Sprintf("Lambda: %s son güncellemesi başarısız: %s", name, why)
		}
		return false, fmt.Sprintf("Lambda: %s son güncellemesi başarısız", name)
	}
	switch strings.ToLower(f.State) {
	case "inactive":
		if c.InactiveOK {
			return true, fmt.Sprintf("Lambda: %s işlevi boşta (Inactive), ilk çağrıda yeniden etkinleşir", name)
		}
		return false, fmt.Sprintf("Lambda: %s işlevi etkin değil (Inactive)", name)
	case "pending":
		return true, fmt.Sprintf("Lambda: %s işlevi hazırlanıyor (Pending)", name)
	}
	if strings.EqualFold(f.LastUpdateStatus, "InProgress") {
		return true, fmt.Sprintf("Lambda: %s güncelleniyor", name)
	}
	rt := f.Runtime
	if rt == "" {
		rt = f.PackageType
	}
	if rt == "" {
		return true, fmt.Sprintf("Lambda: %s işlevi etkin", name)
	}
	return true, fmt.Sprintf("Lambda: %s işlevi etkin (%s)", name, rt)
}

func (lambdaChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c LambdaConfig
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
		ep = lambdaEndpoint(c.Region)
	}
	s := ep + "/2015-03-31/functions/" + url.PathEscape(c.Function) + "/configuration"
	if c.Qualifier != "" {
		s += "?Qualifier=" + url.QueryEscape(c.Qualifier)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s, nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	awsSignV4(req, nil, c.Region, "lambda", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("Lambda yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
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
		if i := strings.IndexByte(typ, ':'); i >= 0 {
			typ = typ[:i]
		}
		if i := strings.LastIndex(typ, "#"); i >= 0 {
			typ = typ[i+1:]
		}
		switch {
		case typ == "ResourceNotFoundException" || (typ == "" && resp.StatusCode == http.StatusNotFound):
			fn := c.Function
			if c.Qualifier != "" {
				fn += ":" + c.Qualifier
			}
			return res(false, fmt.Sprintf("Lambda: %s işlevi %s bölgesinde bulunamadı", fn, c.Region))
		case typ == "UnrecognizedClientException", typ == "InvalidSignatureException", typ == "SignatureDoesNotMatch", typ == "IncompleteSignatureException",
			typ == "ExpiredTokenException", typ == "InvalidClientTokenId":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case typ == "AccessDeniedException" || (typ == "" && resp.StatusCode == http.StatusForbidden):
			return res(false, "AWS erişim reddi: kimlikte lambda:GetFunctionConfiguration izni olmalı")
		case typ == "TooManyRequestsException", typ == "ThrottlingException", resp.StatusCode == http.StatusTooManyRequests:
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt Lambda API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var f lambdaFunction
	if json.Unmarshal(b, &f) != nil || f.FunctionName == "" {
		return res(false, fmt.Sprintf("Yanıt Lambda API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	up, m := lambdaVerdict(f, c)
	return res(up, m)
}
