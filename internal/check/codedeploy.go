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
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS CodeDeploy dağıtım sonucu izleyicisi.
// POST https://codedeploy.{bölge}.amazonaws.com/ (JSON 1.1, AWS imza sürümü 4):
// X-Amz-Target CodeDeploy_20141006.ListDeployments (uygulama + dağıtım grubu,
// yalnız biten durumlar) ile dağıtım kimlikleri, sonra BatchGetDeployments ile
// ilk 25 dağıtım okunur ve oluşturma zamanına göre yeniden eskiye dizilir.
// Biten en yeni dağıtım değerlendirilir: Succeeded başarılı; Failed çalışmıyor
// (errorInformation kodu + iletisi); Stopped varsayılan çalışmıyor, stopped_ok
// açıksa geçilir. Süren dağıtımlar (Created/Queued/InProgress/Baking/Ready)
// beklenmez. max_age_h > 0 ise son dağıtım o kadar saatten eskiyse bayat.
// Yalnız okunur (codedeploy:ListDeployments + codedeploy:BatchGetDeployments
// izni yeter); yönlendirme izlenmez.

var cdNameRe = regexp.MustCompile(`^[A-Za-z0-9._+=,@-]{1,100}$`)

type CodeDeployConfig struct {
	Region       string `json:"region"`
	Application  string `json:"application"`
	Group        string `json:"group"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	StoppedOK    bool   `json:"stopped_ok"`
	MaxAgeH      int    `json:"max_age_h"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type codeDeployChecker struct{}

func init() { Register("aws_codedeploy", codeDeployChecker{}) }

// cdFromURL konsol adresinden
// (…/codesuite/codedeploy/applications/{uyg}/deployment-groups/{grup}?region=x)
// uygulama, grup ve bölgeyi ayıklar. Grup yoksa boş döner.
func cdFromURL(s string) (app, group, region string, ok bool) {
	u, err := url.Parse(s)
	if err != nil {
		return "", "", "", false
	}
	p := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i := 0; i+1 < len(p); i++ {
		if p[i] != "applications" {
			continue
		}
		a, _ := url.PathUnescape(p[i+1])
		if !cdNameRe.MatchString(a) {
			return "", "", "", false
		}
		app = a
		if i+3 < len(p) && p[i+2] == "deployment-groups" {
			if g, _ := url.PathUnescape(p[i+3]); cdNameRe.MatchString(g) {
				group = g
			}
		}
		region = u.Query().Get("region")
		if region == "" {
			if h := strings.SplitN(u.Hostname(), ".", 2); len(h) == 2 && strings.HasPrefix(h[1], "console.aws.amazon.com") && awsRegionRe.MatchString(h[0]) {
				region = h[0]
			}
		}
		return app, group, region, true
	}
	return "", "", "", false
}

func cdEndpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://codedeploy." + region + ".amazonaws.com.cn"
	}
	return "https://codedeploy." + region + ".amazonaws.com"
}

