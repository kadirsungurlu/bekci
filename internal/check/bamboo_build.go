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

// Atlassian Bamboo (Data Center / Server) derleme sonucu izleyicisi.
// GET {url}/rest/api/latest/result/{PROJ-PLAN}[/branch/{dal}]
// ?expand=results.result&max-results=25 ile planın son sonuçları okunur (yeni
// önce). Biten ilk sonuç değerlendirilir: buildState Successful başarılı,
// Failed çalışmıyor; süren (Queued, InProgress, Pending) ve sonucu Unknown
// olan (durdurulan, derlenmeyen) geçilir. max_age_h > 0 ise son derleme o
// kadar saatten eskiyse bayat. Kimlik: kullanıcı adı boşsa kişisel erişim
// belirteci (Bearer), doluysa kullanıcı adı + parola/belirteç (Basic).
// Yalnız okunur; yönlendirme izlenmez.

var bambooPlanRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,99}-[A-Z][A-Z0-9_]{0,99}$`)

type BambooBuildConfig struct {
	URL       string `json:"url"`
	Plan      string `json:"plan"`
	Branch    string `json:"branch,omitempty"`
	Username  string `json:"username,omitempty"`
	Token     string `json:"token"`
	MaxAgeH   int    `json:"max_age_h"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type bambooBuildChecker struct{}

func init() { Register("bamboo_build", bambooBuildChecker{}) }

func (bambooBuildChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c BambooBuildConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, "/rest/api/latest"), "/")
	if c.URL == "" {
		return nil, invalid("Bamboo sunucu adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Bamboo sunucu adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	p := strings.TrimSpace(c.Plan)
	// https://bamboo/browse/PROJ-PLAN[-123] yapıştırılırsa plan anahtarı
	// adresten alınır; derleme numarası atılır.
	if strings.Contains(p, "://") {
		if pu, err := url.Parse(p); err == nil {
			parts := strings.Split(strings.Trim(pu.Path, "/"), "/")
			for i := 0; i+1 < len(parts); i++ {
				if parts[i] == "browse" {
					p = parts[i+1]
					break
				}
			}
		}
	}
	p = strings.ToUpper(strings.Trim(p, "/"))
	if s := strings.Split(p, "-"); len(s) == 3 && s[2] != "" && strings.Trim(s[2], "0123456789") == "" {
		p = s[0] + "-" + s[1]
	}
	c.Plan = p
	if c.Plan == "" {
		return nil, invalid("Bamboo plan anahtarı gerekli")
	}
	if !bambooPlanRe.MatchString(c.Plan) {
		return nil, invalid("Bamboo plan anahtarı PROJE-PLAN biçiminde olmalı")
	}
	c.Branch = strings.TrimSpace(c.Branch)
	if len(c.Branch) > 255 || strings.ContainsAny(c.Branch, " ?#\r\n\t") {
		return nil, invalid("Dal adı geçersiz")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n\t") {
		return nil, invalid("Bamboo kullanıcı adı geçersiz")
	}
	c.Token = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.Token), "Bearer "))
	if c.Token == "" {
		return nil, invalid("Bamboo erişim belirteci ya da parolası gerekli")
	}
	if len(c.Token) > 500 || strings.ContainsAny(c.Token, "\r\n") || (c.Username == "" && strings.ContainsAny(c.Token, " \t")) {
		return nil, invalid("Bamboo erişim belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (bambooBuildChecker) Target(raw json.RawMessage) string {
	var c BambooBuildConfig
	json.Unmarshal(raw, &c)
	if c.Branch != "" {
		return c.Plan + " (" + c.Branch + ")"
	}
	return c.Plan
}

type bambooResult struct {
	BuildNumber        int64  `json:"buildNumber"`
	BuildState         string `json:"buildState"`
	LifeCycleState     string `json:"lifeCycleState"`
	BuildCompletedTime string `json:"buildCompletedTime"`
	BuildTestSummary   string `json:"buildTestSummary"`
}

// bambooTime Bamboo zaman damgasını okur ("...000+03:00" ve "+0300").
func bambooTime(s string) (time.Time, bool) {
	for _, l := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.000-0700", "2006-01-02T15:04:05-0700"} {
		if t, err := time.Parse(l, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// bambooBuildVerdict sonuçları değerlendirir (saf; yeni önce).
func bambooBuildVerdict(rs []bambooResult, c BambooBuildConfig, now time.Time) (bool, string) {
	name := c.Plan
	if c.Branch != "" {
		name += " (" + c.Branch + ")"
	}
	for _, r := range rs {
		if !strings.EqualFold(r.LifeCycleState, "Finished") {
			continue
		}
		st := strings.ToLower(r.BuildState)
		if st != "successful" && st != "failed" {
			continue // durdurulan ya da sonucu bilinmeyen
		}
		var age time.Duration
		if t, ok := bambooTime(r.BuildCompletedTime); ok {
			if age = now.Sub(t); age < 0 {
				age = 0
			}
		}
		if st == "failed" {
			msg := strings.TrimSpace(strings.SplitN(r.BuildTestSummary, "\n", 2)[0])
			if len([]rune(msg)) > 100 {
				msg = string([]rune(msg)[:100]) + "..."
			}
			if msg == "" || strings.EqualFold(msg, "No tests found") {
				return false, fmt.Sprintf("Bamboo: %s #%d başarısız, %s önce", name, r.BuildNumber, ghAgo(age))
			}
			return false, fmt.Sprintf("Bamboo: %s #%d başarısız, %s önce: %s", name, r.BuildNumber, ghAgo(age), msg)
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Bamboo: %s #%d son derleme %s önce, en fazla %d sa olmalı", name, r.BuildNumber, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Bamboo: %s #%d başarılı, %s önce", name, r.BuildNumber, ghAgo(age))
	}
	return false, fmt.Sprintf("Bamboo: %s için biten derleme yok", name)
}

func (bambooBuildChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c BambooBuildConfig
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
	path := c.URL + "/rest/api/latest/result/" + url.PathEscape(c.Plan)
	if c.Branch != "" {
		path += "/branch/" + url.PathEscape(c.Branch)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, path+"?expand=results.result&max-results=25", nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	if c.Username != "" {
		req.SetBasicAuth(c.Username, c.Token)
	} else {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return res(false, "Bamboo kimlik bilgisi reddedildi (HTTP 401)")
	case resp.StatusCode == http.StatusForbidden:
		return res(false, "Bamboo erişim reddi (HTTP 403): kullanıcının plana görüntüleme izni olmalı")
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "Bamboo: plan ya da dal bulunamadı (plan anahtarını ve dal adını denetleyin)")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Bamboo yönlendirme döndürdü (HTTP %d): sunucu adresini denetleyin", resp.StatusCode))
	case resp.StatusCode != http.StatusOK:
		return res(false, fmt.Sprintf("Yanıt Bamboo API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		Results *struct {
			Result []bambooResult `json:"result"`
		} `json:"results"`
	}
	if json.Unmarshal(b, &out) != nil || out.Results == nil {
		return res(false, fmt.Sprintf("Yanıt Bamboo API'si gibi görünmüyor (HTTP %d)", 200))
	}
	up, m := bambooBuildVerdict(out.Results.Result, c, time.Now())
	return res(up, m)
}
