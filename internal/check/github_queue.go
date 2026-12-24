package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// GitHub Actions kuyruk bekleme izleyicisi. GET
// {api}/repos/{owner}/{repo}/actions/runs?status=queued ve status=pending
// (iş akışı verilirse /actions/workflows/{workflow}/runs) okunur: queued
// çalıştırıcı bekler, pending eşzamanlılık (concurrency) sırasını. Bekleme
// run_started_at'ten sayılır (yeniden çalıştırmada created_at eski kalır).
//
// Gerçek depolarda ölçülen iki tuzak (2026-12-25):
//   - GitHub işi 24 saatte iptal eder ama çalışmanın kendisi bazen aylarca
//     "queued" kalır, işi yoktur (ölçülen büyük depoların çoğunda onlarca).
//     Bu yüzden 24 saatten eski queued, 35 günden eski pending sayılmaz.
//   - İşleri çalışan bir çalışma da "queued" görünebilir. Sınırı aşan queued
//     çalışmanın işleri okunur, gerçekten bekleyen iş yoksa sayılmaz.
//
// Bekleme max_wait_min dakikayı aşarsa çalışmıyor sayılır; max_queued > 0 ise
// bekleyen sayısı da sınırlanır. Belirteç isteğe bağlı; özel depo için Actions:
// read izni. Yalnız okunur; yönlendirme izlenmez.

const (
	githubQueuedOmur  = 24 * time.Hour
	githubPendingOmur = 35 * 24 * time.Hour
	githubIsDenetimi  = 10 // bir turda işleri okunan en çok çalışma
)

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
	var err error
	if c.APIURL, err = githubAPIAdresi(c.APIURL); err != nil {
		return nil, err
	}
	c.Owner, c.Repo = githubAdlar(c.Owner, c.Repo)
	if !githubNameOK(c.Owner) {
		return nil, invalid("GitHub kuruluş ya da kullanıcı adı geçersiz")
	}
	if !githubNameOK(c.Repo) {
		return nil, invalid("GitHub depo adı geçersiz")
	}
	c.Workflow = githubIsAkisi(c.Workflow)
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
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	RunNumber  int       `json:"run_number"`
	HeadBranch string    `json:"head_branch"`
	CreatedAt  time.Time `json:"created_at"`
	StartedAt  time.Time `json:"run_started_at"`
}

// since çalışmanın (son denemesinin) kuyruğa girdiği andır.
func (r githubQueuedRun) since() time.Time {
	if r.StartedAt.After(r.CreatedAt) {
		return r.StartedAt
	}
	return r.CreatedAt
}

func (c GitHubQueueConfig) maxWait() time.Duration { return time.Duration(c.MaxWaitMin) * time.Minute }

// githubCanli artık kalmış (GitHub'ın unuttuğu) çalışmaları ayıklar (saf).
func githubCanli(runs []githubQueuedRun, omur time.Duration, now time.Time) []githubQueuedRun {
	var out []githubQueuedRun
	for _, r := range runs {
		if t := r.since(); t.IsZero() || now.Sub(t) < omur {
			out = append(out, r)
		}
	}
	return out
}

