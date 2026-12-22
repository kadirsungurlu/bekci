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

// Codemagic derleme sonucu izleyicisi. GET {api}/builds?appId=[&workflowId=]
// [&branch=] (x-auth-token: <API belirteci>) ile son derlemeler okunur (yeni
// önce). Biten ilk derleme değerlendirilir: finished başarılı; failed ve
// timeout çalışmıyor; canceled canceled_down açıkken hata, kapalıyken
// geçilir; süren (queued, building, ...) ve skipped beklenmez. Çekme isteği
// derlemeleri (pullRequest dolu) sayılmaz. max_age_h > 0 ise son derleme o
// kadar saatten eskiyse bayat. Belirteç zorunlu. Yalnız okunur; yönlendirme
// izlenmez.

const codemagicAPIDefault = "https://api.codemagic.io"

var codemagicIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

type CodemagicBuildConfig struct {
	APIURL       string `json:"api_url"`
	App          string `json:"app"`
	Workflow     string `json:"workflow,omitempty"`
	Branch       string `json:"branch,omitempty"`
	Token        string `json:"token"`
	MaxAgeH      int    `json:"max_age_h"`
	CanceledDown bool   `json:"canceled_down"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type codemagicBuildChecker struct{}

func init() { Register("codemagic_build", codemagicBuildChecker{}) }

func (codemagicBuildChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CodemagicBuildConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	c.APIURL = strings.TrimRight(strings.TrimSuffix(c.APIURL, "/builds"), "/")
	if c.APIURL == "" {
		c.APIURL = codemagicAPIDefault
	}
	u, err := url.Parse(c.APIURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Codemagic API adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	a := strings.TrimSpace(c.App)
	// https://codemagic.io/app/<kimlik>[/...] yapıştırılırsa kimlik adresten
	// alınır.
	if strings.Contains(a, "://") {
		if au, err := url.Parse(a); err == nil {
			parts := strings.Split(strings.Trim(au.Path, "/"), "/")
			for i := 0; i+1 < len(parts); i++ {
				if parts[i] == "app" || parts[i] == "apps" {
					a = parts[i+1]
					break
				}
			}
		}
	}
	c.App = strings.Trim(a, "/")
	if c.App == "" {
		return nil, invalid("Codemagic uygulama kimliği gerekli")
	}
	if !codemagicIDRe.MatchString(c.App) {
		return nil, invalid("Codemagic uygulama kimliği geçersiz")
	}
	c.Workflow = strings.TrimSpace(c.Workflow)
	if len(c.Workflow) > 200 || strings.ContainsAny(c.Workflow, " \r\n\t") {
		return nil, invalid("Codemagic iş akışı kimliği geçersiz")
	}
	c.Branch = strings.TrimSpace(c.Branch)
	if len(c.Branch) > 255 || strings.ContainsAny(c.Branch, " \r\n\t") {
		return nil, invalid("Dal adı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	for _, p := range []string{"Bearer ", "token "} {
		c.Token = strings.TrimSpace(strings.TrimPrefix(c.Token, p))
	}
	if c.Token == "" {
		return nil, invalid("Codemagic API belirteci gerekli")
	}
	if len(c.Token) > 500 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Codemagic API belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (codemagicBuildChecker) Target(raw json.RawMessage) string {
	var c CodemagicBuildConfig
	json.Unmarshal(raw, &c)
	if c.Workflow != "" {
		return c.App + "/" + c.Workflow
	}
	return c.App
}

type codemagicBuild struct {
	Index          int64           `json:"index"`
	Status         string          `json:"status"`
	Branch         string          `json:"branch"`
	WorkflowID     string          `json:"workflowId"`
	FileWorkflowID string          `json:"fileWorkflowId"`
	Message        string          `json:"message"`
	FinishedAt     string          `json:"finishedAt"`
	PullRequest    json.RawMessage `json:"pullRequest"`
	Commit         *struct {
		CommitMessage string `json:"commitMessage"`
	} `json:"commit"`
}

// codemagicTime Codemagic zaman damgasını okur ("...+0000" ve RFC 3339).
func codemagicTime(s string) (time.Time, bool) {
	for _, l := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.000-0700", "2006-01-02T15:04:05-0700", "2006-01-02T15:04:05.999999"} {
		if t, err := time.Parse(l, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func codemagicIsPR(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	return s != "" && s != "null" && s != "{}" && s != "false"
}

// codemagicBuildVerdict derlemeleri değerlendirir (saf; yeni önce).
func codemagicBuildVerdict(bs []codemagicBuild, c CodemagicBuildConfig, now time.Time) (bool, string) {
	name := c.App
	if c.Workflow != "" {
		name += "/" + c.Workflow
	}
	if c.Branch != "" {
		name += " (" + c.Branch + ")"
	}
	for _, b := range bs {
		if codemagicIsPR(b.PullRequest) {
			continue
		}
		if c.Branch != "" && b.Branch != c.Branch {
			continue
		}
		if c.Workflow != "" && b.WorkflowID != c.Workflow && b.FileWorkflowID != c.Workflow {
			continue
		}
		commit := ""
		if b.Commit != nil {
			commit = b.Commit.CommitMessage
		}
		st := strings.ToLower(b.Status)
		var detail string
		bad := false
		switch st {
		case "finished":
			st = "success"
		case "failed", "timeout":
			bad, detail = true, b.Message
			if strings.TrimSpace(detail) == "" {
				detail = commit
			}
		case "canceled", "cancelled":
			if !c.CanceledDown {
				continue
			}
			st, bad, detail = "canceled", true, commit
		default: // süren, skipped ya da bilinmeyen
			continue
		}
		var age time.Duration
		if t, ok := codemagicTime(b.FinishedAt); ok {
			if age = now.Sub(t); age < 0 {
				age = 0
			}
		}
		if bad {
			msg := strings.TrimSpace(strings.SplitN(detail, "\n", 2)[0])
			if len([]rune(msg)) > 100 {
				msg = string([]rune(msg)[:100]) + "..."
			}
			if msg == "" {
				return false, fmt.Sprintf("Codemagic: %s #%d başarısız: %s, %s önce", name, b.Index, st, ghAgo(age))
			}
			return false, fmt.Sprintf("Codemagic: %s #%d başarısız: %s, %s önce: %s", name, b.Index, st, ghAgo(age), msg)
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Codemagic: %s #%d son derleme %s önce, en fazla %d sa olmalı", name, b.Index, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Codemagic: %s #%d sonuç %s, %s önce", name, b.Index, st, ghAgo(age))
	}
	return false, fmt.Sprintf("Codemagic: %s için biten derleme yok", name)
}

func (codemagicBuildChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CodemagicBuildConfig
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
	q := url.Values{"appId": {c.App}}
	if c.Workflow != "" {
		q.Set("workflowId", c.Workflow)
	}
	if c.Branch != "" {
		q.Set("branch", c.Branch)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.APIURL+"/builds?"+q.Encode(), nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-auth-token", c.Token)
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return res(false, "Codemagic API belirteci reddedildi (HTTP 401)")
	case resp.StatusCode == http.StatusForbidden:
		return res(false, "Codemagic erişim reddi (HTTP 403): belirtecin bu uygulamaya erişimi olmalı")
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "Codemagic: uygulama bulunamadı (uygulama kimliğini denetleyin)")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Codemagic yönlendirme döndürdü (HTTP %d): API adresini denetleyin", resp.StatusCode))
	case resp.StatusCode != http.StatusOK:
		return res(false, fmt.Sprintf("Yanıt Codemagic API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		Builds *[]codemagicBuild `json:"builds"`
	}
	if json.Unmarshal(b, &out) != nil || out.Builds == nil {
		return res(false, fmt.Sprintf("Yanıt Codemagic API'si gibi görünmüyor (HTTP %d)", 200))
	}
	up, m := codemagicBuildVerdict(*out.Builds, c, time.Now())
	return res(up, m)
}
