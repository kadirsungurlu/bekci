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
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS Amplify Hosting iş sonucu izleyicisi. REST API
// (GET https://amplify.{bölge}.amazonaws.com/apps/{appId}/branches/{dal}/jobs?maxResults=20)
// AWS imza sürümü 4 ile (hizmet amplify) imzalanır; dalın son 20 işi
// başlama zamanına göre yeni önce sıralanır. Süren iş (CREATED, PENDING,
// PROVISIONING, RUNNING, CANCELLING) beklenmez; CANCELLED cancelled_down
// kapalıyken geçilir. Biten ilk iş: SUCCEED başarılı, FAILED çalışmıyor
// (iletide commit iletisinin ilk satırı). max_age_h > 0 ise en yeni biten iş
// o kadar saatten eskiyse bayat. Uygulama: appId ya da Amplify konsol adresi
// (…/amplify/apps/{appId}/branches/{dal}/… ya da eski #/{appId}/{dal});
// adresten bölge ve dal da alınır. Yalnız okunur (amplify:ListJobs izni
// yeter); yönlendirme izlenmez.

var (
	amplifyAppRe     = regexp.MustCompile(`^d[a-z0-9]{1,20}$`)
	amplifyConsoleRe = regexp.MustCompile(`^([a-z]{2}(-[a-z]+)+-[0-9]{1,2})\.console\.aws\.amazon\.com$`)
)

type AmplifyJobConfig struct {
	App           string `json:"app"`
	Branch        string `json:"branch"`
	Region        string `json:"region"`
	AccessKey     string `json:"access_key"`
	SecretKey     string `json:"secret_key"`
	SessionToken  string `json:"session_token,omitempty"`
	CancelledDown bool   `json:"cancelled_down"`
	MaxAgeH       int    `json:"max_age_h"`
	APIURL        string `json:"api_url,omitempty"`
	IgnoreTLS     bool   `json:"ignore_tls"`
}

type amplifyJobChecker struct{}

func init() { Register("amplify_job", amplifyJobChecker{}) }

// amplifyFromURL konsol adresinden uygulama kimliğini, dalı ve bölgeyi ayıklar.
func amplifyFromURL(s string) (app, branch, region string, ok bool) {
	u, err := url.Parse(s)
	if err != nil {
		return "", "", "", false
	}
	if m := amplifyConsoleRe.FindStringSubmatch(strings.ToLower(u.Hostname())); m != nil {
		region = m[1]
	}
	if r := u.Query().Get("region"); r != "" {
		region = r
	}
	seg := func(p string) []string {
		var out []string
		for _, x := range strings.Split(strings.Trim(p, "/"), "/") {
			if d, err := url.PathUnescape(x); err == nil {
				out = append(out, d)
			} else {
				out = append(out, x)
			}
		}
		return out
	}
	p := seg(u.EscapedPath())
	for i := 0; i+1 < len(p); i++ {
		if p[i] == "apps" && amplifyAppRe.MatchString(p[i+1]) {
			app = p[i+1]
			if i+3 < len(p) && p[i+2] == "branches" {
				branch = p[i+3]
			}
			return app, branch, region, true
		}
	}
	// Eski konsol: /amplify/home?region=x#/{appId}/{dal}
	if f := seg(u.Fragment); len(f) > 0 && amplifyAppRe.MatchString(f[0]) {
		app = f[0]
		if len(f) > 1 {
			branch = f[1]
		}
		return app, branch, region, true
	}
	return "", "", "", false
}

func amplifyEndpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://amplify." + region + ".amazonaws.com.cn"
	}
	return "https://amplify." + region + ".amazonaws.com"
}

