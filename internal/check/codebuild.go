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

// AWS CodeBuild derleme sonucu izleyicisi.
// POST https://codebuild.{bölge}.amazonaws.com/ (JSON 1.1, AWS imza sürümü 4):
// önce X-Amz-Target CodeBuild_20161006.ListBuildsForProject (sortOrder
// DESCENDING) ile derleme kimlikleri, sonra BatchGetBuilds ile ilk 20 derleme
// okunur. Biten ilk derleme değerlendirilir: SUCCEEDED başarılı; FAILED, FAULT
// ve TIMED_OUT çalışmıyor (başarısız aşama + nedeni iletide); STOPPED
// stopped_down açıksa çalışmıyor, değilse geçilir; IN_PROGRESS geçilir.
// max_age_h > 0 ise son derleme o kadar saatten eskiyse bayat. Yalnız okunur
// (codebuild:ListBuildsForProject + codebuild:BatchGetBuilds izni yeter);
// yönlendirme izlenmez.

var cbProjectRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{1,254}$`)

type CodeBuildConfig struct {
	Region       string `json:"region"`
	Project      string `json:"project"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	StoppedDown  bool   `json:"stopped_down"`
	MaxAgeH      int    `json:"max_age_h"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type codeBuildChecker struct{}

func init() { Register("aws_codebuild", codeBuildChecker{}) }

// cbFromURL konsol adresinden (…/codesuite/codebuild/{hesap}/projects/{ad}/history?region=x
// ya da https://{bölge}.console.aws.amazon.com/...) proje adını ve bölgeyi ayıklar.
func cbFromURL(s string) (name, region string, ok bool) {
	u, err := url.Parse(s)
	if err != nil {
		return "", "", false
	}
	p := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i := 0; i+1 < len(p); i++ {
		if p[i] == "projects" && cbProjectRe.MatchString(p[i+1]) {
			region = u.Query().Get("region")
			if region == "" {
				if h := strings.SplitN(u.Hostname(), ".", 2); len(h) == 2 && strings.HasPrefix(h[1], "console.aws.amazon.com") && awsRegionRe.MatchString(h[0]) {
					region = h[0]
				}
			}
			return p[i+1], region, true
		}
	}
	return "", "", false
}

func cbEndpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://codebuild." + region + ".amazonaws.com.cn"
	}
	return "https://codebuild." + region + ".amazonaws.com"
}

func (codeBuildChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CodeBuildConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Project = strings.TrimSpace(c.Project)
	if strings.Contains(c.Project, "://") {
		if n, r, ok := cbFromURL(c.Project); ok {
			c.Project = n
			if strings.TrimSpace(c.Region) == "" {
				c.Region = r
			}
		}
	}
	c.Region = strings.ToLower(strings.TrimSpace(c.Region))
	if !awsRegionRe.MatchString(c.Region) {
		return nil, invalid("AWS bölgesi geçersiz (ör. eu-central-1)")
	}
	if !cbProjectRe.MatchString(c.Project) {
		return nil, invalid("CodeBuild proje adı geçersiz")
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
			return nil, invalid("CodeBuild uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (codeBuildChecker) Target(raw json.RawMessage) string {
	var c CodeBuildConfig
	json.Unmarshal(raw, &c)
	return c.Project + " (" + c.Region + ")"
}

type cbBuild struct {
	ID                    string  `json:"id"`
	BuildNumber           int64   `json:"buildNumber"`
	BuildStatus           string  `json:"buildStatus"`
	StartTime             awsTime `json:"startTime"`
	EndTime               awsTime `json:"endTime"`
	SourceVersion         string  `json:"sourceVersion"`
	ResolvedSourceVersion string  `json:"resolvedSourceVersion"`
	Phases                []struct {
		PhaseType   string `json:"phaseType"`
		PhaseStatus string `json:"phaseStatus"`
		Contexts    []struct {
			StatusCode string `json:"statusCode"`
			Message    string `json:"message"`
		} `json:"contexts"`
	} `json:"phases"`
}

// cbLabel derlemeyi kısa adlandırır: #numara ya da kimliğin ilk 8 karakteri.
func cbLabel(b cbBuild) string {
	if b.BuildNumber > 0 {
		return fmt.Sprintf("#%d", b.BuildNumber)
	}
	id := b.ID
	if i := strings.LastIndex(id, ":"); i >= 0 {
		id = id[i+1:]
	}
	return cpShortID(id)
}

// cbFailure başarısız aşamayı ve nedenini döndürür ("BUILD: COMMAND_EXECUTION_ERROR: ...").
func cbFailure(b cbBuild) string {
	for _, p := range b.Phases {
		st := strings.ToUpper(p.PhaseStatus)
		if st == "" || st == "SUCCEEDED" || st == "IN_PROGRESS" {
			continue
		}
		out := p.PhaseType
		for _, x := range p.Contexts {
			msg := cpFirstLine(x.Message)
			if x.StatusCode == "" && msg == "" {
				continue
			}
			if x.StatusCode != "" {
				out += ": " + x.StatusCode
			}
			if msg != "" {
				out += ": " + msg
			}
			break
		}
		return out
	}
	return ""
}

// codeBuildVerdict derlemeleri değerlendirir (saf; yeni önce).
func codeBuildVerdict(bs []cbBuild, c CodeBuildConfig, now time.Time) (bool, string) {
	name := c.Project
	for _, b := range bs {
		st := strings.ToUpper(b.BuildStatus)
		bad := st == "FAILED" || st == "FAULT" || st == "TIMED_OUT"
		if st != "SUCCEEDED" && !bad && !(st == "STOPPED" && c.StoppedDown) {
			continue // süren ya da durdurulan
		}
		t := b.EndTime.T
		if t.IsZero() {
			t = b.StartTime.T
		}
		var age time.Duration
		if !t.IsZero() {
			if age = now.Sub(t); age < 0 {
				age = 0
			}
		}
		id := cbLabel(b)
		if st == "STOPPED" {
			return false, fmt.Sprintf("CodeBuild: %s derleme %s durduruldu, %s önce", name, id, ghAgo(age))
		}
		if bad {
			why := cbFailure(b)
			if st == "TIMED_OUT" {
				if why == "" {
					return false, fmt.Sprintf("CodeBuild: %s derleme %s zaman aşımına uğradı, %s önce", name, id, ghAgo(age))
				}
				return false, fmt.Sprintf("CodeBuild: %s derleme %s zaman aşımına uğradı, %s önce: %s", name, id, ghAgo(age), why)
			}
			if why == "" {
				return false, fmt.Sprintf("CodeBuild: %s derleme %s başarısız, %s önce", name, id, ghAgo(age))
			}
			return false, fmt.Sprintf("CodeBuild: %s derleme %s başarısız, %s önce: %s", name, id, ghAgo(age), why)
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("CodeBuild: %s son derleme %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("CodeBuild: %s derleme %s başarılı, %s önce", name, id, ghAgo(age))
	}
	return false, fmt.Sprintf("CodeBuild: %s için biten derleme yok", name)
}

func (codeBuildChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CodeBuildConfig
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
		ep = cbEndpoint(c.Region)
	}
	// call bir JSON 1.1 eylemini çağırır; hata iletisi boş değilse sonuç odur.
	call := func(action string, in any, out any) string {
		body, _ := json.Marshal(in)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
		if err != nil {
			return describeErr(ctx, err)
		}
		req.Header.Set("Content-Type", "application/x-amz-json-1.1")
		req.Header.Set("X-Amz-Target", "CodeBuild_20161006."+action)
		awsSignV4(req, body, c.Region, "codebuild", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
		resp, err := client.Do(req)
		if err != nil {
			return describeErr(ctx, err)
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return fmt.Sprintf("CodeBuild yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode)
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
			case "ResourceNotFoundException":
				return fmt.Sprintf("CodeBuild: %s projesi %s bölgesinde bulunamadı", c.Project, c.Region)
			case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "ExpiredTokenException", "InvalidClientTokenId":
				return fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ)
			case "AccessDeniedException":
				return "AWS erişim reddi: kimlikte codebuild:ListBuildsForProject ve codebuild:BatchGetBuilds izni olmalı"
			case "ThrottlingException":
				return "AWS istek sınırı aşıldı (ThrottlingException): denetim aralığını artırın"
			}
			return fmt.Sprintf("Yanıt CodeBuild API'si gibi görünmüyor (HTTP %d)", resp.StatusCode)
		}
		if json.Unmarshal(b, out) != nil {
			return fmt.Sprintf("Yanıt CodeBuild API'si gibi görünmüyor (HTTP %d)", 200)
		}
		return ""
	}
	var list struct {
		IDs *[]string `json:"ids"`
	}
	if m := call("ListBuildsForProject", map[string]any{"projectName": c.Project, "sortOrder": "DESCENDING"}, &list); m != "" {
		return res(false, m)
	}
	if list.IDs == nil {
		return res(false, fmt.Sprintf("Yanıt CodeBuild API'si gibi görünmüyor (HTTP %d)", 200))
	}
	ids := *list.IDs
	if len(ids) == 0 {
		up, m := codeBuildVerdict(nil, c, time.Now())
		return res(up, m)
	}
	if len(ids) > 20 {
		ids = ids[:20]
	}
	var got struct {
		Builds *[]cbBuild `json:"builds"`
	}
	if m := call("BatchGetBuilds", map[string]any{"ids": ids}, &got); m != "" {
		return res(false, m)
	}
	if got.Builds == nil {
		return res(false, fmt.Sprintf("Yanıt CodeBuild API'si gibi görünmüyor (HTTP %d)", 200))
	}
	// BatchGetBuilds sırayı korumayabilir: kimlik sırasına diz.
	pos := make(map[string]int, len(ids))
	for i, id := range ids {
		pos[id] = i
	}
	bs := make([]cbBuild, len(ids))
	ok := make([]bool, len(ids))
	for _, b := range *got.Builds {
		if i, f := pos[b.ID]; f {
			bs[i], ok[i] = b, true
		}
	}
	var ordered []cbBuild
	for i := range bs {
		if ok[i] {
			ordered = append(ordered, bs[i])
		}
	}
	up, m := codeBuildVerdict(ordered, c, time.Now())
	return res(up, m)
}
