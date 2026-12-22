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

// GitHub Actions kuyruk bekleme izleyicisi. GET
// {api}/repos/{owner}/{repo}/actions/runs?status=queued (iş akışı verilirse
// /actions/workflows/{workflow}/runs?status=queued) ile kuyrukta bekleyen
// çalışmalar okunur. En eski bekleyenin created_at'i max_wait_min dakikadan
// eskiyse (çalıştırıcı yok, etiket eşleşmiyor, eşzamanlılık dolu) çalışmıyor
// sayılır; max_queued > 0 ise bekleyen sayısı da sınırlanır. Belirteç isteğe
// bağlı; özel depo için Actions: read izni. Yalnız okunur; yönlendirme izlenmez.

type GitHubQueueConfig struct {
	APIURL     string `json:"api_url"`
	Owner      string `json:"owner"`
	Repo       string `json:"repo"`
	Workflow   string `json:"workflow"`
	Branch     string `json:"branch"`
	Token      string `json:"token"`
	MaxWaitMin int    `json:"max_wait_min"`
	MaxQueued  int    `json:"max_queued"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type githubQueueChecker struct{}

func init() { Register("github_queue", githubQueueChecker{}) }

func (githubQueueChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	c := GitHubQueueConfig{MaxWaitMin: 15}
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
		c.Workflow = c.Workflow[i+1:]
	}
	if c.Workflow != "" && !githubWorkflowOK(c.Workflow) {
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
	if c.MaxWaitMin < 1 || c.MaxWaitMin > 10080 {
		return nil, invalid("En fazla bekleme 1-10080 dakika arasında olmalı")
	}
	if c.MaxQueued < 0 || c.MaxQueued > 10000 {
		return nil, invalid("En fazla kuyruk 0-10000 arasında olmalı")
	}
	return encode(c), nil
}

func (githubQueueChecker) Target(raw json.RawMessage) string {
	var c GitHubQueueConfig
	json.Unmarshal(raw, &c)
	t := c.Owner + "/" + c.Repo
	if c.Workflow != "" {
		t += " " + c.Workflow
	}
	if c.Branch != "" {
		t += "@" + c.Branch
	}
	return t
}

type githubQueuedRun struct {
	Name       string    `json:"name"`
	RunNumber  int       `json:"run_number"`
	HeadBranch string    `json:"head_branch"`
	CreatedAt  time.Time `json:"created_at"`
}

// githubQueueVerdict kuyruktaki çalışmaları değerlendirir (saf). total, API'nin
// bildirdiği toplam bekleyen sayısıdır (sayfadan büyük olabilir).
func githubQueueVerdict(runs []githubQueuedRun, total int, c GitHubQueueConfig, now time.Time) (bool, string) {
	if total < len(runs) {
		total = len(runs)
	}
	if total == 0 {
		return true, "GitHub Actions: kuyrukta bekleyen çalışma yok"
	}
	var old *githubQueuedRun
	for i := range runs {
		if runs[i].CreatedAt.IsZero() {
			continue
		}
		if old == nil || runs[i].CreatedAt.Before(old.CreatedAt) {
			old = &runs[i]
		}
	}
	if c.MaxQueued > 0 && total > c.MaxQueued {
		return false, fmt.Sprintf("GitHub Actions: %d çalışma kuyrukta, en fazla %d olmalı", total, c.MaxQueued)
	}
	if old == nil {
		return true, fmt.Sprintf("GitHub Actions: %d çalışma kuyrukta", total)
	}
	label := fmt.Sprintf("%s #%d", old.Name, old.RunNumber)
	if old.HeadBranch != "" {
		label += " (" + old.HeadBranch + ")"
	}
	wait := now.Sub(old.CreatedAt)
	if wait < 0 {
		wait = 0
	}
	if wait > time.Duration(c.MaxWaitMin)*time.Minute {
		return false, fmt.Sprintf("GitHub Actions: %s: %s kuyrukta bekliyor, en fazla %d dk olmalı (%d çalışma kuyrukta)", label, ghAgo(wait), c.MaxWaitMin, total)
	}
	return true, fmt.Sprintf("GitHub Actions: %d çalışma kuyrukta, en eskisi %s", total, ghAgo(wait))
}

func (githubQueueChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c GitHubQueueConfig
	json.Unmarshal(raw, &c)
	if c.APIURL == "" {
		c.APIURL = githubAPIDefault
	}
	if c.MaxWaitMin <= 0 {
		c.MaxWaitMin = 15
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
	q := url.Values{"status": {"queued"}, "per_page": {"100"}}
	if c.Branch != "" {
		q.Set("branch", c.Branch)
	}
	u := c.APIURL + "/repos/" + url.PathEscape(c.Owner) + "/" + url.PathEscape(c.Repo) + "/actions/"
	if c.Workflow != "" {
		u += "workflows/" + url.PathEscape(c.Workflow) + "/"
	}
	u += "runs?" + q.Encode()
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
		TotalCount *int              `json:"total_count"`
		Runs       []githubQueuedRun `json:"workflow_runs"`
	}
	if json.Unmarshal(b, &v) != nil || v.TotalCount == nil {
		return res(false, "GitHub API yanıtı okunamadı: adres bir GitHub API'si değil olabilir")
	}
	up, msg := githubQueueVerdict(v.Runs, *v.TotalCount, c, time.Now())
	return res(up, msg)
}
