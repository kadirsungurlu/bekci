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

// Gitea / Forgejo Actions çalışma sonucu izleyicisi. GET
// {url}/api/v1/repos/{owner}/{repo}/actions/runs?limit=50 (dal verilirse
// branch=) ile son çalışmalar okunur (Gitea 1.24+, Forgejo 10+). İki
// sunucunun alan adları farklıdır: Gitea status/conclusion, path
// (ci.yml@refs/heads/main), head_branch, completed_at; Forgejo tek status,
// workflow_id, prettyref, stopped. İş akışı ve dal süzgeci istemci tarafında
// da uygulanır (Forgejo branch parametresini tanımıyor). Bitmeyen ve atlanan
// (cancelled_down kapalıyken iptal edilen) çalışmalar geçilir; ilk anlamlı
// çalışma failure ise çalışmıyor sayılır. max_age_h > 0 ise son çalışma o kadar
// saatten eskiyse bayat sayılır. Belirteç isteğe bağlı (özel depo için
// read:repository). Yalnız okunur; yönlendirme izlenmez.

type GiteaActionsConfig struct {
	URL           string `json:"url"`
	Owner         string `json:"owner"`
	Repo          string `json:"repo"`
	Workflow      string `json:"workflow,omitempty"`
	Branch        string `json:"branch,omitempty"`
	Token         string `json:"token,omitempty"`
	MaxAgeH       int    `json:"max_age_h"`
	CancelledDown bool   `json:"cancelled_down"`
	IgnoreTLS     bool   `json:"ignore_tls"`
}

type giteaActionsChecker struct{}

func init() { Register("gitea_actions", giteaActionsChecker{}) }