func (amplifyJobChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c AmplifyJobConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.App = strings.TrimSpace(c.App)
	c.Branch = strings.TrimSpace(c.Branch)
	if strings.Contains(c.App, "://") {
		a, b, r, ok := amplifyFromURL(c.App)
		if !ok {
			return nil, invalid("Amplify uygulaması appId (ör. d1a2b3c4d5e6f7) ya da Amplify konsol adresi olmalı")
		}
		c.App = a
		if c.Branch == "" {
			c.Branch = b
		}
		if strings.TrimSpace(c.Region) == "" {
			c.Region = r
		}
	}
	c.App = strings.ToLower(c.App)
	if !amplifyAppRe.MatchString(c.App) {
		return nil, invalid("Amplify uygulaması appId (ör. d1a2b3c4d5e6f7) ya da Amplify konsol adresi olmalı")
	}
	if c.Branch == "" {
		return nil, invalid("Amplify dalı gerekli")
	}
	if len(c.Branch) > 255 || strings.ContainsAny(c.Branch, " \t\r\n") {
		return nil, invalid("Amplify dal adı geçersiz")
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
			return nil, invalid("Amplify uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (amplifyJobChecker) Target(raw json.RawMessage) string {
	var c AmplifyJobConfig
	json.Unmarshal(raw, &c)
	return c.App + "/" + c.Branch + " (" + c.Region + ")"
}

type amplifyJob struct {
	JobID         string  `json:"jobId"`
	Status        string  `json:"status"`
	StartTime     awsTime `json:"startTime"`
	EndTime       awsTime `json:"endTime"`
	CommitMessage string  `json:"commitMessage"`
}

// amplifyVerdict işleri değerlendirir (saf; yeni önce).
func amplifyVerdict(js []amplifyJob, c AmplifyJobConfig, now time.Time) (bool, string) {
	name := c.App + "/" + c.Branch
	for _, j := range js {
		st := strings.ToUpper(j.Status)
		if st != "SUCCEED" && st != "FAILED" && !(st == "CANCELLED" && c.CancelledDown) {
			continue // süren ya da kapalıyken iptal
		}
		t := j.EndTime.T
		if t.IsZero() {
			t = j.StartTime.T
		}
		var age time.Duration
		if !t.IsZero() {
			if age = now.Sub(t); age < 0 {
				age = 0
			}
		}
		id := "#" + j.JobID
		msg := cpFirstLine(j.CommitMessage)
		switch st {
		case "FAILED":
			if msg == "" {
				return false, fmt.Sprintf("Amplify: %s iş %s başarısız, %s önce", name, id, ghAgo(age))
			}
			return false, fmt.Sprintf("Amplify: %s iş %s başarısız, %s önce: %s", name, id, ghAgo(age), msg)
		case "CANCELLED":
			if msg == "" {
				return false, fmt.Sprintf("Amplify: %s iş %s iptal edildi, %s önce", name, id, ghAgo(age))
			}
			return false, fmt.Sprintf("Amplify: %s iş %s iptal edildi, %s önce: %s", name, id, ghAgo(age), msg)
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Amplify: %s son iş %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Amplify: %s iş %s başarılı, %s önce", name, id, ghAgo(age))
	}
	return false, fmt.Sprintf("Amplify: %s için biten iş yok", name)
}

func (amplifyJobChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c AmplifyJobConfig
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
		ep = amplifyEndpoint(c.Region)
	}
	// Dal adındaki / tek parça kalır (%2F; url.Parse RawPath'i korur).
	u, err := url.Parse(ep + "/apps/" + url.PathEscape(c.App) + "/branches/" + url.PathEscape(c.Branch) + "/jobs?maxResults=20")
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	awsSignV4(req, nil, c.Region, "amplify", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("Amplify yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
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
			return res(false, fmt.Sprintf("Amplify: %s uygulaması ya da %s dalı %s bölgesinde bulunamadı", c.App, c.Branch, c.Region))
		case typ == "UnrecognizedClientException", typ == "InvalidSignatureException", typ == "SignatureDoesNotMatch", typ == "IncompleteSignatureException",
			typ == "ExpiredTokenException", typ == "InvalidClientTokenId", typ == "UnauthorizedException":
			return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
		case typ == "AccessDeniedException" || (typ == "" && resp.StatusCode == http.StatusForbidden):
			return res(false, "AWS erişim reddi: kimlikte amplify:ListJobs izni olmalı")
		case typ == "LimitExceededException", typ == "ThrottlingException", typ == "TooManyRequestsException", resp.StatusCode == http.StatusTooManyRequests:
			return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt Amplify API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		Jobs *[]amplifyJob `json:"jobSummaries"`
	}
	if json.Unmarshal(b, &out) != nil || out.Jobs == nil {
		return res(false, fmt.Sprintf("Yanıt Amplify API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	js := *out.Jobs
	sort.SliceStable(js, func(i, k int) bool { return js[i].StartTime.T.After(js[k].StartTime.T) })
	up, m := amplifyVerdict(js, c, time.Now())
	return res(up, m)
}
