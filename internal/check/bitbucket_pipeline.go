package check

import (
	"context"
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

// Bitbucket Pipelines sonuç izleyicisi. GET /2.0/repositories/{çalışma
// alanı}/{depo}/pipelines?sort=-created_on ile son 50 çalışma okunur (yeni
// önce). Çekme isteği çalışmaları sayılmaz; dal verilirse yalnız o dala ait
// çalışmalar (sunucuda target.branch süzgeci + istemcide ref_name denetimi).
// Biten (COMPLETED) ilk çalışma değerlendirilir: FAILED/ERROR çalışmıyor;
// stopped_down açıkken durdurulan (STOPPED) da hata, kapalıyken geçilir;
// EXPIRED (zaman aşımına uğrayıp hiç başlamayan) geçilir. max_age_h > 0 ise
// son çalışma o kadar saatten eskiyse bayat. Kimlik: e-posta + API belirteci
// (Basic) ya da yalnız belirteç (depo/çalışma alanı erişim belirteci,
// Bearer); herkese açık depoda boş. Pipelines yalnız Bitbucket Cloud'da var;
// api_url yalnız vekil/deneme içindir. Yalnız okunur; yönlendirme izlenmez.

type BitbucketPipelineConfig struct {
	APIURL      string `json:"api_url,omitempty"`
	Repo        string `json:"repo"` // çalışma alanı/depo
	Branch      string `json:"branch,omitempty"`
	Username    string `json:"username,omitempty"`
	Token       string `json:"token,omitempty"`
	MaxAgeH     int    `json:"max_age_h"`
	StoppedDown bool   `json:"stopped_down"`
}

const bitbucketAPIDefault = "https://api.bitbucket.org"

type bitbucketPipelineChecker struct{}

func init() { Register("bitbucket_pipeline", bitbucketPipelineChecker{}) }

var bitbucketRepoRe = regexp.MustCompile(`^[A-Za-z0-9_.\-]{1,100}/[A-Za-z0-9_.\-]{1,100}$`)

func (bitbucketPipelineChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c BitbucketPipelineConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL == bitbucketAPIDefault {
		c.APIURL = ""
	}
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, invalid("Bitbucket API adresi http:// ya da https:// ile başlamalı")
		}
		if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
			return nil, invalid("Bitbucket API adresinde sorgu ya da kimlik olmamalı")
		}
	}
	r := strings.TrimSpace(c.Repo)
	// bitbucket.org/<çalışma alanı>/<depo>[/pipelines/...] adresi de kabul
	// edilir: yolun ilk iki parçası alınır.
	if strings.Contains(r, "://") || strings.HasPrefix(strings.ToLower(r), "bitbucket.org/") {
		if !strings.Contains(r, "://") {
			r = "https://" + r
		}
		if ru, err := url.Parse(r); err == nil {
			r = ru.Path
		}
		parts := strings.Split(strings.Trim(r, "/"), "/")
		if len(parts) > 2 {
			parts = parts[:2]
		}
		r = strings.Join(parts, "/")
	}
	r = strings.Trim(strings.TrimSuffix(strings.Trim(r, "/"), ".git"), "/")
	if r == "" {
		return nil, invalid("Depo adı gerekli (çalışma alanı/depo)")
	}
	if !bitbucketRepoRe.MatchString(r) || strings.Contains(r, "..") {
		return nil, invalid("Depo adı çalışma alanı/depo biçiminde olmalı")
	}
	c.Repo = r
	c.Branch = strings.TrimSpace(c.Branch)
	if len(c.Branch) > 255 || strings.ContainsAny(c.Branch, " \r\n\t") {
		return nil, invalid("Dal adı geçersiz")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 254 || strings.ContainsAny(c.Username, " \t\r\n:") {
		return nil, invalid("Bitbucket kullanıcı e-postası geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 1000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Bitbucket API belirteci geçersiz")
	}
	if c.Username != "" && c.Token == "" {
		return nil, invalid("E-posta girildiyse API belirteci de gerekli")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (bitbucketPipelineChecker) Target(raw json.RawMessage) string {
	var c BitbucketPipelineConfig
	json.Unmarshal(raw, &c)
	return "bitbucket.org/" + c.Repo
}

type bbPipeline struct {
	BuildNumber int64 `json:"build_number"`
	State       struct {
		Name   string `json:"name"` // PENDING, IN_PROGRESS, COMPLETED, PAUSED
		Result struct {
			Name string `json:"name"` // SUCCESSFUL, FAILED, ERROR, STOPPED, EXPIRED
		} `json:"result"`
	} `json:"state"`
	Target struct {
		Type    string `json:"type"` // pipeline_ref_target, pipeline_pullrequest_target, pipeline_commit_target
		RefName string `json:"ref_name"`
	} `json:"target"`
	CreatedOn   time.Time `json:"created_on"`
	CompletedOn time.Time `json:"completed_on"`
}

// bitbucketPipelineVerdict çalışmaları değerlendirir (saf; yeni önce).
func bitbucketPipelineVerdict(ps []bbPipeline, c BitbucketPipelineConfig, now time.Time) (bool, string) {
	name := c.Repo
	if c.Branch != "" {
		name += " (" + c.Branch + ")"
	}
	for _, p := range ps {
		if strings.Contains(p.Target.Type, "pullrequest") {
			continue
		}
		if c.Branch != "" && p.Target.RefName != c.Branch {
			continue
		}
		if !strings.EqualFold(p.State.Name, "COMPLETED") {
			continue
		}
		res := strings.ToUpper(p.State.Result.Name)
		bad := false
		switch res {
		case "SUCCESSFUL":
		case "FAILED", "ERROR":
			bad = true
		case "STOPPED":
			if !c.StoppedDown {
				continue
			}
			bad = true
		default: // EXPIRED ve bilinmeyenler
			continue
		}
		at := p.CompletedOn
		if at.IsZero() {
			at = p.CreatedOn
		}
		var age time.Duration
		if !at.IsZero() {
			if age = now.Sub(at); age < 0 {
				age = 0
			}
		}
		if bad {
			return false, fmt.Sprintf("Bitbucket: %s #%d başarısız: %s, %s önce", name, p.BuildNumber, res, ghAgo(age))
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Bitbucket: %s #%d son çalışma %s önce, en fazla %d sa olmalı", name, p.BuildNumber, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Bitbucket: %s #%d sonuç %s, %s önce", name, p.BuildNumber, res, ghAgo(age))
	}
	return false, fmt.Sprintf("Bitbucket: %s için biten çalışma yok", name)
}

func (bitbucketPipelineChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c BitbucketPipelineConfig
	json.Unmarshal(raw, &c)
	client := &http.Client{
		Transport: &http.Transport{
			Proxy:             http.ProxyFromEnvironment,
			DialContext:       netguard.DialContext,
			DisableKeepAlives: true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	start := time.Now()
	res := func(up bool, m string) Result {
		return Result{Up: up, PingMs: time.Since(start).Milliseconds(), Message: m}
	}
	base := c.APIURL
	if base == "" {
		base = bitbucketAPIDefault
	}
	q := url.Values{"sort": {"-created_on"}, "pagelen": {"50"}}
	if c.Branch != "" {
		q.Set("target.branch", c.Branch)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/2.0/repositories/"+c.Repo+"/pipelines/?"+q.Encode(), nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	switch {
	case c.Username != "" && c.Token != "":
		req.SetBasicAuth(c.Username, c.Token)
	case c.Token != "":
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		if c.Token == "" {
			return res(false, fmt.Sprintf("Bitbucket yetki reddi (HTTP %d): özel depo için API belirteci girin", resp.StatusCode))
		}
		return res(false, fmt.Sprintf("Bitbucket yetki reddi (HTTP %d): e-posta, API belirteci ve pipeline okuma iznini denetleyin", resp.StatusCode))
	case resp.StatusCode == http.StatusNotFound:
		if c.Token == "" {
			return res(false, "Bitbucket: depo bulunamadı, Pipelines kapalı ya da depo özel (API belirteci girin)")
		}
		return res(false, "Bitbucket: depo bulunamadı ya da Pipelines kapalı")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Bitbucket yönlendirme döndürdü (HTTP %d): adresi denetleyin", resp.StatusCode))
	}
	var page struct {
		Values *[]bbPipeline `json:"values"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &page) != nil || page.Values == nil {
		return res(false, fmt.Sprintf("Yanıt Bitbucket API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	up, msg := bitbucketPipelineVerdict(*page.Values, c, time.Now())
	return res(up, msg)
}