func giteaNameOK(s string) bool {
	if s == "" || len(s) > 100 || s == "." || s == ".." {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func (giteaActionsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c GiteaActionsConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimSuffix(c.URL, "/api/v1")
	c.Owner = strings.TrimSpace(c.Owner)
	c.Repo = strings.TrimSuffix(strings.TrimSpace(c.Repo), ".git")
	c.URL = giteaPano(c.URL, c.Owner, c.Repo)
	if c.URL == "" {
		return nil, invalid("Gitea / Forgejo adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Gitea / Forgejo adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Owner = strings.TrimSpace(c.Owner)
	c.Repo = strings.TrimSuffix(strings.TrimSpace(c.Repo), ".git")
	if !giteaNameOK(c.Owner) {
		return nil, invalid("Gitea kuruluş ya da kullanıcı adı geçersiz")
	}
	if !giteaNameOK(c.Repo) {
		return nil, invalid("Gitea depo adı geçersiz")
	}
	c.Workflow = strings.TrimSpace(c.Workflow)
	if i := strings.LastIndex(c.Workflow, "/"); i >= 0 {
		c.Workflow = c.Workflow[i+1:] // .gitea/workflows/ci.yml -> ci.yml
	}
	if c.Workflow != "" {
		l := strings.ToLower(c.Workflow)
		if len(c.Workflow) > 200 || (!strings.HasSuffix(l, ".yml") && !strings.HasSuffix(l, ".yaml")) || !giteaNameOK(strings.TrimSuffix(strings.TrimSuffix(l, ".yml"), ".yaml")) {
			return nil, invalid("Gitea iş akışı dosya adı ci.yml biçiminde olmalı")
		}
	}
	c.Branch = strings.TrimPrefix(strings.TrimSpace(c.Branch), "refs/heads/")
	if !githubBranchOK(c.Branch) {
		return nil, invalid("Dal adı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 300 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Gitea erişim belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (giteaActionsChecker) Target(raw json.RawMessage) string {
	var c GiteaActionsConfig
	json.Unmarshal(raw, &c)
	host := c.URL
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		host = u.Host + u.Path
	}
	t := host + " " + c.Owner + "/" + c.Repo
	if c.Workflow != "" {
		t += " " + c.Workflow
	}
	if c.Branch != "" {
		t += "@" + c.Branch
	}
	return t
}

// giteaRun Gitea ve Forgejo alanlarının birleşimi.
type giteaRun struct {
	ID          int64  `json:"id"`
	RunNumber   int64  `json:"run_number"`    // Gitea
	Index       int64  `json:"index_in_repo"` // Forgejo
	Title       string `json:"display_title"` // Gitea
	FTitle      string `json:"title"`         // Forgejo
	Path        string `json:"path"`          // Gitea: ci.yml@refs/heads/main
	WorkflowID  string `json:"workflow_id"`   // Forgejo
	HeadBranch  string `json:"head_branch"`   // Gitea
	PrettyRef   string `json:"prettyref"`     // Forgejo
	Ref         string `json:"ref"`
	Status      string `json:"status"`
	Conclusion  string `json:"conclusion"`
	CompletedAt string `json:"completed_at"` // Gitea
	Stopped     string `json:"stopped"`      // Forgejo
	Updated     string `json:"updated"`
}

func (r giteaRun) workflow() string {
	w := r.WorkflowID
	if w == "" {
		w = r.Path
		if i := strings.Index(w, "@"); i >= 0 {
			w = w[:i]
		}
	}
	if i := strings.LastIndex(w, "/"); i >= 0 {
		w = w[i+1:]
	}
	return w
}

func (r giteaRun) branch() string {
	if r.HeadBranch != "" {
		return r.HeadBranch
	}
	ref := r.Ref
	if ref == "" {
		if i := strings.Index(r.Path, "@"); i >= 0 {
			ref = r.Path[i+1:]
		}
	}
	if strings.HasPrefix(ref, "refs/heads/") {
		return strings.TrimPrefix(ref, "refs/heads/")
	}
	if ref == "" && r.PrettyRef != "" {
		return r.PrettyRef
	}
	return ref
}

// result bitmiş çalışmanın sonucu; bitmemişse "".
func (r giteaRun) result() string {
	if c := strings.ToLower(r.Conclusion); c != "" {
		return c
	}
	switch s := strings.ToLower(r.Status); s {
	case "success", "failure", "cancelled", "skipped":
		return s
	}
	return ""
}

func (r giteaRun) finished() (time.Time, bool) {
	for _, s := range []string{r.CompletedAt, r.Stopped, r.Updated} {
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil && t.Year() > 1970 {
			return t, true
		}
	}
	return time.Time{}, false
}

// giteaActionsVerdict çalışmaları değerlendirir (saf; sıralanmamış olabilir).
func giteaActionsVerdict(runs []giteaRun, c GiteaActionsConfig, now time.Time) (bool, string) {
	sort.SliceStable(runs, func(i, j int) bool { return runs[i].ID > runs[j].ID })
	for _, r := range runs {
		wf := r.workflow()
		if c.Workflow != "" && !strings.EqualFold(wf, c.Workflow) {
			continue
		}
		br := r.branch()
		if c.Branch != "" && br != c.Branch {
			continue
		}
		res := r.result()
		switch res {
		case "", "skipped":
			continue
		case "cancelled":
			if !c.CancelledDown {
				continue
			}
		}
		num := r.RunNumber
		if num == 0 {
			num = r.Index
		}
		if wf == "" {
			wf = r.Title
			if wf == "" {
				wf = r.FTitle
			}
			wf = truncate(wf, 60)
		}
		label := fmt.Sprintf("%s #%d", wf, num)
		if br != "" {
			label += " (" + br + ")"
		}
		ago := "?"
		var age time.Duration
		if t, ok := r.finished(); ok {
			if age = now.Sub(t); age < 0 {
				age = 0
			}
			ago = ghAgo(age)
		}
		switch res {
		case "failure", "cancelled":
			return false, fmt.Sprintf("Gitea Actions: %s başarısız: %s, %s önce", label, res, ago)
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Gitea Actions: %s son çalışma %s önce, en fazla %d sa olmalı", label, ago, c.MaxAgeH)
		}
		return true, fmt.Sprintf("Gitea Actions: %s sonuç %s, %s önce", label, res, ago)
	}
	return false, "Gitea Actions: tamamlanmış çalışma yok"
}

func giteaStatus(code int, loc string, body []byte) string {
	var e struct {
		Message string `json:"message"`
	}
	json.Unmarshal(body, &e)
	switch {
	case code == http.StatusUnauthorized:
		return "Gitea belirteci reddedildi (HTTP 401)"
	case code == http.StatusForbidden || code == http.StatusTooManyRequests:
		if e.Message != "" {
			return fmt.Sprintf("Gitea erişimi reddetti (HTTP %d): %s", code, truncate(e.Message, 150))
		}
		return fmt.Sprintf("Gitea erişimi reddetti (HTTP %d)", code)
	case code == http.StatusNotFound:
		return "Gitea: depo bulunamadı, belirtecin okuma izni yok ya da sunucu Actions çalışma API'sini desteklemiyor (Gitea 1.24+, Forgejo 10+ gerekir)"
	case code >= 300 && code < 400:
		if loc != "" {
			return fmt.Sprintf("Gitea API yönlendirdi (HTTP %d -> %s): adresi denetleyin", code, truncate(loc, 100))
		}
		return fmt.Sprintf("Gitea API yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("Gitea API yanıtı HTTP %d", code)
}

func (giteaActionsChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c GiteaActionsConfig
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
	q := url.Values{"limit": {"50"}}
	if c.Branch != "" {
		q.Set("branch", c.Branch)
	}
	u := c.URL + "/api/v1/repos/" + url.PathEscape(c.Owner) + "/" + url.PathEscape(c.Repo) + "/actions/runs?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "token "+c.Token)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusUnauthorized && c.Token == "" {
			return res(false, "Gitea Actions çalışma API'si belirteç istiyor (açık depoda da, HTTP 401): read:repository izinli erişim belirteci girin")
		}
		return res(false, giteaStatus(resp.StatusCode, resp.Header.Get("Location"), b))
	}
	var v struct {
		Runs  []giteaRun `json:"workflow_runs"`
		Total *int64     `json:"total_count"`
	}
	if json.Unmarshal(b, &v) != nil || v.Total == nil {
		return res(false, "Gitea API yanıtı okunamadı: adres bir Gitea / Forgejo sunucusu değil olabilir")
	}
	up, msg := giteaActionsVerdict(v.Runs, c, time.Now())
	return res(up, msg)
}

// giteaPano depodan kopyalanan adresi (https://git.ornek.com/ali/uygulama/actions?workflow=ci.yml)
// sunucu köküne indirir: yolda "/<sahip>/<depo>" bölümü geçiyorsa oradan kesilir.
func giteaPano(raw, owner, repo string) string {
	if owner == "" || repo == "" {
		return raw
	}
	s, _, _ := strings.Cut(raw, "#")
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return raw
	}
	parts := strings.Split(u.EscapedPath(), "/")
	for i := 1; i+1 < len(parts); i++ {
		if strings.EqualFold(parts[i], owner) && strings.EqualFold(strings.TrimSuffix(parts[i+1], ".git"), repo) {
			head, _, _ := strings.Cut(s, "?")
			base := strings.TrimSuffix(head, u.EscapedPath())
			return strings.TrimRight(base+strings.Join(parts[:i], "/"), "/")
		}
	}
	return raw
}
