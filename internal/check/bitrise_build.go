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

// Bitrise derleme sonucu izleyicisi. GET {api}/v0.1/apps/{uygulama}/builds?
// limit=30[&branch=][&workflow=] (Authorization: <kişisel erişim belirteci>)
// ile son derlemeler okunur (yeni önce). Biten ilk derleme değerlendirilir:
// status 2 (failed) çalışmıyor; 3/4 (aborted) aborted_down açıkken hata,
// kapalıyken geçilir; 0 (süren) beklenmez. Çekme isteği derlemeleri
// (pull_request_id > 0) sayılmaz. max_age_h > 0 ise son derleme o kadar
// saatten eskiyse bayat. Belirteç zorunlu. Yalnız okunur; yönlendirme
// izlenmez.

const bitriseAPIDefault = "https://api.bitrise.io"

var bitriseSlugRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

type BitriseBuildConfig struct {
	APIURL      string `json:"api_url"`
	App         string `json:"app"`
	Workflow    string `json:"workflow,omitempty"`
	Branch      string `json:"branch,omitempty"`
	Token       string `json:"token"`
	MaxAgeH     int    `json:"max_age_h"`
	AbortedDown bool   `json:"aborted_down"`
	IgnoreTLS   bool   `json:"ignore_tls"`
}

type bitriseBuildChecker struct{}

func init() { Register("bitrise_build", bitriseBuildChecker{}) }

func (bitriseBuildChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c BitriseBuildConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	c.APIURL = strings.TrimRight(strings.TrimSuffix(c.APIURL, "/v0.1"), "/")
	if c.APIURL == "" {
		c.APIURL = bitriseAPIDefault
	}
	u, err := url.Parse(c.APIURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Bitrise API adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	a := strings.TrimSpace(c.App)
	// https://app.bitrise.io/app/<uygulama>[/...] yapıştırılırsa kısa ad
	// adresten alınır.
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
		return nil, invalid("Bitrise uygulama kısa adı gerekli")
	}
	if !bitriseSlugRe.MatchString(c.App) {
		return nil, invalid("Bitrise uygulama kısa adı geçersiz")
	}
	c.Workflow = strings.TrimSpace(c.Workflow)
	if len(c.Workflow) > 200 || strings.ContainsAny(c.Workflow, " \r\n\t") {
		return nil, invalid("Bitrise iş akışı adı geçersiz")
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
		return nil, invalid("Bitrise erişim belirteci gerekli")
	}
	if len(c.Token) > 500 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Bitrise erişim belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (bitriseBuildChecker) Target(raw json.RawMessage) string {
	var c BitriseBuildConfig
	json.Unmarshal(raw, &c)
	if c.Workflow != "" {
		return c.App + "/" + c.Workflow
	}
	return c.App
}

type bitriseBuild struct {
	BuildNumber   int64      `json:"build_number"`
	Status        int        `json:"status"`
	StatusText    string     `json:"status_text"`
	Branch        string     `json:"branch"`
	Workflow      string     `json:"triggered_workflow"`
	CommitMessage string     `json:"commit_message"`
	AbortReason   string     `json:"abort_reason"`
	FinishedAt    *time.Time `json:"finished_at"`
	PullRequestID int64      `json:"pull_request_id"`
}

// bitriseBuildVerdict derlemeleri değerlendirir (saf; yeni önce).
func bitriseBuildVerdict(bs []bitriseBuild, c BitriseBuildConfig, now time.Time) (bool, string) {
	name := c.App
	if c.Workflow != "" {
		name += "/" + c.Workflow
	}
	if c.Branch != "" {
		name += " (" + c.Branch + ")"
	}
	for _, b := range bs {
		if b.PullRequestID > 0 {
			continue
		}
		if c.Branch != "" && b.Branch != c.Branch {
			continue
		}
		if c.Workflow != "" && b.Workflow != c.Workflow {
			continue
		}
		var st, detail string
		bad := false
		switch b.Status {
		case 1:
			st = "success"
		case 2:
			st, bad, detail = "failed", true, b.CommitMessage
		case 3, 4:
			if !c.AbortedDown {
				continue
			}
			st, bad, detail = "aborted", true, b.AbortReason
		default: // 0 süren ya da bilinmeyen
			continue
		}
		var age time.Duration
		if b.FinishedAt != nil && !b.FinishedAt.IsZero() {
			if age = now.Sub(*b.FinishedAt); age < 0 {
				age = 0
			}
		}
		if bad {
			msg := strings.TrimSpace(strings.SplitN(detail, "\n", 2)[0])
			if len([]rune(msg)) > 100 {
				msg = string([]rune(msg)[:100]) + "..."
			}
			if msg == "" {
				return false, fmt.Sprintf("Bitrise: %s #%d başarısız: %s, %s önce", name, b.BuildNumber, st, ghAgo(age))
			}
			return false, fmt.Sprintf("Bitrise: %s #%d başarısız: %s, %s önce: %s", name, b.BuildNumber, st, ghAgo(age), msg)
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Bitrise: %s #%d son derleme %s önce, en fazla %d sa olmalı", name, b.BuildNumber, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Bitrise: %s #%d sonuç %s, %s önce", name, b.BuildNumber, st, ghAgo(age))
	}
	return false, fmt.Sprintf("Bitrise: %s için biten derleme yok", name)
}

func (bitriseBuildChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c BitriseBuildConfig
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
	q := url.Values{"limit": {"30"}}
	if c.Branch != "" {
		q.Set("branch", c.Branch)
	}
	if c.Workflow != "" {
		q.Set("workflow", c.Workflow)
	}
	u := c.APIURL + "/v0.1/apps/" + url.PathEscape(c.App) + "/builds?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", c.Token)
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return res(false, "Bitrise erişim belirteci reddedildi (HTTP 401)")
	case resp.StatusCode == http.StatusForbidden:
		return res(false, "Bitrise erişim reddi (HTTP 403): belirtecin bu uygulamaya erişimi olmalı")
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "Bitrise: uygulama bulunamadı (uygulama kısa adını denetleyin)")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Bitrise yönlendirme döndürdü (HTTP %d): API adresini denetleyin", resp.StatusCode))
	case resp.StatusCode != http.StatusOK:
		return res(false, fmt.Sprintf("Yanıt Bitrise API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		Data *[]bitriseBuild `json:"data"`
	}
	if json.Unmarshal(b, &out) != nil || out.Data == nil {
		return res(false, fmt.Sprintf("Yanıt Bitrise API'si gibi görünmüyor (HTTP %d)", 200))
	}
	up, m := bitriseBuildVerdict(*out.Data, c, time.Now())
	return res(up, m)
}
