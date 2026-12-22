package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// GitHub Actions iş akışı sonucu izleyicisi. GET
// {api}/repos/{owner}/{repo}/actions/workflows/{workflow}/runs?status=completed
// ile tamamlanmış son çalışmalar okunur; atlanan (skipped), bayat (stale) ve
// cancelled_down kapalıyken iptal edilen çalışmalar geçilir, ilk anlamlı
// çalışmanın sonucu değerlendirilir. failure, timed_out, startup_failure (ve
// cancelled_down açıksa cancelled) çalışmıyor sayılır. max_age_h > 0 ise son
// çalışma o kadar saatten eskiyse bayat sayılır. Belirteç isteğe bağlı (açık
// depoda saatlik 60 istek sınırı); özel depo için Actions: read izni. Yalnız
// okunur; yönlendirme izlenmez.

type GitHubWorkflowConfig struct {
	APIURL        string `json:"api_url"`
	Owner         string `json:"owner"`
	Repo          string `json:"repo"`
	Workflow      string `json:"workflow"`
	Branch        string `json:"branch"`
	Token         string `json:"token"`
	MaxAgeH       int    `json:"max_age_h"`
	CancelledDown bool   `json:"cancelled_down"`
	IgnoreTLS     bool   `json:"ignore_tls"`
}

type githubWorkflowChecker struct{}

func init() { Register("github_workflow", githubWorkflowChecker{}) }

func githubWorkflowOK(s string) bool {
	if s == "" || len(s) > 200 {
		return false
	}
	if _, err := strconv.ParseUint(s, 10, 64); err == nil {
		return true
	}
	l := strings.ToLower(s)
	if !strings.HasSuffix(l, ".yml") && !strings.HasSuffix(l, ".yaml") {
		return false
	}
	return githubNameOK(s)
}

func githubBranchOK(s string) bool {
	if len(s) > 250 || strings.Contains(s, "..") || strings.HasPrefix(s, "/") || strings.HasSuffix(s, "/") {
		return false
	}
	for _, r := range s {
		if r <= ' ' || r == 0x7f || strings.ContainsRune("~^:?*[\\", r) {
			return false
		}
	}
	return true
}

func (githubWorkflowChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c GitHubWorkflowConfig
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
	if !githubNameOK(c.Repo) {
		return nil, invalid("GitHub depo adı geçersiz")
	}
	c.Workflow = strings.TrimSpace(c.Workflow)
	if i := strings.LastIndex(c.Workflow, "/"); i >= 0 {
		c.Workflow = c.Workflow[i+1:] // .github/workflows/ci.yml -> ci.yml
	}
	if !githubWorkflowOK(c.Workflow) {
		return nil, invalid("GitHub iş akışı dosya adı (ci.yml) ya da sayısal kimlik olmalı")
	}
	c.Branch = strings.TrimSpace(c.Branch)
	if !githubBranchOK(c.Branch) {
		return nil, invalid("GitHub dal adı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 300 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("GitHub belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (githubWorkflowChecker) Target(raw json.RawMessage) string {
	var c GitHubWorkflowConfig
	json.Unmarshal(raw, &c)
	t := c.Owner + "/" + c.Repo + " " + c.Workflow
	if c.Branch != "" {
		t += "@" + c.Branch
	}
	return t
}

type githubRun struct {
	Name       string    `json:"name"`
	RunNumber  int       `json:"run_number"`
	HeadBranch string    `json:"head_branch"`
	Conclusion string    `json:"conclusion"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func ghAgo(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%d dk", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d sa", int(d.Hours()))
	}
	return fmt.Sprintf("%d gün", int(d.Hours()/24))
}

// githubWorkflowVerdict tamamlanmış çalışmaları değerlendirir (saf; yeni önce).
func githubWorkflowVerdict(runs []githubRun, c GitHubWorkflowConfig, now time.Time) (bool, string) {
	for _, r := range runs {
		conc := strings.ToLower(r.Conclusion)
		switch conc {
		case "skipped", "stale", "":
			continue
		case "cancelled":
			if !c.CancelledDown {
				continue
			}
		}
		name := r.Name
		if name == "" {
			name = c.Workflow
		}
		label := fmt.Sprintf("%s #%d", name, r.RunNumber)
		if r.HeadBranch != "" {
			label += " (" + r.HeadBranch + ")"
		}
		age := now.Sub(r.UpdatedAt)
		if age < 0 {
			age = 0
		}
		switch conc {
		case "failure", "timed_out", "startup_failure", "cancelled":
			return false, fmt.Sprintf("GitHub Actions: %s başarısız: %s, %s önce", label, conc, ghAgo(age))
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("GitHub Actions: %s son çalışma %s önce, en fazla %d sa olmalı", label, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("GitHub Actions: %s sonuç %s, %s önce", label, conc, ghAgo(age))
	}
	return false, "GitHub Actions: tamamlanmış çalışma yok"
}

func (githubWorkflowChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c GitHubWorkflowConfig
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
	q := url.Values{"status": {"completed"}, "per_page": {"20"}}
	if c.Branch != "" {
		q.Set("branch", c.Branch)
	}
	u := c.APIURL + "/repos/" + url.PathEscape(c.Owner) + "/" + url.PathEscape(c.Repo) +
		"/actions/workflows/" + url.PathEscape(c.Workflow) + "/runs?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return res(false, "GitHub: depo ya da iş akışı bulunamadı veya belirtecin Actions okuma izni yok")
	}
	if resp.StatusCode != http.StatusOK {
		return res(false, githubStatus(resp.StatusCode, resp.Header.Get("Location"), b))
	}
	var v struct {
		TotalCount *int        `json:"total_count"`
		Runs       []githubRun `json:"workflow_runs"`
	}
	if json.Unmarshal(b, &v) != nil || v.TotalCount == nil {
		return res(false, "GitHub API yanıtı okunamadı: adres bir GitHub API'si değil olabilir")
	}
	up, msg := githubWorkflowVerdict(v.Runs, c, time.Now())
	return res(up, msg)
}
