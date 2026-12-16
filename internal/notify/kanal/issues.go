package kanal

// İş takip kanalları (ÜRÜN-64): GitHub Issues ve Jira. Sorun başlayınca
// kayıt açılır, aynı sorunun sonraki bildirimleri (hatırlatma) açık kayda
// yorum olarak düşer, düzelince yorum + kapatma yapılır. Durum panelde
// tutulmaz: açık kayıt, olay anahtarından (AlertKey) türeyen işaretle
// (GitHub: gövdedeki gizli yorum, Jira: etiket) bulunur.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/brand"
)

// issueLabel her kayda konan sabit etiket (arama süzgeci).
const issueLabel = "bekci"

// issueMarker olay anahtarının kısa özeti; GitHub gövdesinde ve Jira
// etiketinde aynı değer kullanılır.
func issueMarker(ev Event) string {
	h := sha256.Sum256([]byte(ev.AlertKey()))
	return "bekci-" + hex.EncodeToString(h[:8])
}

// issueRelevant sorun ya da düzelme olayı mı (diğerleri kayıt açmaz).
func issueRelevant(ev Event) bool { return ev.IsProblem() || ev.IsRecovery() }

func issueBody(ev Event) string {
	b := ev.Body()
	if u := ev.DetailURL(); u != "" && !strings.Contains(b, u) {
		b += "\n\n" + u
	}
	return b
}

func trimRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func splitLabels(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" && !strings.EqualFold(p, issueLabel) && len(out) < 10 {
			out = append(out, p)
		}
	}
	return out
}

// GitHub ---------------------------------------------------------------------

var githubAPIDefault = "https://api.github.com"

var githubRepoRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}/[A-Za-z0-9_.-]{1,100}$`)

func init() { Register("github", github{}) }

type githubConfig struct {
	Repo   string `json:"repo"`    // sahip/depo
	Token  string `json:"token"`   // ince ayarlı belirteç: Issues okuma+yazma
	Labels string `json:"labels"`  // virgülle ek etiketler
	APIURL string `json:"api_url"` // GitHub Enterprise: https://ghe.example.com/api/v3
}

type github struct{}

func (github) Secrets() []string { return []string{"token"} }

func (github) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c githubConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Repo = strings.Trim(strings.TrimSpace(c.Repo), "/")
	c.Token = strings.TrimSpace(c.Token)
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if err := required("Depo", c.Repo); err != nil {
		return nil, err
	}
	if !githubRepoRe.MatchString(c.Repo) {
		return nil, invalid("Depo sahip/ad biçiminde olmalı")
	}
	if err := required("Belirteç", c.Token); err != nil {
		return nil, err
	}
	if c.APIURL != "" {
		if err := validURL("API adresi", c.APIURL); err != nil {
			return nil, err
		}
	}
	c.Labels = strings.Join(splitLabels(c.Labels), ", ")
	return encode(c), nil
}

func (c githubConfig) base() string {
	if c.APIURL != "" {
		return c.APIURL
	}
	return githubAPIDefault
}

func (c githubConfig) headers() map[string]string {
	return map[string]string{
		"Authorization":        "Bearer " + c.Token,
		"Accept":               "application/vnd.github+json",
		"X-GitHub-Api-Version": "2022-11-28",
	}
}

func (c githubConfig) do(ctx context.Context, method, path string, payload any, out any) error {
	h := c.headers()
	var body *bytes.Reader
	if payload != nil {
		body = bytes.NewReader(encode(payload))
		h["Content-Type"] = "application/json"
	} else {
		body = bytes.NewReader(nil)
	}
	return doRequestOut(ctx, method, c.base()+path, body, h, out)
}

// openIssue işaretli açık kaydın numarası (yoksa 0).
func (c githubConfig) openIssue(ctx context.Context, marker string) (int, error) {
	var list []struct {
		Number int    `json:"number"`
		Body   string `json:"body"`
	}
	q := url.Values{"state": {"open"}, "labels": {issueLabel}, "per_page": {"100"}}
	if err := c.do(ctx, http.MethodGet, "/repos/"+c.Repo+"/issues?"+q.Encode(), nil, &list); err != nil {
		return 0, err
	}
	tag := "<!-- " + marker + " -->"
	for _, it := range list {
		if strings.Contains(it.Body, tag) {
			return it.Number, nil
		}
	}
	return 0, nil
}

func (github) Send(ctx context.Context, raw json.RawMessage, ev Event) error {
	var c githubConfig
	json.Unmarshal(raw, &c)
	if ev.Kind == KindTest {
		// Test kayıt açmaz: depoya erişim denetlenir.
		return c.do(ctx, http.MethodGet, "/repos/"+c.Repo, nil, nil)
	}
	if !issueRelevant(ev) {
		return nil
	}
	marker := issueMarker(ev)
	num, err := c.openIssue(ctx, marker)
	if err != nil {
		return err
	}
	text := "**" + ev.Title() + "**\n\n" + issueBody(ev)
	if ev.IsRecovery() {
		if num == 0 {
			return nil
		}
		if err := c.do(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/issues/%d/comments", c.Repo, num), map[string]string{"body": text}, nil); err != nil {
			return err
		}
		return c.do(ctx, http.MethodPatch, fmt.Sprintf("/repos/%s/issues/%d", c.Repo, num), map[string]string{"state": "closed", "state_reason": "completed"}, nil)
	}
	if num != 0 {
		return c.do(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/issues/%d/comments", c.Repo, num), map[string]string{"body": text}, nil)
	}
	labels := append([]string{issueLabel}, splitLabels(c.Labels)...)
	payload := map[string]any{
		"title":  trimRunes(ev.Title(), 250),
		"body":   issueBody(ev) + "\n\n<!-- " + marker + " -->\n_" + brand.Name + "_",
		"labels": labels,
	}
	return c.do(ctx, http.MethodPost, "/repos/"+c.Repo+"/issues", payload, nil)
}

// Jira -----------------------------------------------------------------------

var jiraProjectRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,49}$`)

