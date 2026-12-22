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
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Buddy.Works boru hattı sonucu izleyicisi.
// GET {api}/workspaces/{ws}/projects/{proje}/pipelines/{id}/executions
// ?per_page=30 ile boru hattının son çalıştırmaları okunur (yeni önce). Biten
// ilk çalıştırma değerlendirilir: SUCCESSFUL başarılı, FAILED çalışmıyor;
// TERMINATED (durdurulan) terminated_down açıksa çalışmıyor, değilse geçilir;
// süren (INPROGRESS, ENQUEUED, INITIAL, TERMINATING) ve NOT_EXECUTED / SKIPPED
// geçilir. Dal verilirse yalnız o dalın çalıştırmaları. max_age_h > 0 ise son
// çalıştırma o kadar saatten eskiyse bayat. Kimlik: kişisel erişim belirteci
// (Bearer, EXECUTION_INFO kapsamı). Yalnız okunur; yönlendirme izlenmez.

const buddyAPIDefault = "https://api.buddy.works"

var (
	buddyNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,199}$`)
	buddyIDRe   = regexp.MustCompile(`^[0-9]{1,12}$`)
)

type BuddyPipelineConfig struct {
	APIURL         string `json:"api_url"`
	Workspace      string `json:"workspace"`
	Project        string `json:"project"`
	Pipeline       string `json:"pipeline"`
	Branch         string `json:"branch,omitempty"`
	Token          string `json:"token"`
	TerminatedDown bool   `json:"terminated_down"`
	MaxAgeH        int    `json:"max_age_h"`
	IgnoreTLS      bool   `json:"ignore_tls"`
}

type buddyPipelineChecker struct{}

func init() { Register("buddy_pipeline", buddyPipelineChecker{}) }

// buddyFromURL https://app.buddy.works/{ws}/{proje}/pipelines/pipeline/{id}
// biçimindeki tarayıcı adresinden çalışma alanı, proje ve kimliği ayıklar.
func buddyFromURL(s string) (ws, project, id string, ok bool) {
	u, err := url.Parse(s)
	if err != nil {
		return "", "", "", false
	}
	p := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i := 2; i+2 < len(p); i++ {
		if p[i] == "pipelines" && p[i+1] == "pipeline" && buddyIDRe.MatchString(p[i+2]) {
			return p[i-2], p[i-1], p[i+2], true
		}
	}
	return "", "", "", false
}

func (buddyPipelineChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c BuddyPipelineConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if i := strings.Index(c.APIURL, "/workspaces"); i > 0 {
		c.APIURL = strings.TrimRight(c.APIURL[:i], "/")
	}
	if c.APIURL == "" {
		c.APIURL = buddyAPIDefault
	}
	u, err := url.Parse(c.APIURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Buddy API adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Pipeline = strings.TrimSpace(c.Pipeline)
	if strings.Contains(c.Pipeline, "://") {
		if ws, pr, id, ok := buddyFromURL(c.Pipeline); ok {
			c.Pipeline = id
			if strings.TrimSpace(c.Workspace) == "" {
				c.Workspace = ws
			}
			if strings.TrimSpace(c.Project) == "" {
				c.Project = pr
			}
		}
	}
	c.Workspace = strings.TrimSpace(c.Workspace)
	c.Project = strings.TrimSpace(c.Project)
	if c.Workspace == "" || !buddyNameRe.MatchString(c.Workspace) {
		return nil, invalid("Buddy çalışma alanı adı geçersiz")
	}
	if c.Project == "" || !buddyNameRe.MatchString(c.Project) {
		return nil, invalid("Buddy proje adı geçersiz")
	}
	if !buddyIDRe.MatchString(c.Pipeline) {
		return nil, invalid("Buddy boru hattı kimliği sayı olmalı")
	}
	c.Branch = strings.TrimSpace(c.Branch)
	if len(c.Branch) > 255 || strings.ContainsAny(c.Branch, " ?#\r\n\t") {
		return nil, invalid("Dal adı geçersiz")
	}
	c.Token = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.Token), "Bearer "))
	if c.Token == "" {
		return nil, invalid("Buddy erişim belirteci gerekli")
	}
	if len(c.Token) > 500 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Buddy erişim belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (buddyPipelineChecker) Target(raw json.RawMessage) string {
	var c BuddyPipelineConfig
	json.Unmarshal(raw, &c)
	s := c.Workspace + "/" + c.Project + " #" + c.Pipeline
	if c.Branch != "" {
		s += " (" + c.Branch + ")"
	}
	return s
}

type buddyExecution struct {
	ID         int64  `json:"id"`
	Status     string `json:"status"`
	FinishDate string `json:"finish_date"`
	Comment    string `json:"comment"`
	Branch     *struct {
		Name string `json:"name"`
	} `json:"branch"`
	ToRevision *struct {
		Message string `json:"message"`
	} `json:"to_revision"`
}

// buddyPipelineVerdict çalıştırmaları değerlendirir (saf; yeni önce).
func buddyPipelineVerdict(es []buddyExecution, c BuddyPipelineConfig, now time.Time) (bool, string) {
	name := c.Project + " #" + c.Pipeline
	if c.Branch != "" {
		name += " (" + c.Branch + ")"
	}
	for _, e := range es {
		if c.Branch != "" && (e.Branch == nil || e.Branch.Name != c.Branch) {
			continue
		}
		st := strings.ToUpper(e.Status)
		if st != "SUCCESSFUL" && st != "FAILED" && !(st == "TERMINATED" && c.TerminatedDown) {
			continue // süren, durdurulan, çalıştırılmayan
		}
		var age time.Duration
		if t, err := time.Parse(time.RFC3339Nano, e.FinishDate); err == nil {
			if age = now.Sub(t); age < 0 {
				age = 0
			}
		}
		if st == "TERMINATED" {
			return false, fmt.Sprintf("Buddy: %s çalıştırma %d durduruldu, %s önce", name, e.ID, ghAgo(age))
		}
		if st == "FAILED" {
			msg := ""
			if e.ToRevision != nil {
				msg = e.ToRevision.Message
			}
			if strings.TrimSpace(msg) == "" {
				msg = e.Comment
			}
			msg = strings.TrimSpace(strings.SplitN(strings.TrimSpace(msg), "\n", 2)[0])
			if len([]rune(msg)) > 100 {
				msg = string([]rune(msg)[:100]) + "..."
			}
			if msg == "" {
				return false, fmt.Sprintf("Buddy: %s çalıştırma %d başarısız, %s önce", name, e.ID, ghAgo(age))
			}
			return false, fmt.Sprintf("Buddy: %s çalıştırma %d başarısız, %s önce: %s", name, e.ID, ghAgo(age), msg)
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Buddy: %s son çalıştırma %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Buddy: %s çalıştırma %d başarılı, %s önce", name, e.ID, ghAgo(age))
	}
	return false, fmt.Sprintf("Buddy: %s için biten çalıştırma yok", name)
}

func (buddyPipelineChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c BuddyPipelineConfig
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
	path := c.APIURL + "/workspaces/" + url.PathEscape(c.Workspace) + "/projects/" + url.PathEscape(c.Project) +
		"/pipelines/" + url.PathEscape(c.Pipeline) + "/executions"
	q := url.Values{"per_page": {strconv.Itoa(30)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, path+"?"+q.Encode(), nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return res(false, "Buddy erişim belirteci reddedildi (HTTP 401)")
	case resp.StatusCode == http.StatusForbidden:
		return res(false, "Buddy erişim reddi (HTTP 403): belirteçte EXECUTION_INFO kapsamı ve projeye erişim olmalı")
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "Buddy: çalışma alanı, proje ya da boru hattı bulunamadı")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Buddy yönlendirme döndürdü (HTTP %d): API adresini denetleyin", resp.StatusCode))
	case resp.StatusCode != http.StatusOK:
		return res(false, fmt.Sprintf("Yanıt Buddy API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		Executions *[]buddyExecution `json:"executions"`
	}
	if json.Unmarshal(b, &out) != nil || out.Executions == nil {
		return res(false, fmt.Sprintf("Yanıt Buddy API'si gibi görünmüyor (HTTP %d)", 200))
	}
	up, m := buddyPipelineVerdict(*out.Executions, c, time.Now())
	return res(up, m)
}
