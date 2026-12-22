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

// Harness CI/CD boru hattı yürütmesi izleyicisi. Harness NG API'sinden
// POST /pipeline/api/pipelines/execution/summary (page 0, size 20; hesap,
// kuruluş, proje ve isteğe bağlı boru hattı kimliği) ile son yürütmeler
// okunur. Boru hattı kimliği verilirse yalnız onun en yeni biten yürütmesine,
// verilmezse projedeki her boru hattının en yeni biten yürütmesine bakılır.
// Failed, Errored, Expired ve ApprovalRejected çalışmıyor; Aborted ve
// AbortedByFreeze aborted_down kapalıyken geçilir. Success ve IgnoreFailed
// başarılı; süren ve bekleyen yürütmeler geçilir. Dal süzgeci CI
// yürütmelerinin dalına (moduleInfo.ci.branch) bakar. max_age_h > 0 ise en yeni
// biten yürütme o kadar saatten eskiyse bayat. Kimlik: API anahtarı
// (x-api-key, proje görüntüleme izni yeter). Yalnız okunur.

type HarnessPipelineConfig struct {
	URL         string `json:"url"`
	Account     string `json:"account"`
	Org         string `json:"org"`
	Project     string `json:"project"`
	Pipeline    string `json:"pipeline,omitempty"`
	Branch      string `json:"branch,omitempty"`
	Token       string `json:"token"`
	MaxAgeH     int    `json:"max_age_h"`
	AbortedDown bool   `json:"aborted_down"`
	IgnoreTLS   bool   `json:"ignore_tls"`
}

type harnessPipelineChecker struct{}

func init() { Register("harness_pipeline", harnessPipelineChecker{}) }

const harnessDefaultURL = "https://app.harness.io"

var (
	harnessAccountRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	harnessIDRe      = regexp.MustCompile(`^[A-Za-z0-9_$]{1,128}$`)
)

// harnessFromUI arayüz adresinden (…/ng/account/<a>/…/orgs/<o>/projects/<p>/pipelines/<b>/…)
// kimlikleri çıkarır; ok yalnız "account" bulunduysa.
func harnessFromUI(parts []string) (acc, org, proj, pipe string, ok bool) {
	for i := 0; i+1 < len(parts); i++ {
		switch parts[i] {
		case "account":
			acc, ok = parts[i+1], true
		case "orgs":
			org = parts[i+1]
		case "projects":
			proj = parts[i+1]
		case "pipelines":
			pipe = parts[i+1]
		}
	}
	return
}

