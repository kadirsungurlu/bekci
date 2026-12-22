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

// Buildkite derleme sonucu izleyicisi. GET {api}/v2/organizations/{org}/
// pipelines/{pipeline}/builds?per_page=30[&branch=] (Bearer, read_builds
// kapsamı) ile son derlemeler okunur (yeni önce). Biten ilk derleme
// değerlendirilir: failed çalışmıyor; canceled_down açıkken iptal edilen
// (canceled) da hata, kapalıyken geçilir. Süren (running, failing,
// scheduled, canceling), onay bekleyen (blocked) ve atlanan derlemeler
// beklenmez. Çekme isteği derlemeleri sayılmaz. max_age_h > 0 ise son derleme
// o kadar saatten eskiyse bayat. Belirteç zorunlu. Yalnız okunur;
// yönlendirme izlenmez.

type BuildkiteBuildConfig struct {
	APIURL       string `json:"api_url"`
	Org          string `json:"org"`
	Pipeline     string `json:"pipeline"`
	Branch       string `json:"branch,omitempty"`
	Token        string `json:"token"`
	MaxAgeH      int    `json:"max_age_h"`
	CanceledDown bool   `json:"canceled_down"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type buildkiteBuildChecker struct{}

func init() { Register("buildkite_build", buildkiteBuildChecker{}) }

func (buildkiteBuildChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c BuildkiteBuildConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	c.APIURL = strings.TrimRight(strings.TrimSuffix(c.APIURL, "/v2"), "/")
	if c.APIURL == "" {
		c.APIURL = buildkiteAPIDefault
	}
	u, err := url.Parse(c.APIURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Buildkite API adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Org = strings.TrimSpace(c.Org)
	p := strings.TrimSpace(c.Pipeline)
	// https://buildkite.com/<kuruluş>/<boru hattı>[/builds/N] yapıştırılırsa
	// kuruluş ve boru hattı adresten alınır.
	if strings.Contains(p, "://") {
		if pu, err := url.Parse(p); err == nil {
			parts := strings.Split(strings.Trim(pu.Path, "/"), "/")
			if len(parts) >= 2 {
				if c.Org == "" {
					c.Org = parts[0]
				}
				p = parts[1]
			}
		}
	}
	if !buildkiteSlugOK(c.Org) {
		return nil, invalid("Buildkite kuruluş kısa adı geçersiz")
	}
	c.Pipeline = strings.Trim(p, "/")
	if c.Pipeline == "" {
		return nil, invalid("Buildkite boru hattı kısa adı gerekli")
	}
	if !buildkiteSlugOK(c.Pipeline) {
		return nil, invalid("Buildkite boru hattı kısa adı geçersiz")
	}
	c.Branch = strings.TrimSpace(c.Branch)
	if len(c.Branch) > 255 || strings.ContainsAny(c.Branch, " \r\n\t") {
		return nil, invalid("Dal adı geçersiz")
	}
	c.Token = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.Token), "Bearer "))
	if c.Token == "" {
		return nil, invalid("Buildkite API belirteci gerekli")
	}
	if len(c.Token) > 300 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Buildkite API belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (buildkiteBuildChecker) Target(raw json.RawMessage) string {
	var c BuildkiteBuildConfig
	json.Unmarshal(raw, &c)
	return c.Org + "/" + c.Pipeline
}

type buildkiteBuild struct {
	Number      int64           `json:"number"`
	State       string          `json:"state"`
	Branch      string          `json:"branch"`
	Message     string          `json:"message"`
	FinishedAt  *time.Time      `json:"finished_at"`
	PullRequest json.RawMessage `json:"pull_request"`
}

// buildkiteBuildVerdict derlemeleri değerlendirir (saf; yeni önce).
func buildkiteBuildVerdict(bs []buildkiteBuild, c BuildkiteBuildConfig, now time.Time) (bool, string) {
	name := c.Org + "/" + c.Pipeline
	if c.Branch != "" {
		name += " (" + c.Branch + ")"
	}
	for _, b := range bs {
		if pr := strings.TrimSpace(string(b.PullRequest)); pr != "" && pr != "null" {
			continue
		}
		if c.Branch != "" && b.Branch != c.Branch {
			continue
		}
		st := strings.ToLower(b.State)
		bad := false
		switch st {
		case "passed":
		case "failed":
			bad = true
		case "canceled", "cancelled":
			if !c.CanceledDown {
				continue
			}
			bad = true
		default: // süren, onay bekleyen, atlanan, çalışmayan
			continue
		}
		var age time.Duration
		if b.FinishedAt != nil && !b.FinishedAt.IsZero() {
			if age = now.Sub(*b.FinishedAt); age < 0 {
				age = 0
			}
		}
		if bad {
			msg := strings.TrimSpace(strings.SplitN(b.Message, "\n", 2)[0])
			if len([]rune(msg)) > 100 {
				msg = string([]rune(msg)[:100]) + "..."
			}
			if msg == "" {
				return false, fmt.Sprintf("Buildkite: %s #%d başarısız: %s, %s önce", name, b.Number, st, ghAgo(age))
			}
			return false, fmt.Sprintf("Buildkite: %s #%d başarısız: %s, %s önce: %s", name, b.Number, st, ghAgo(age), msg)
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Buildkite: %s #%d son derleme %s önce, en fazla %d sa olmalı", name, b.Number, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Buildkite: %s #%d sonuç %s, %s önce", name, b.Number, st, ghAgo(age))
	}
	return false, fmt.Sprintf("Buildkite: %s için biten derleme yok", name)
}

func (buildkiteBuildChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c BuildkiteBuildConfig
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
	q := url.Values{"per_page": {"30"}}
	if c.Branch != "" {
		q.Set("branch", c.Branch)
	}
	u := c.APIURL + "/v2/organizations/" + url.PathEscape(c.Org) + "/pipelines/" + url.PathEscape(c.Pipeline) + "/builds?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Token)
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return res(false, "Buildkite API belirteci reddedildi (HTTP 401)")
	case resp.StatusCode == http.StatusForbidden:
		return res(false, "Buildkite erişim reddi (HTTP 403): belirteçte read_builds kapsamı ve kuruluş erişimi olmalı")
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "Buildkite: boru hattı bulunamadı (kuruluş ve boru hattı kısa adını denetleyin)")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Buildkite yönlendirme döndürdü (HTTP %d): API adresini denetleyin", resp.StatusCode))
	case resp.StatusCode != http.StatusOK:
		return res(false, fmt.Sprintf("Yanıt Buildkite API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var bs []buildkiteBuild
	if json.Unmarshal(b, &bs) != nil {
		return res(false, fmt.Sprintf("Yanıt Buildkite API'si gibi görünmüyor (HTTP %d)", 200))
	}
	up, m := buildkiteBuildVerdict(bs, c, time.Now())
	return res(up, m)
}
