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

// AWS CloudFormation yığın durumu izleyicisi. Sorgu API'si
// (GET https://cloudformation.{bölge}.amazonaws.com/?Action=DescribeStacks
// &Version=2010-05-15&StackName=…) AWS imza sürümü 4 ile (hizmet
// cloudformation) imzalanır; yanıt XML. *_FAILED durumları ve ROLLBACK_COMPLETE
// (oluşturma başarısız, geri alındı) çalışmıyor; UPDATE_ROLLBACK_COMPLETE (son
// güncelleme başarısız, önceki hale dönüldü) rollback_down açıkken düşer;
// süren işlemler (*_IN_PROGRESS) beklenir. drift_down açıkken DRIFTED (elle
// değiştirilmiş kaynak) da düşer. Yığın: ad, ARN ya da konsol adresi
// (…/cloudformation/home?region=x#/stacks/stackinfo?stackId=arn…); ARN'den ve
// adresten bölge de alınır. Yalnız okunur (cloudformation:DescribeStacks izni
// yeter); yönlendirme izlenmez.

var (
	cfnNameRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]{0,127}$`)
	cfnArnRe  = regexp.MustCompile(`^arn:aws[a-z-]*:cloudformation:([a-z]{2}(?:-[a-z]+)+-[0-9]{1,2}):[0-9]{12}:stack/([A-Za-z][A-Za-z0-9-]{0,127})/[0-9a-f-]{36}$`)
)

type CloudFormationConfig struct {
	Stack        string `json:"stack"`
	Region       string `json:"region"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	RollbackDown bool   `json:"rollback_down"`
	DriftDown    bool   `json:"drift_down"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type cloudFormationChecker struct{}

func init() { Register("aws_cloudformation", cloudFormationChecker{}) }

// cfnFromURL konsol adresinden yığın ARN'sini (ya da adını) ve bölgeyi
// ayıklar. Gezinme bilgisi parçada (#/stacks/stackinfo?stackId=…).
func cfnFromURL(s string) (stack, region string, ok bool) {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", "", false
	}
	if m := amplifyConsoleRe.FindStringSubmatch(strings.ToLower(u.Hostname())); m != nil {
		region = m[1]
	}
	q := u.Query()
	if r := q.Get("region"); r != "" {
		region = r
	}
	if i := strings.IndexByte(u.Fragment, '?'); i >= 0 {
		if fq, err := url.ParseQuery(u.Fragment[i+1:]); err == nil {
			for k, v := range fq {
				q[k] = v
			}
		}
	}
	for _, k := range []string{"stackId", "stackName"} {
		if v := strings.TrimSpace(q.Get(k)); v != "" {
			return v, region, true
		}
	}
	return "", "", false
}

func cfnEndpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://cloudformation." + region + ".amazonaws.com.cn"
	}
	return "https://cloudformation." + region + ".amazonaws.com"
}

const cfnStackMsg = "CloudFormation yığını ad (ör. web-prod), ARN ya da konsol adresi olmalı"

func (cloudFormationChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CloudFormationConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Stack = strings.TrimSpace(c.Stack)
	if strings.Contains(c.Stack, "://") {
		st, r, ok := cfnFromURL(c.Stack)
		if !ok {
			return nil, invalid(cfnStackMsg)
		}
		c.Stack = st
		if strings.TrimSpace(c.Region) == "" {
			c.Region = r
		}
	}
	if m := cfnArnRe.FindStringSubmatch(c.Stack); m != nil {
		if strings.TrimSpace(c.Region) == "" {
			c.Region = m[1]
		}
	} else if !cfnNameRe.MatchString(c.Stack) {
		return nil, invalid(cfnStackMsg)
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
			return nil, invalid("CloudFormation uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (cloudFormationChecker) Target(raw json.RawMessage) string {
	var c CloudFormationConfig
	json.Unmarshal(raw, &c)
	name := c.Stack
	if m := cfnArnRe.FindStringSubmatch(name); m != nil {
		name = m[2]
	}
	return name + " (" + c.Region + ")"
}

type cfnStack struct {
	StackName         string `xml:"StackName"`
	StackStatus       string `xml:"StackStatus"`
	StackStatusReason string `xml:"StackStatusReason"`
	Drift             string `xml:"DriftInformation>StackDriftStatus"`
}

// cfnReason durum nedenini iletiye uygun kısaltır.
func cfnReason(s string) string {
	s = strings.TrimSpace(strings.SplitN(s, "\n", 2)[0])
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200]) + "…"
	}
	return s
}

// cfnWhy neden varsa ": neden" ekler; çeviri için iki kalıp da tabloda.
func cfnWhy(format, name, st, why string) string {
	if why == "" {
		return fmt.Sprintf(format, name, st)
	}
	return fmt.Sprintf(format+": %s", name, st, why)
}

// cloudFormationVerdict yığın bilgisini değerlendirir (saf).
func cloudFormationVerdict(stacks []cfnStack, c CloudFormationConfig) (bool, string) {
	if len(stacks) == 0 {
		return false, fmt.Sprintf("CloudFormation: %s yığını %s bölgesinde bulunamadı", c.Stack, c.Region)
	}
	s := stacks[0]
	name := s.StackName
	if name == "" {
		name = c.Stack
	}
	st := s.StackStatus
	why := cfnReason(s.StackStatusReason)
	drifted := s.Drift == "DRIFTED"
	switch {
	case st == "DELETE_COMPLETE":
		return false, fmt.Sprintf("CloudFormation: %s yığını silinmiş", name)
	case strings.HasSuffix(st, "_FAILED"):
		return false, cfnWhy("CloudFormation: %s başarısız (%s)", name, st, why)
	case st == "ROLLBACK_COMPLETE" || st == "IMPORT_ROLLBACK_COMPLETE":
		return false, cfnWhy("CloudFormation: %s oluşturulamadı, geri alındı (%s)", name, st, why)
	case st == "UPDATE_ROLLBACK_COMPLETE" && c.RollbackDown:
		return false, cfnWhy("CloudFormation: %s son güncellemesi başarısız, geri alındı (%s)", name, st, why)
	case st == "UPDATE_ROLLBACK_COMPLETE":
		return true, fmt.Sprintf("CloudFormation: %s son güncellemesi geri alındı, uyarı sayılıyor (%s)", name, st)
	case strings.HasSuffix(st, "_IN_PROGRESS"):
		return true, fmt.Sprintf("CloudFormation: %s işlem sürüyor (%s)", name, st)
	case drifted && c.DriftDown:
		return false, fmt.Sprintf("CloudFormation: %s kaynakları şablondan sapmış (DRIFTED), durum %s", name, st)
	}
	if drifted {
		return true, fmt.Sprintf("CloudFormation: %s sağlıklı (%s), kaynaklar şablondan sapmış (DRIFTED)", name, st)
	}
	return true, fmt.Sprintf("CloudFormation: %s sağlıklı (%s)", name, st)
}

func (cloudFormationChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CloudFormationConfig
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
		ep = cfnEndpoint(c.Region)
	}
	q := url.Values{}
	q.Set("Action", "DescribeStacks")
	q.Set("Version", "2010-05-15")
	q.Set("StackName", c.Stack)
	// url.Values.Encode boşluğu + yapar; SigV4 %20 ister.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep+"/?"+strings.ReplaceAll(q.Encode(), "+", "%20"), nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	awsSignV4(req, nil, c.Region, "cloudformation", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("CloudFormation yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Code string `xml:"Error>Code"`
			Msg  string `xml:"Error>Message"`
		}
		xml.Unmarshal(b, &e)
		typ := e.Code
		switch {
		case typ == "ValidationError" && strings.Contains(e.Msg, "does not exist"):
			return res(cloudFormationVerdict(nil, c))
		case typ == "InvalidClientTokenId", typ == "SignatureDoesNotMatch", typ == "IncompleteSignature", typ == "ExpiredToken",
			typ == "UnrecognizedClientException", typ == "InvalidSignatureException", typ == "ExpiredTokenException":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case typ == "AccessDenied", typ == "AccessDeniedException", typ == "UnauthorizedOperation", typ == "InsufficientPrivilegesException",
			typ == "" && resp.StatusCode == http.StatusForbidden:
			return res(false, "AWS erişim reddi: kimlikte cloudformation:DescribeStacks izni olmalı")
		case typ == "Throttling", typ == "ThrottlingException", typ == "RequestLimitExceeded", resp.StatusCode == http.StatusTooManyRequests:
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt CloudFormation API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		XMLName xml.Name `xml:"DescribeStacksResponse"`
		Result  *struct {
			Stacks []cfnStack `xml:"Stacks>member"`
		} `xml:"DescribeStacksResult"`
	}
	if xml.Unmarshal(b, &out) != nil || out.Result == nil {
		return res(false, fmt.Sprintf("Yanıt CloudFormation API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	up, m := cloudFormationVerdict(out.Result.Stacks, c)
	return res(up, m)
}