func init() { Register("jira", jira{}) }

type jiraConfig struct {
	BaseURL   string `json:"base_url"`   // https://firma.atlassian.net
	Email     string `json:"email"`      // Cloud: hesap e-postası; boşsa belirteç Bearer (Data Center PAT)
	APIToken  string `json:"api_token"`  // Cloud API belirteci ya da PAT
	Project   string `json:"project"`    // proje anahtarı (OPS)
	IssueType string `json:"issue_type"` // varsayılan Task
	Labels    string `json:"labels"`
}

type jira struct{}

func (jira) Secrets() []string { return []string{"api_token"} }

func basicAuth(user, pass string) string {
	return base64.StdEncoding.EncodeToString([]byte(user + ":" + pass))
}

func (jira) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c jiraConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.BaseURL = strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	c.Email = strings.TrimSpace(c.Email)
	c.APIToken = strings.TrimSpace(c.APIToken)
	c.Project = strings.ToUpper(strings.TrimSpace(c.Project))
	c.IssueType = strings.TrimSpace(c.IssueType)
	if err := required("Jira adresi", c.BaseURL); err != nil {
		return nil, err
	}
	if err := validURL("Jira adresi", c.BaseURL); err != nil {
		return nil, err
	}
	if err := required("API belirteci", c.APIToken); err != nil {
		return nil, err
	}
	if !jiraProjectRe.MatchString(c.Project) {
		return nil, invalid("Proje anahtarı büyük harf ve rakamdan oluşmalı (ör. OPS)")
	}
	if c.IssueType == "" {
		c.IssueType = "Task"
	}
	if len(c.IssueType) > 60 {
		return nil, invalid("Kayıt türü çok uzun")
	}
	// Jira etiketinde boşluk olamaz.
	var ls []string
	for _, l := range splitLabels(c.Labels) {
		ls = append(ls, strings.ReplaceAll(l, " ", "-"))
	}
	c.Labels = strings.Join(ls, ", ")
	return encode(c), nil
}

