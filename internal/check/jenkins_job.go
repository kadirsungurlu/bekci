package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Jenkins iş (job) sonucu izleyicisi. GET
// /job/<klasör>/job/<iş>/api/json?tree=builds[...]{0,20} ile son derlemeler
// okunur (yeni önce). Süren derlemeler ve NOT_BUILT geçilir; aborted_down
// kapalıyken ABORTED da geçilir. İlk anlamlı derlemenin sonucu
// değerlendirilir: FAILURE (unstable_down açıksa UNSTABLE, aborted_down
// açıksa ABORTED) çalışmıyor sayılır. max_age_h > 0 ise son derleme o kadar
// saatten eskiyse bayat sayılır. Kimlik isteğe bağlı kullanıcı adı + API
// belirteci (Basic). Yalnız okunur; yönlendirme izlenmez.

type JenkinsJobConfig struct {
	URL          string `json:"url"`
	Job          string `json:"job"` // klasor/alt/is ya da çok dallı iş için proje/dal
	Username     string `json:"username,omitempty"`
	Token        string `json:"token,omitempty"`
	MaxAgeH      int    `json:"max_age_h"`
	UnstableDown bool   `json:"unstable_down"`
	AbortedDown  bool   `json:"aborted_down"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type jenkinsJobChecker struct{}

func init() { Register("jenkins_job", jenkinsJobChecker{}) }

func (jenkinsJobChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c JenkinsJobConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Jenkins adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Jenkins adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Jenkins adresinde sorgu ya da kimlik olmamalı")
	}
	c.Job = jenkinsJobPath(c.Job)
	if c.Job == "" || len(c.Job) > 500 {
		return nil, invalid("Jenkins iş adı gerekli")
	}
	for _, p := range strings.Split(c.Job, "/") {
		if p == "" || p == "." || p == ".." || strings.ContainsAny(p, "\t\r\n?#\\") {
			return nil, invalid("Jenkins iş adı geçersiz")
		}
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 300 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Jenkins API belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

// jenkinsJobPath kullanıcının yazdığı yolu "a/b/c" biçimine indirir;
// tarayıcıdan kopyalanan "job/a/job/b" biçimi de kabul edilir.
func jenkinsJobPath(s string) string {
	s = strings.Trim(strings.TrimSpace(s), "/")
	if s == "" {
		return ""
	}
	parts := strings.Split(s, "/")
	for i, p := range parts {
		if d, err := url.PathUnescape(p); err == nil {
			parts[i] = d
		}
	}
	s = strings.Join(parts, "/")
	if len(parts) >= 2 && parts[0] == "job" {
		var out []string
		for i := 0; i < len(parts); i++ {
			if parts[i] == "job" && i+1 < len(parts) {
				i++
				out = append(out, parts[i])
				continue
			}
			return s
		}
		return strings.Join(out, "/")
	}
	return s
}

func (jenkinsJobChecker) Target(raw json.RawMessage) string {
	var c JenkinsJobConfig
	json.Unmarshal(raw, &c)
	h := c.URL
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		h = u.Host
	}
	return h + "/" + c.Job
}

type jenkinsBuild struct {
	Number    int     `json:"number"`
	Result    *string `json:"result"`
	Building  bool    `json:"building"`
	Timestamp int64   `json:"timestamp"` // ms, başlangıç
	Duration  int64   `json:"duration"`  // ms
}

// jenkinsJobVerdict derlemeleri değerlendirir (saf; yeni önce).
func jenkinsJobVerdict(bs []jenkinsBuild, c JenkinsJobConfig, now time.Time) (bool, string) {
	name := c.Job
	for _, b := range bs {
		if b.Building || b.Result == nil {
			continue
		}
		res := strings.ToUpper(*b.Result)
		bad := false
		switch res {
		case "SUCCESS":
		case "FAILURE":
			bad = true
		case "UNSTABLE":
			bad = c.UnstableDown
		case "ABORTED":
			if !c.AbortedDown {
				continue
			}
			bad = true
		default: // NOT_BUILT ve bilinmeyenler
			continue
		}
		end := time.UnixMilli(b.Timestamp + b.Duration)
		age := now.Sub(end)
		if age < 0 {
			age = 0
		}
		if bad {
			return false, fmt.Sprintf("Jenkins: %s #%d başarısız: %s, %s önce", name, b.Number, res, ghAgo(age))
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Jenkins: %s #%d son derleme %s önce, en fazla %d sa olmalı", name, b.Number, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Jenkins: %s #%d sonuç %s, %s önce", name, b.Number, res, ghAgo(age))
	}
	return false, fmt.Sprintf("Jenkins: %s için biten derleme yok", name)
}

func (jenkinsJobChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c JenkinsJobConfig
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
	var p strings.Builder
	for _, s := range strings.Split(c.Job, "/") {
		p.WriteString("/job/" + url.PathEscape(s))
	}
	u := c.URL + p.String() + "/api/json?tree=" + url.QueryEscape("builds[number,result,building,timestamp,duration]{0,20}")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	if c.Username != "" {
		req.SetBasicAuth(c.Username, c.Token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return res(false, fmt.Sprintf("Jenkins yetki reddi (HTTP %d): kullanıcı adı ve API belirtecini denetleyin", resp.StatusCode))
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "Jenkins: iş bulunamadı veya kullanıcının görme izni yok")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Jenkins yönlendirme döndürdü (HTTP %d): adresi ya da oturum açma ayarını denetleyin", resp.StatusCode))
	}
	var v struct {
		Builds *[]jenkinsBuild `json:"builds"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &v) != nil || v.Builds == nil {
		return res(false, fmt.Sprintf("Yanıt Jenkins API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	up, msg := jenkinsJobVerdict(*v.Builds, c, time.Now())
	return res(up, msg)
}