// githubQueueVerdict kuyruktaki çalışmaları değerlendirir (saf). total toplam
// bekleyen sayısıdır (okunan listeden büyük olabilir).
func githubQueueVerdict(runs []githubQueuedRun, total int, c GitHubQueueConfig, now time.Time) (bool, string) {
	if total < len(runs) {
		total = len(runs)
	}
	if total == 0 {
		return true, "GitHub Actions: kuyrukta bekleyen çalışma yok"
	}
	var old *githubQueuedRun
	for i := range runs {
		if runs[i].since().IsZero() {
			continue
		}
		if old == nil || runs[i].since().Before(old.since()) {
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
	wait := max(now.Sub(old.since()), 0)
	if wait > c.maxWait() {
		return false, fmt.Sprintf("GitHub Actions: %s: %s kuyrukta bekliyor, en fazla %d dk olmalı (%d çalışma kuyrukta)", label, ghAgo(wait), c.MaxWaitMin, total)
	}
	return true, fmt.Sprintf("GitHub Actions: %d çalışma kuyrukta, en eskisi %s", total, ghAgo(wait))
}

const githubActionsYok = "GitHub: depo ya da iş akışı bulunamadı veya belirtecin Actions okuma izni yok"

// githubKuyruk bir durumdaki canlı çalışmaları ve sayısını okur. Liste yeni
// önce gelir: 100'den fazlaysa ömür penceresi API'ye sorulur ve en eskiler için
// son sayfa da okunur (GitHub süzgeçli listede en çok 1000 kayıt verir).
func githubKuyruk(ctx context.Context, client *http.Client, base string, c GitHubQueueConfig, status string, omur time.Duration) ([]githubQueuedRun, int, string) {
	now := time.Now()
	q := url.Values{"status": {status}, "per_page": {"100"}}
	if c.Branch != "" {
		q.Set("branch", c.Branch)
	}
	get := func() ([]githubQueuedRun, int, string) {
		b, hata := githubOku(ctx, client, base+"runs?"+q.Encode(), c.Token, githubActionsYok)
		if hata != "" {
			return nil, 0, hata
		}
		var v struct {
			TotalCount *int              `json:"total_count"`
			Runs       []githubQueuedRun `json:"workflow_runs"`
		}
		if json.Unmarshal(b, &v) != nil || v.TotalCount == nil {
			return nil, 0, "GitHub API yanıtı okunamadı: adres bir GitHub API'si değil olabilir"
		}
		return v.Runs, *v.TotalCount, ""
	}
	runs, total, hata := get()
	if hata != "" {
		return nil, 0, hata
	}
	if total <= 100 {
		runs = githubCanli(runs, omur, now)
		return runs, len(runs), ""
	}
	q.Set("created", ">="+now.Add(-omur).UTC().Format(time.RFC3339))
	if runs, total, hata = get(); hata != "" {
		return nil, 0, hata
	}
	if total > 100 {
		q.Set("page", strconv.Itoa(min((total+99)/100, 10)))
		son, _, hata := get()
		if hata != "" {
			return nil, 0, hata
		}
		runs = append(runs, son...)
	}
	return githubCanli(runs, omur, now), total, ""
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
	repo := c.APIURL + "/repos/" + url.PathEscape(c.Owner) + "/" + url.PathEscape(c.Repo) + "/actions/"
	base := repo
	if c.Workflow != "" {
		base += "workflows/" + url.PathEscape(c.Workflow) + "/"
	}
	queued, total, hata := githubKuyruk(ctx, client, base, c, "queued", githubQueuedOmur)
	if hata != "" {
		return res(false, hata)
	}
	pending, n, hata := githubKuyruk(ctx, client, base, c, "pending", githubPendingOmur)
	if hata != "" {
		return res(false, hata)
	}
	total += n
	now := time.Now()
	runs := pending
	slices.SortFunc(queued, func(a, b githubQueuedRun) int { return a.since().Compare(b.since()) })
	bakilan := 0
	for i, r := range queued {
		if now.Sub(r.since()) <= c.maxWait() || r.ID == 0 {
			runs = append(runs, queued[i:]...)
			break
		}
		if bakilan++; bakilan > githubIsDenetimi {
			break
		}
		b, hata := githubOku(ctx, client, fmt.Sprintf("%sruns/%d/jobs?per_page=100", repo, r.ID), c.Token, githubActionsYok)
		if hata != "" {
			return res(false, hata)
		}
		t, bekleyen, ok := githubBekleyenIs(b)
		if !ok {
			return res(false, "GitHub API yanıtı okunamadı: adres bir GitHub API'si değil olabilir")
		}
		if !bekleyen {
			total-- // işleri çalışıyor ya da hiç işi yok
			continue
		}
		if !t.IsZero() {
			r.CreatedAt, r.StartedAt = t, t
		}
		runs = append(runs, r)
		if now.Sub(r.since()) > c.maxWait() {
			break
		}
	}
	up, msg := githubQueueVerdict(runs, total, c, now)
	return res(up, msg)
}

// githubBekleyenIs iş listesinden çalıştırıcı bekleyen en eski işi bulur (saf).
func githubBekleyenIs(b []byte) (t time.Time, bekleyen, ok bool) {
	var v struct {
		Jobs *[]struct {
			Status    string    `json:"status"`
			CreatedAt time.Time `json:"created_at"`
		} `json:"jobs"`
	}
	if json.Unmarshal(b, &v) != nil || v.Jobs == nil {
		return t, false, false
	}
	for _, j := range *v.Jobs {
		if j.Status != "queued" && j.Status != "pending" {
			continue
		}
		if !bekleyen || j.CreatedAt.Before(t) {
			t = j.CreatedAt
		}
		bekleyen = true
	}
	return t, bekleyen, true
}