func (codeDeployChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CodeDeployConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Application = strings.TrimSpace(c.Application)
	c.Group = strings.TrimSpace(c.Group)
	if strings.Contains(c.Application, "://") {
		if a, g, r, ok := cdFromURL(c.Application); ok {
			c.Application = a
			if c.Group == "" {
				c.Group = g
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
	if !cdNameRe.MatchString(c.Application) {
		return nil, invalid("CodeDeploy uygulama adı geçersiz")
	}
	if !cdNameRe.MatchString(c.Group) {
		return nil, invalid("CodeDeploy dağıtım grubu adı geçersiz")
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
			return nil, invalid("CodeDeploy uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (codeDeployChecker) Target(raw json.RawMessage) string {
	var c CodeDeployConfig
	json.Unmarshal(raw, &c)
	return c.Application + "/" + c.Group + " (" + c.Region + ")"
}

type cdDeployment struct {
	ID           string  `json:"deploymentId"`
	Status       string  `json:"status"`
	CreateTime   awsTime `json:"createTime"`
	CompleteTime awsTime `json:"completeTime"`
	Description  string  `json:"description"`
	ErrorInfo    *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"errorInformation"`
}

// cdWhy hata kodu + ilk satırı ("HEALTH_CONSTRAINTS: ...") döndürür.
func cdWhy(d cdDeployment) string {
	if d.ErrorInfo == nil {
		return ""
	}
	msg := cpFirstLine(d.ErrorInfo.Message)
	switch {
	case d.ErrorInfo.Code != "" && msg != "":
		return d.ErrorInfo.Code + ": " + msg
	case d.ErrorInfo.Code != "":
		return d.ErrorInfo.Code
	}
	return msg
}

// codeDeployVerdict dağıtımları değerlendirir (saf; yeni önce).
func codeDeployVerdict(ds []cdDeployment, c CodeDeployConfig, now time.Time) (bool, string) {
	name := c.Application + "/" + c.Group
	for _, d := range ds {
		st := strings.ToLower(d.Status)
		if st != "succeeded" && st != "failed" && !(st == "stopped" && !c.StoppedOK) {
			continue // süren ya da kabul edilen durdurma
		}
		t := d.CompleteTime.T
		if t.IsZero() {
			t = d.CreateTime.T
		}
		var age time.Duration
		if !t.IsZero() {
			if age = now.Sub(t); age < 0 {
				age = 0
			}
		}
		id := d.ID
		why := cdWhy(d)
		switch st {
		case "failed":
			if why == "" {
				return false, fmt.Sprintf("CodeDeploy: %s dağıtım %s başarısız, %s önce", name, id, ghAgo(age))
			}
			return false, fmt.Sprintf("CodeDeploy: %s dağıtım %s başarısız, %s önce: %s", name, id, ghAgo(age), why)
		case "stopped":
			if why == "" {
				return false, fmt.Sprintf("CodeDeploy: %s dağıtım %s durduruldu, %s önce", name, id, ghAgo(age))
			}
			return false, fmt.Sprintf("CodeDeploy: %s dağıtım %s durduruldu, %s önce: %s", name, id, ghAgo(age), why)
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("CodeDeploy: %s son dağıtım %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("CodeDeploy: %s dağıtım %s başarılı, %s önce", name, id, ghAgo(age))
	}
	return false, fmt.Sprintf("CodeDeploy: %s için biten dağıtım yok", name)
}

func (codeDeployChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CodeDeployConfig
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
		ep = cdEndpoint(c.Region)
	}
	notAPI := fmt.Sprintf("Yanıt CodeDeploy API'si gibi görünmüyor (HTTP %d)", 200)
	call := func(action string, in any, out any) string {
		body, _ := json.Marshal(in)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
		if err != nil {
			return describeErr(ctx, err)
		}
		req.Header.Set("Content-Type", "application/x-amz-json-1.1")
		req.Header.Set("X-Amz-Target", "CodeDeploy_20141006."+action)
		awsSignV4(req, body, c.Region, "codedeploy", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
		resp, err := client.Do(req)
		if err != nil {
			return describeErr(ctx, err)
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return fmt.Sprintf("CodeDeploy yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode)
		}
		if resp.StatusCode != http.StatusOK {
			var e struct {
				Type string `json:"__type"`
			}
			json.Unmarshal(b, &e)
			typ := e.Type
			if i := strings.LastIndex(typ, "#"); i >= 0 {
				typ = typ[i+1:]
			}
			switch typ {
			case "ApplicationDoesNotExistException":
				return fmt.Sprintf("CodeDeploy: %s uygulaması %s bölgesinde bulunamadı", c.Application, c.Region)
			case "DeploymentGroupDoesNotExistException":
				return fmt.Sprintf("CodeDeploy: %s dağıtım grubu %s uygulamasında bulunamadı", c.Group, c.Application)
			case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "ExpiredTokenException", "InvalidClientTokenId":
				return fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ)
			case "AccessDeniedException":
				return "AWS erişim reddi: kimlikte codedeploy:ListDeployments ve codedeploy:BatchGetDeployments izni olmalı"
			case "ThrottlingException":
				return "AWS istek sınırı aşıldı (ThrottlingException): denetim aralığını artırın"
			}
			return fmt.Sprintf("Yanıt CodeDeploy API'si gibi görünmüyor (HTTP %d)", resp.StatusCode)
		}
		if json.Unmarshal(b, out) != nil {
			return notAPI
		}
		return ""
	}
	var list struct {
		IDs *[]string `json:"deployments"`
	}
	in := map[string]any{
		"applicationName":     c.Application,
		"deploymentGroupName": c.Group,
		"includeOnlyStatuses": []string{"Succeeded", "Failed", "Stopped"},
	}
	if m := call("ListDeployments", in, &list); m != "" {
		return res(false, m)
	}
	if list.IDs == nil {
		return res(false, notAPI)
	}
	ids := *list.IDs
	if len(ids) == 0 {
		up, m := codeDeployVerdict(nil, c, time.Now())
		return res(up, m)
	}
	if len(ids) > 25 {
		ids = ids[:25]
	}
	var got struct {
		Infos *[]cdDeployment `json:"deploymentsInfo"`
	}
	if m := call("BatchGetDeployments", map[string]any{"deploymentIds": ids}, &got); m != "" {
		return res(false, m)
	}
	if got.Infos == nil {
		return res(false, notAPI)
	}
	ds := *got.Infos
	sort.SliceStable(ds, func(i, j int) bool { return ds[i].CreateTime.T.After(ds[j].CreateTime.T) })
	up, m := codeDeployVerdict(ds, c, time.Now())
	return res(up, m)
}
