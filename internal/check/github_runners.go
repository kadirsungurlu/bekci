package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// GitHub Actions kendi barındırılan çalıştırıcı (self-hosted runner) izleyicisi.
// GET {api}/orgs/{owner}/actions/runners (depo verilirse
// /repos/{owner}/{repo}/actions/runners) ile çalıştırıcı listesi okunur.
// Ad süzgeci verilirse her biri var ve online olmalı; yoksa min_online > 0 ise
// en az o kadar online çalıştırıcı, değilse tümü online olmalı. GitHub
// Enterprise Server için api_url https://<sunucu>/api/v3. Yalnız okunur;
// yönlendirme izlenmez. Belirteç "Self-hosted runners: read" izni ister.

type GitHubRunnersConfig struct {
	APIURL    string `json:"api_url"`
	Owner     string `json:"owner"`
	Repo      string `json:"repo"`
	Token     string `json:"token"`
	Runners   string `json:"runners"`
	MinOnline int    `json:"min_online"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

const githubAPIDefault = "https://api.github.com"

type githubRunnersChecker struct{}

func init() { Register("github_runners", githubRunnersChecker{}) }

func githubNameOK(s string) bool {
	if s == "" || len(s) > 100 || s == "." || s == ".." {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.') {
			return false
		}
	}
	return true
}

func (githubRunnersChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c GitHubRunnersConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL == "" {
		c.APIURL = githubAPIDefault
	}
	u, err := url.Parse(c.APIURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("GitHub API adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Owner = strings.TrimSpace(c.Owner)
	c.Repo = strings.TrimSpace(c.Repo)
	if !githubNameOK(c.Owner) {
		return nil, invalid("GitHub kuruluş ya da kullanıcı adı geçersiz")
	}
	if c.Repo != "" && !githubNameOK(c.Repo) {
		return nil, invalid("GitHub depo adı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("GitHub belirteci gerekli")
	}
	if len(c.Token) > 300 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("GitHub belirteci geçersiz")
	}
	var parts []string
	for _, s := range strings.Split(c.Runners, ",") {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) > 50 || len(strings.Join(parts, ",")) > 1000 {
		return nil, invalid("GitHub çalıştırıcı süzgeci çok uzun")
	}
	c.Runners = strings.Join(parts, ",")
	if c.MinOnline < 0 || c.MinOnline > 1000 {
		return nil, invalid("En az çevrimiçi çalıştırıcı 0-1000 arasında olmalı")
	}
	return encode(c), nil
}

func (githubRunnersChecker) Target(raw json.RawMessage) string {
	var c GitHubRunnersConfig
	json.Unmarshal(raw, &c)
	if c.Repo != "" {
		return c.Owner + "/" + c.Repo
	}
	return c.Owner
}

type githubRunner struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Busy   bool   `json:"busy"`
}

func ghFirst(s []string) string {
	if len(s) > 5 {
		return strings.Join(s[:5], ", ") + ", ..."
	}
	return strings.Join(s, ", ")
}

// githubRunnersVerdict çalıştırıcı listesini değerlendirir (saf).
func githubRunnersVerdict(rs []githubRunner, filter string, minOnline int) (bool, string) {
	online, busy := 0, 0
	var offline []string
	if filter != "" {
		by := map[string]githubRunner{}
		for _, r := range rs {
			by[strings.ToLower(r.Name)] = r
		}
		var missing []string
		for _, f := range strings.Split(filter, ",") {
			r, ok := by[strings.ToLower(f)]
			switch {
			case !ok:
				missing = append(missing, f)
			case !strings.EqualFold(r.Status, "online"):
				offline = append(offline, r.Name)
			default:
				online++
				if r.Busy {
					busy++
				}
			}
		}
		if len(offline) > 0 {
			return false, fmt.Sprintf("GitHub Actions: %d çalıştırıcı çevrimdışı: %s", len(offline), ghFirst(offline))
		}
		if len(missing) > 0 {
			return false, fmt.Sprintf("GitHub Actions: çalıştırıcı bulunamadı: %s", ghFirst(missing))
		}
		return true, fmt.Sprintf("GitHub Actions: %d çalıştırıcı çevrimiçi (%d meşgul)", online, busy)
	}
	for _, r := range rs {
		if strings.EqualFold(r.Status, "online") {
			online++
			if r.Busy {
				busy++
			}
		} else {
			offline = append(offline, r.Name)
		}
	}
	sort.Strings(offline)
	if len(rs) == 0 {
		return false, "GitHub Actions: kayıtlı çalıştırıcı yok"
	}
	if minOnline > 0 {
		if online < minOnline {
			return false, fmt.Sprintf("GitHub Actions: %d çalıştırıcı çevrimiçi, en az %d olmalı", online, minOnline)
		}
	} else if len(offline) > 0 {
		return false, fmt.Sprintf("GitHub Actions: %d çalıştırıcı çevrimdışı: %s", len(offline), ghFirst(offline))
	}
	return true, fmt.Sprintf("GitHub Actions: %d çalıştırıcı çevrimiçi (%d meşgul)", online, busy)
}

func githubStatus(code int, loc string, body []byte) string {
	var e struct {
		Message string `json:"message"`
	}
	json.Unmarshal(body, &e)
	switch {
	case code == http.StatusUnauthorized:
		return "GitHub belirteci reddedildi (HTTP 401)"
	case code == http.StatusForbidden || code == http.StatusTooManyRequests:
		if e.Message != "" {
			return fmt.Sprintf("GitHub erişimi reddetti (HTTP %d): %s", code, truncate(e.Message, 150))
		}
		return fmt.Sprintf("GitHub erişimi reddetti (HTTP %d)", code)
	case code == http.StatusNotFound:
		return "GitHub: kuruluş ya da depo bulunamadı veya belirtecin çalıştırıcıları okuma izni yok"
	case code >= 300 && code < 400:
		if loc != "" {
			return fmt.Sprintf("GitHub API yönlendirdi (HTTP %d -> %s): adresi denetleyin", code, truncate(loc, 100))
		}
		return fmt.Sprintf("GitHub API yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("GitHub API yanıtı HTTP %d", code)
}

func (githubRunnersChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c GitHubRunnersConfig
	json.Unmarshal(raw, &c)
	if c.APIURL == "" {
		c.APIURL = githubAPIDefault
	}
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
	path := "/orgs/" + url.PathEscape(c.Owner) + "/actions/runners"
	if c.Repo != "" {
		path = "/repos/" + url.PathEscape(c.Owner) + "/" + url.PathEscape(c.Repo) + "/actions/runners"
	}
	var all []githubRunner
	for page := 1; page <= 10; page++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s%s?per_page=100&page=%d", c.APIURL, path, page), nil)
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		req.Header.Set("Authorization", "Bearer "+c.Token)
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		resp, err := client.Do(req)
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return res(false, githubStatus(resp.StatusCode, resp.Header.Get("Location"), b))
		}
		var v struct {
			TotalCount *int           `json:"total_count"`
			Runners    []githubRunner `json:"runners"`
		}
		if json.Unmarshal(b, &v) != nil || v.TotalCount == nil {
			return res(false, "GitHub API yanıtı okunamadı: adres bir GitHub API'si değil olabilir")
		}
		all = append(all, v.Runners...)
		if len(v.Runners) < 100 || len(all) >= *v.TotalCount {
			break
		}
	}
	up, msg := githubRunnersVerdict(all, c.Runners, c.MinOnline)
	return res(up, msg)
}