func (c jiraConfig) headers() map[string]string {
	h := map[string]string{"Accept": "application/json"}
	if c.Email != "" {
		h["Authorization"] = "Basic " + basicAuth(c.Email, c.APIToken)
	} else {
		h["Authorization"] = "Bearer " + c.APIToken
	}
	return h
}

func (c jiraConfig) do(ctx context.Context, method, path string, payload any, out any) error {
	h := c.headers()
	body := bytes.NewReader(nil)
	if payload != nil {
		body = bytes.NewReader(encode(payload))
		h["Content-Type"] = "application/json"
	}
	return doRequestOut(ctx, method, c.BaseURL+path, body, h, out)
}

// openIssue işaret etiketli, bitmemiş kaydın anahtarı (yoksa "").
// Cloud yeni arama ucunu (/search/jql), Data Center eskisini (/search) kullanır.
func (c jiraConfig) openIssue(ctx context.Context, marker string) (string, error) {
	jql := fmt.Sprintf(`project = "%s" AND labels = "%s" AND statusCategory != Done ORDER BY created DESC`, c.Project, marker)
	q := url.Values{"jql": {jql}, "fields": {"key"}, "maxResults": {"1"}}
	var res struct {
		Issues []struct {
			Key string `json:"key"`
		} `json:"issues"`
	}
	err := c.do(ctx, http.MethodGet, "/rest/api/2/search/jql?"+q.Encode(), nil, &res)
	if err != nil && strings.HasPrefix(err.Error(), "HTTP 404") {
		err = c.do(ctx, http.MethodGet, "/rest/api/2/search?"+q.Encode(), nil, &res)
	}
	if err != nil {
		return "", err
	}
	if len(res.Issues) == 0 {
		return "", nil
	}
	return res.Issues[0].Key, nil
}

// close "done" kategorisine giden ilk geçişi uygular; iş akışında yoksa
// kayıt açık kalır (yorum yine yazılmıştır).
func (c jiraConfig) close(ctx context.Context, key string) error {
	var res struct {
		Transitions []struct {
			ID string `json:"id"`
			To struct {
				StatusCategory struct {
					Key string `json:"key"`
				} `json:"statusCategory"`
			} `json:"to"`
		} `json:"transitions"`
	}
	path := "/rest/api/2/issue/" + url.PathEscape(key) + "/transitions"
	if err := c.do(ctx, http.MethodGet, path, nil, &res); err != nil {
		return err
	}
	for _, t := range res.Transitions {
		if t.To.StatusCategory.Key == "done" {
			return c.do(ctx, http.MethodPost, path, map[string]any{"transition": map[string]string{"id": t.ID}}, nil)
		}
	}
	return nil
}

func (jira) Send(ctx context.Context, raw json.RawMessage, ev Event) error {
	var c jiraConfig
	json.Unmarshal(raw, &c)
	if ev.Kind == KindTest {
		return c.do(ctx, http.MethodGet, "/rest/api/2/project/"+url.PathEscape(c.Project), nil, nil)
	}
	if !issueRelevant(ev) {
		return nil
	}
	marker := issueMarker(ev)
	key, err := c.openIssue(ctx, marker)
	if err != nil {
		return err
	}
	text := ev.Title() + "\n\n" + issueBody(ev)
	comment := func() error {
		return c.do(ctx, http.MethodPost, "/rest/api/2/issue/"+url.PathEscape(key)+"/comment", map[string]string{"body": text}, nil)
	}
	if ev.IsRecovery() {
		if key == "" {
			return nil
		}
		if err := comment(); err != nil {
			return err
		}
		return c.close(ctx, key)
	}
	if key != "" {
		return comment()
	}
	labels := []string{issueLabel, marker}
	for _, l := range splitLabels(c.Labels) {
		labels = append(labels, l)
	}
	payload := map[string]any{"fields": map[string]any{
		"project":     map[string]string{"key": c.Project},
		"summary":     trimRunes(strings.ReplaceAll(ev.Title(), "\n", " "), 250),
		"description": issueBody(ev),
		"issuetype":   map[string]string{"name": c.IssueType},
		"labels":      labels,
	}}
	return c.do(ctx, http.MethodPost, "/rest/api/2/issue", payload, nil)
}