func (harnessPipelineChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c HarnessPipelineConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimSpace(c.URL)
	if c.URL == "" {
		c.URL = harnessDefaultURL
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Harness adresi http:// ya da https:// ile başlamalı")
	}
	if u.User != nil {
		return nil, invalid("Harness adresinde kimlik olmamalı")
	}
	// Tarayıcıdan yapıştırılan arayüz adresi (…/ng/account/… ya da …/ng/#/account/…):
	// kimlikler alınır, kök adres kalır; kurulu sürümde API /gateway altındadır.
	if i := strings.Index(u.Path+"/", "/ng/"); i >= 0 {
		parts := strings.Split(strings.Trim(u.Path[i:]+"/"+strings.TrimPrefix(u.Fragment, "/"), "/"), "/")
		acc, org, proj, pipe, ok := harnessFromUI(parts)
		if !ok {
			return nil, invalid("Harness arayüz adresinde hesap kimliği bulunamadı")
		}
		fill := func(dst *string, v string) {
			if strings.TrimSpace(*dst) == "" {
				*dst = v
			}
		}
		fill(&c.Account, acc)
		fill(&c.Org, org)
		fill(&c.Project, proj)
		if pipe != "-1" {
			fill(&c.Pipeline, pipe)
		}
		u.Path = u.Path[:i]
		if h := strings.ToLower(u.Hostname()); h != "harness.io" && !strings.HasSuffix(h, ".harness.io") {
			u.Path += "/gateway"
		}
		u.RawQuery, u.Fragment = "", ""
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return nil, invalid("Harness adresinde sorgu olmamalı")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	c.URL = u.String()
	c.Account, c.Org, c.Project = strings.TrimSpace(c.Account), strings.TrimSpace(c.Org), strings.TrimSpace(c.Project)
	c.Pipeline = strings.TrimSpace(c.Pipeline)
	if !harnessAccountRe.MatchString(c.Account) {
		return nil, invalid("Harness hesap kimliği gerekli (yalnız harf, rakam, tire ve alt çizgi)")
	}
	if !harnessIDRe.MatchString(c.Org) || !harnessIDRe.MatchString(c.Project) {
		return nil, invalid("Harness kuruluş ve proje kimliği gerekli (yalnız harf, rakam, alt çizgi ve $)")
	}
	if c.Pipeline != "" && !harnessIDRe.MatchString(c.Pipeline) {
		return nil, invalid("Harness boru hattı kimliği yalnız harf, rakam, alt çizgi ve $ içerebilir")
	}
	c.Branch = strings.TrimSpace(c.Branch)
	if len(c.Branch) > 255 || strings.ContainsAny(c.Branch, " \t\r\n") {
		return nil, invalid("Dal adı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Harness API anahtarı gerekli")
	}
	if len(c.Token) > 4000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Harness API anahtarı geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (harnessPipelineChecker) Target(raw json.RawMessage) string {
	var c HarnessPipelineConfig
	json.Unmarshal(raw, &c)
	t := c.URL + " " + c.Org + "/" + c.Project
	if c.Pipeline != "" {
		t += "/" + c.Pipeline
	}
	if c.Branch != "" {
		t += " (" + c.Branch + ")"
	}
	return t
}

type harnessExec struct {
	PipelineIdentifier string `json:"pipelineIdentifier"`
	Name               string `json:"name"`
	RunSequence        int64  `json:"runSequence"`
	Status             string `json:"status"`
	StartTs            int64  `json:"startTs"`
	EndTs              int64  `json:"endTs"`
	ModuleInfo         struct {
		CI struct {
			Branch string `json:"branch"`
		} `json:"ci"`
	} `json:"moduleInfo"`
	ExecutionErrorInfo struct {
		Message string `json:"message"`
	} `json:"executionErrorInfo"`
	FailureInfo struct {
		Message string `json:"message"`
	} `json:"failureInfo"`
}

func (e harnessExec) when() int64 {
	if e.EndTs > 0 {
		return e.EndTs
	}
	return e.StartTs
}

func (e harnessExec) label() string {
	if strings.TrimSpace(e.Name) != "" {
		return e.Name
	}
	return e.PipelineIdentifier
}

func (e harnessExec) cause() string {
	msg := e.ExecutionErrorInfo.Message
	if strings.TrimSpace(msg) == "" {
		msg = e.FailureInfo.Message
	}
	return truncate(strings.TrimSpace(strings.SplitN(strings.TrimSpace(msg), "\n", 2)[0]), 160)
}

// harnessStatus durumu sınıflar: "ok", "bad", "aborted" ya da "" (süren/bekleyen).
func harnessStatus(s string) string {
	switch strings.ToUpper(strings.ReplaceAll(s, "_", "")) {
	case "SUCCESS", "SUCCEEDED", "IGNOREFAILED":
		return "ok"
	case "FAILED", "ERRORED", "EXPIRED", "APPROVALREJECTED":
		return "bad"
	case "ABORTED", "ABORTEDBYFREEZE":
		return "aborted"
	}
	return ""
}

// harnessVerdict yürütmeleri değerlendirir (saf). Sıra önemsiz: yeni önce sıralanır.
func harnessVerdict(execs []harnessExec, c HarnessPipelineConfig, now time.Time) (bool, string) {
	by := map[string][]harnessExec{}
	var order []string
	for _, e := range execs {
		if c.Pipeline != "" && e.PipelineIdentifier != c.Pipeline {
			continue
		}
		if c.Branch != "" && e.ModuleInfo.CI.Branch != c.Branch {
			continue
		}
		if _, ok := by[e.PipelineIdentifier]; !ok {
			order = append(order, e.PipelineIdentifier)
		}
		by[e.PipelineIdentifier] = append(by[e.PipelineIdentifier], e)
	}
	ago := func(ms int64) string {
		if ms <= 0 {
			return ghAgo(0)
		}
		d := now.Sub(time.UnixMilli(ms))
		if d < 0 {
			d = 0
		}
		return ghAgo(d)
	}
	var newest int64
	var newestName, firstBad string
	var bad []string
	seen := 0
	for _, id := range order {
		list := by[id]
		for i := 1; i < len(list); i++ {
			for j := i; j > 0 && list[j].when() > list[j-1].when(); j-- {
				list[j], list[j-1] = list[j-1], list[j]
			}
		}
		for _, e := range list {
			st := harnessStatus(e.Status)
			if st == "" || (st == "aborted" && !c.AbortedDown) {
				continue
			}
			seen++
			if e.when() > newest {
				newest, newestName = e.when(), e.label()
			}
			if st == "ok" {
				break
			}
			if firstBad == "" {
				switch {
				case st == "aborted":
					firstBad = fmt.Sprintf("Harness: %s #%d iptal edildi, %s önce", e.label(), e.RunSequence, ago(e.when()))
				case e.cause() != "":
					firstBad = fmt.Sprintf("Harness: %s #%d başarısız (%s: %s), %s önce", e.label(), e.RunSequence, e.Status, e.cause(), ago(e.when()))
				default:
					firstBad = fmt.Sprintf("Harness: %s #%d başarısız (%s), %s önce", e.label(), e.RunSequence, e.Status, ago(e.when()))
				}
			}
			bad = append(bad, e.label())
			break
		}
	}
	if seen == 0 {
		if c.Pipeline != "" {
			return false, fmt.Sprintf("Harness: %s için biten yürütme yok", c.Pipeline)
		}
		return false, fmt.Sprintf("Harness: %s projesinde biten yürütme yok", c.Project)
	}
	if len(bad) == 1 {
		return false, firstBad
	}
	if len(bad) > 1 {
		shown := bad
		if len(shown) > 5 {
			shown = shown[:5]
		}
		return false, fmt.Sprintf("Harness: %d boru hattı başarısız: %s", len(bad), strings.Join(shown, ", "))
	}
	if c.MaxAgeH > 0 && newest > 0 && now.Sub(time.UnixMilli(newest)) > time.Duration(c.MaxAgeH)*time.Hour {
		return false, fmt.Sprintf("Harness: %s son yürütme %s önce, en fazla %d sa olmalı", newestName, ago(newest), c.MaxAgeH)
	}
	if len(order) == 1 {
		return true, fmt.Sprintf("Harness: %s başarılı, %s önce", newestName, ago(newest))
	}
	return true, fmt.Sprintf("Harness: %d boru hattı başarılı, en yenisi %s önce", len(order), ago(newest))
}

func (harnessPipelineChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c HarnessPipelineConfig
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
	q := url.Values{
		"accountIdentifier": {c.Account}, "orgIdentifier": {c.Org}, "projectIdentifier": {c.Project},
		"page": {"0"}, "size": {"20"}, "sort": {"startTs,DESC"},
	}
	if c.Pipeline != "" {
		q.Set("pipelineIdentifier", c.Pipeline)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/pipeline/api/pipelines/execution/summary?"+q.Encode(),
		strings.NewReader(`{"filterType":"PipelineExecution"}`))
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", c.Token)
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	resp.Body.Close()
	var out struct {
		Status  string `json:"status"`
		Message string `json:"message"`
		Data    *struct {
			Content []harnessExec `json:"content"`
		} `json:"data"`
	}
	jsonOK := strings.HasPrefix(strings.TrimSpace(string(b)), "{") && json.Unmarshal(b, &out) == nil
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return res(false, "Harness yetki reddi (HTTP 401): API anahtarını denetleyin")
	case resp.StatusCode == http.StatusForbidden:
		return res(false, "Harness yetki reddi (HTTP 403): anahtarın bu projede boru hatlarını görme izni yok")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Harness yönlendirme döndürdü (HTTP %d): kurulu sürümde adresin sonuna /gateway ekleyin", resp.StatusCode))
	case resp.StatusCode != http.StatusOK && jsonOK && strings.TrimSpace(out.Message) != "":
		return res(false, fmt.Sprintf("Harness hatası (HTTP %d): %s", resp.StatusCode, truncate(strings.SplitN(strings.TrimSpace(out.Message), "\n", 2)[0], 160)))
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "Harness: API adresi bulunamadı (kurulu sürümde adres /gateway ile bitmeli)")
	}
	if resp.StatusCode != http.StatusOK || !jsonOK || out.Data == nil {
		return res(false, fmt.Sprintf("Yanıt Harness API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	up, msg := harnessVerdict(out.Data.Content, c, time.Now())
	return res(up, msg)
}
