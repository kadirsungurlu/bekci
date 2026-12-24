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

// CircleCI boru hattı sonucu izleyicisi. API v2:
// GET /api/v2/project/{slug}/pipeline?branch= ile son boru hatları (yeni
// önce), her biri için GET /api/v2/pipeline/{id}/workflow ile iş akışları
// okunur. Biten ilk boru hattı değerlendirilir: iş akışlarından biri
// failed/error/failing (ya da yetkisiz) ise çalışmıyor; canceled_down açıkken
// iptal edilen de hata, kapalıyken o boru hattı geçilir. Yapılandırma hatası
// veren boru hattı (state errored) çalışmıyor. Süren boru hattı beklenmez.
// İş akışı adı verilirse yalnız o iş akışı sayılır. max_age_h > 0 ise son
// boru hattı o kadar saatten eskiyse bayat. Yalnız okunur; yönlendirme
// izlenmez. Dal boşken çatal çekme istekleri (pull/N) sayılmaz; en çok
// circleMaxPipelines boru hattının iş akışları okunur, liste ciMaxPages sayfaya
// kadar izlenir. Yeniden çalıştırılan iş akışında yalnız son çalıştırma geçerli.

type CircleCIPipelineConfig struct {
	URL          string `json:"url"`
	Project      string `json:"project"` // gh/org/repo, bb/org/repo, circleci/<org>/<proje>
	Branch       string `json:"branch,omitempty"`
	Workflow     string `json:"workflow,omitempty"`
	Token        string `json:"token,omitempty"`
	MaxAgeH      int    `json:"max_age_h"`
	CanceledDown bool   `json:"canceled_down"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type circleCIPipelineChecker struct{}

func init() { Register("circleci_pipeline", circleCIPipelineChecker{}) }

const circleMaxPipelines = 20

var circleSlugRe = regexp.MustCompile(`^(gh|github|bb|bitbucket|circleci|gl|gitlab)/[A-Za-z0-9_.\-]{1,100}/[A-Za-z0-9_.\-]{1,100}$`)

func (circleCIPipelineChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CircleCIPipelineConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		c.URL = "https://circleci.com"
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("CircleCI adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("CircleCI adresinde sorgu ya da kimlik olmamalı")
	}
	// app.circleci.com adresi API adresi değildir.
	if strings.EqualFold(u.Host, "app.circleci.com") {
		c.URL = u.Scheme + "://circleci.com"
	}
	p := strings.TrimSpace(c.Project)
	// Tarayıcıdan kopyalanan https://app.circleci.com/pipelines/github/org/repo kabul edilir.
	if strings.Contains(p, "://") {
		if pu, err := url.Parse(p); err == nil {
			p = pu.Path
		}
	}
	p = strings.Trim(p, "/")
	p = strings.TrimPrefix(p, "pipelines/")
	if parts := strings.Split(p, "/"); len(parts) > 3 {
		p = strings.Join(parts[:3], "/") // .../repo/123/workflows/... kırpılır
	}
	if p == "" {
		return nil, invalid("CircleCI proje kısa adı gerekli (ör. gh/kurulus/depo)")
	}
	if !circleSlugRe.MatchString(p) || strings.Contains(p, "..") {
		return nil, invalid("CircleCI proje kısa adı gh/kurulus/depo, bb/kurulus/depo ya da circleci/<kurulus>/<proje> biçiminde olmalı")
	}
	c.Project = p
	c.Branch = strings.TrimSpace(c.Branch)
	if len(c.Branch) > 255 || strings.ContainsAny(c.Branch, " \r\n\t") {
		return nil, invalid("Dal adı geçersiz")
	}
	c.Workflow = strings.TrimSpace(c.Workflow)
	if len(c.Workflow) > 255 || strings.ContainsAny(c.Workflow, "\r\n\t") {
		return nil, invalid("İş akışı adı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 1000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("CircleCI erişim belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (circleCIPipelineChecker) Target(raw json.RawMessage) string {
	var c CircleCIPipelineConfig
	json.Unmarshal(raw, &c)
	return c.Project
}

type circlePipeline struct {
	ID     string `json:"id"`
	Number int64  `json:"number"`
	State  string `json:"state"` // created, errored, setup-pending, setup, pending
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
	CreatedAt time.Time `json:"created_at"`
	VCS       struct {
		Branch string `json:"branch"`
	} `json:"vcs"`
}

// circleLatest her addan yalnız en son çalıştırmayı bırakır: CircleCI "rerun"
// aynı boru hattında aynı adla yeni iş akışı açar, eskisi failed kalır.
func circleLatest(ws []circleWorkflow) []circleWorkflow {
	at := map[string]int{}
	out := make([]circleWorkflow, 0, len(ws))
	for _, w := range ws {
		if i, ok := at[w.Name]; !ok {
			at[w.Name] = len(out)
			out = append(out, w)
		} else if w.CreatedAt.After(out[i].CreatedAt) {
			out[i] = w
		}
	}
	return out
}

type circleWorkflow struct {
	Name      string     `json:"name"`
	Status    string     `json:"status"` // success, running, not_run, failed, error, failing, on_hold, canceled, unauthorized
	CreatedAt time.Time  `json:"created_at"`
	StoppedAt *time.Time `json:"stopped_at"`
}

// circleVerdict tek boru hattını değerlendirir (saf). done=false ise boru
// hattı geçilir (süren, iptal edilip sayılmayan, iş akışı yok).
func circlePipelineVerdict(p circlePipeline, ws []circleWorkflow, c CircleCIPipelineConfig, now time.Time) (done, up bool, msg string) {
	name := c.Project
	if c.Branch != "" {
		name += " (" + c.Branch + ")"
	}
	ago := func(t time.Time) string {
		age := now.Sub(t)
		if age < 0 {
			age = 0
		}
		return ghAgo(age)
	}
	if p.State == "errored" {
		em := ""
		if len(p.Errors) > 0 {
			em = strings.TrimSpace(strings.SplitN(p.Errors[0].Message, "\n", 2)[0])
			if len([]rune(em)) > 100 {
				em = string([]rune(em)[:100]) + "..."
			}
		}
		if em == "" {
			return true, false, fmt.Sprintf("CircleCI: %s #%d yapılandırma hatası, %s önce", name, p.Number, ago(p.CreatedAt))
		}
		return true, false, fmt.Sprintf("CircleCI: %s #%d yapılandırma hatası, %s önce: %s", name, p.Number, ago(p.CreatedAt), em)
	}
	var bad, canceled []string
	seen, running := 0, false
	var last time.Time
	for _, w := range circleLatest(ws) {
		if c.Workflow != "" && w.Name != c.Workflow {
			continue
		}
		seen++
		switch w.Status {
		case "failed", "error", "failing", "unauthorized":
			bad = append(bad, w.Name+" "+w.Status)
		case "canceled":
			canceled = append(canceled, w.Name)
		case "success", "not_run":
		default: // running, on_hold
			running = true
		}
		if w.StoppedAt != nil && w.StoppedAt.After(last) {
			last = *w.StoppedAt
		}
	}
	if seen == 0 {
		return false, false, ""
	}
	if last.IsZero() {
		last = p.CreatedAt
	}
	if len(bad) > 0 { // failing süren iş akışında da kesin hata demektir
		if len(bad) > 3 {
			bad = append(bad[:3], "...")
		}
		return true, false, fmt.Sprintf("CircleCI: %s #%d başarısız: %s, %s önce", name, p.Number, strings.Join(bad, ", "), ago(last))
	}
	if running {
		return false, false, ""
	}
	if len(canceled) > 0 {
		if !c.CanceledDown {
			return false, false, ""
		}
		return true, false, fmt.Sprintf("CircleCI: %s #%d iptal edildi: %s, %s önce", name, p.Number, strings.Join(canceled, ", "), ago(last))
	}
	if c.MaxAgeH > 0 && now.Sub(last) > time.Duration(c.MaxAgeH)*time.Hour {
		return true, false, fmt.Sprintf("CircleCI: %s #%d son boru hattı %s önce, en fazla %d sa olmalı", name, p.Number, ago(last), c.MaxAgeH)
	}
	return true, true, fmt.Sprintf("CircleCI: %s #%d başarılı, %s önce", name, p.Number, ago(last))
}

func (circleCIPipelineChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CircleCIPipelineConfig
	json.Unmarshal(raw, &c)
	// Bir denetim birkaç istek yapar: bağlantı denetim boyunca açık kalır.
	tr := &http.Transport{
		Proxy:           http.ProxyFromEnvironment,
		DialContext:     netguard.DialContext,
		TLSClientConfig: &tls.Config{InsecureSkipVerify: c.IgnoreTLS},
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{
		Transport:     tr,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	start := time.Now()
	res := func(up bool, m string) Result {
		return Result{Up: up, PingMs: time.Since(start).Milliseconds(), Message: m}
	}
	get := func(path string, out any) (string, bool) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return describeErr(ctx, err), false
		}
		req.Header.Set("Accept", "application/json")
		if c.Token != "" {
			req.Header.Set("Circle-Token", c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return describeErr(ctx, err), false
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		switch {
		case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
			if c.Token == "" {
				return fmt.Sprintf("CircleCI yetki reddi (HTTP %d): kişisel API belirteci girin", resp.StatusCode), false
			}
			return fmt.Sprintf("CircleCI yetki reddi (HTTP %d): API belirtecini ve projeye erişimi denetleyin", resp.StatusCode), false
		case resp.StatusCode == http.StatusNotFound:
			return "CircleCI: proje bulunamadı ya da belirteç projeyi göremiyor", false
		case resp.StatusCode == http.StatusTooManyRequests:
			return "CircleCI istek sınırı aşıldı (HTTP 429): denetim aralığını uzatın ya da API belirteci girin", false
		case resp.StatusCode >= 300 && resp.StatusCode < 400:
			return fmt.Sprintf("CircleCI yönlendirme döndürdü (HTTP %d): adresi denetleyin", resp.StatusCode), false
		}
		if resp.StatusCode != http.StatusOK || json.Unmarshal(b, out) != nil {
			return fmt.Sprintf("Yanıt CircleCI API'si gibi görünmüyor (HTTP %d)", resp.StatusCode), false
		}
		return "", true
	}
	slug := strings.Split(c.Project, "/")
	for i := range slug {
		slug[i] = url.PathEscape(slug[i])
	}
	path := "/api/v2/project/" + strings.Join(slug, "/") + "/pipeline"
	q := url.Values{}
	if c.Branch != "" {
		q.Set("branch", c.Branch)
	}
	now := time.Now()
	seen := 0
	for page := 1; page <= ciMaxPages && seen < circleMaxPipelines; page++ {
		var pl struct {
			Items *[]circlePipeline `json:"items"`
			Next  string            `json:"next_page_token"`
		}
		p := path
		if len(q) > 0 {
			p += "?" + q.Encode()
		}
		if m, ok := get(p, &pl); !ok {
			return res(false, m)
		}
		if pl.Items == nil {
			return res(false, fmt.Sprintf("Yanıt CircleCI API'si gibi görünmüyor (HTTP %d)", http.StatusOK))
		}
		for _, p := range *pl.Items {
			// Çatal çekme isteği (pull/12, pull/12/head) projenin sonucu değildir.
			if c.Branch == "" && strings.HasPrefix(p.VCS.Branch, "pull/") {
				continue
			}
			if seen++; seen > circleMaxPipelines {
				break
			}
			var ws []circleWorkflow
			if p.State != "errored" {
				var wl struct {
					Items []circleWorkflow `json:"items"`
				}
				if m, ok := get("/api/v2/pipeline/"+url.PathEscape(p.ID)+"/workflow", &wl); !ok {
					return res(false, m)
				}
				ws = wl.Items
			}
			if done, up, msg := circlePipelineVerdict(p, ws, c, now); done {
				return res(up, msg)
			}
		}
		if pl.Next == "" {
			break
		}
		q.Set("page-token", pl.Next)
	}
	name := c.Project
	if c.Branch != "" {
		name += " (" + c.Branch + ")"
	}
	return res(false, fmt.Sprintf("CircleCI: %s için son %d boru hattında biten iş akışı yok", name, circleMaxPipelines))
}
