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

// Travis CI derleme sonucu izleyicisi. API v3 ile
// GET /repo/{sahip%2Fad}/builds (Travis-API-Version: 3) deponun son
// derlemeleri okunur (yeni önce). Çekme isteği derlemeleri sayılmaz;
// dal verilirse yalnız o dalın derlemeleri. Biten ilk derleme
// değerlendirilir: failed/errored çalışmıyor; canceled_down açıkken iptal
// edilen (canceled) de hata, kapalıyken geçilir. max_age_h > 0 ise son
// derleme o kadar saatten eskiyse bayat. API adresi boşsa travis-ci.com
// (api.travis-ci.com); Enterprise'da https://travis.example.com/api.
// Belirteç isteğe bağlı (herkese açık depo), "Authorization: token ...".
// Yalnız okunur; yönlendirme izlenmez.

type TravisBuildConfig struct {
	URL          string `json:"url,omitempty"`
	Repo         string `json:"repo"` // sahip/ad
	Branch       string `json:"branch,omitempty"`
	Token        string `json:"token,omitempty"`
	MaxAgeH      int    `json:"max_age_h"`
	CanceledDown bool   `json:"canceled_down"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type travisBuildChecker struct{}

func init() { Register("travis_build", travisBuildChecker{}) }

const travisDefaultAPI = "https://api.travis-ci.com"

var travisProviders = map[string]bool{"github": true, "gitlab": true, "bitbucket": true, "assembla": true}

func (travisBuildChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c TravisBuildConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		c.URL = travisDefaultAPI
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Travis CI API adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Travis CI API adresinde sorgu ya da kimlik olmamalı")
	}
	// Web arayüzü adresi verilirse API adresine çevrilir.
	switch strings.ToLower(u.Hostname()) {
	case "travis-ci.com", "app.travis-ci.com", "www.travis-ci.com":
		c.URL = travisDefaultAPI
	}
	r := strings.TrimSpace(c.Repo)
	// Arayüzden kopyalanan https://app.travis-ci.com/github/sahip/ad[/builds/1]
	// adresi de kabul edilir: sağlayıcı parçası atılır, sonraki iki parça alınır.
	if strings.Contains(r, "://") {
		if ru, err := url.Parse(r); err == nil {
			r = ru.Path
		}
		parts := strings.Split(strings.Trim(r, "/"), "/")
		if len(parts) >= 3 && travisProviders[strings.ToLower(parts[0])] {
			parts = parts[1:]
		}
		if len(parts) > 2 {
			parts = parts[:2]
		}
		r = strings.Join(parts, "/")
	}
	r = strings.Trim(strings.TrimSuffix(strings.Trim(r, "/"), ".git"), "/")
	if r == "" {
		return nil, invalid("Depo adı gerekli (sahip/ad)")
	}
	if !droneRepoRe.MatchString(r) || strings.Contains(r, "..") {
		return nil, invalid("Depo adı sahip/ad biçiminde olmalı")
	}
	c.Repo = r
	c.Branch = strings.TrimSpace(c.Branch)
	if len(c.Branch) > 255 || strings.ContainsAny(c.Branch, " \r\n\t") {
		return nil, invalid("Dal adı geçersiz")
	}
	c.Token = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.Token), "token "))
	if len(c.Token) > 1000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Travis CI API belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (travisBuildChecker) Target(raw json.RawMessage) string {
	var c TravisBuildConfig
	json.Unmarshal(raw, &c)
	h := c.URL
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		h = u.Host
	}
	return h + "/" + c.Repo
}

type travisBuild struct {
	Number     string `json:"number"`
	State      string `json:"state"` // created, received, started, passed, failed, errored, canceled
	EventType  string `json:"event_type"`
	FinishedAt string `json:"finished_at"`
	Branch     struct {
		Name string `json:"name"`
	} `json:"branch"`
	Commit struct {
		Message string `json:"message"`
	} `json:"commit"`
}

type travisBuilds struct {
	Type   string        `json:"@type"`
	Builds []travisBuild `json:"builds"`
}

// travisBuildVerdict derlemeleri değerlendirir (saf; yeni önce).
func travisBuildVerdict(bs []travisBuild, c TravisBuildConfig, now time.Time) (bool, string) {
	up, msg, _ := travisBuildEval(bs, c, now)
	return up, msg
}

// travisBuildEval ayrıca biten bir kayıt bulunup bulunmadığını döndürür.
func travisBuildEval(bs []travisBuild, c TravisBuildConfig, now time.Time) (up bool, msg string, found bool) {
	name := c.Repo
	if c.Branch != "" {
		name += " (" + c.Branch + ")"
	}
	for _, b := range bs {
		if b.EventType == "pull_request" {
			continue
		}
		if c.Branch != "" && b.Branch.Name != c.Branch {
			continue
		}
		st := strings.ToLower(b.State)
		bad := false
		switch st {
		case "passed":
		case "failed", "errored":
			bad = true
		case "canceled":
			if !c.CanceledDown {
				continue
			}
			bad = true
		default: // created, received, started
			continue
		}
		var age time.Duration
		if t, err := time.Parse(time.RFC3339, b.FinishedAt); err == nil {
			if age = now.Sub(t); age < 0 {
				age = 0
			}
		}
		if bad {
			msg := strings.TrimSpace(strings.SplitN(b.Commit.Message, "\n", 2)[0])
			if len([]rune(msg)) > 100 {
				msg = string([]rune(msg)[:100]) + "..."
			}
			if msg == "" {
				return false, fmt.Sprintf("Travis CI: %s #%s başarısız: %s, %s önce", name, b.Number, st, ghAgo(age)), true
			}
			return false, fmt.Sprintf("Travis CI: %s #%s başarısız: %s, %s önce: %s", name, b.Number, st, ghAgo(age), msg), true
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Travis CI: %s #%s son derleme %s önce, en fazla %d sa olmalı", name, b.Number, ghAgo(age), c.MaxAgeH), true
		}
		return true, fmt.Sprintf("Travis CI: %s #%s sonuç %s, %s önce", name, b.Number, st, ghAgo(age)), true
	}
	return false, fmt.Sprintf("Travis CI: %s için biten derleme yok", name), false
}

func (travisBuildChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c TravisBuildConfig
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
	q := url.Values{"limit": {strconv.Itoa(ciPageSize)}, "event_type": {"push,api,cron"}, "include": {"build.commit"}}
	if c.Branch != "" {
		q.Set("branch.name", c.Branch)
	}
	// İlk sayfa yalnız süren ya da iptal edilen derlemelerle doluysa eskilere bakılır.
	for page := 1; ; page++ {
		q.Set("offset", strconv.Itoa((page-1)*ciPageSize))
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/repo/"+url.PathEscape(c.Repo)+"/builds?"+q.Encode(), nil)
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Travis-API-Version", "3")
		if c.Token != "" {
			req.Header.Set("Authorization", "token "+c.Token)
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
				return res(false, fmt.Sprintf("Travis CI yetki reddi (HTTP %d): API belirteci girin", resp.StatusCode))
			}
			return res(false, fmt.Sprintf("Travis CI yetki reddi (HTTP %d): API belirtecini ve depo erişimini denetleyin", resp.StatusCode))
		case resp.StatusCode == http.StatusNotFound:
			// Travis özel depoyu yetkisiz isteğe 404 ile gizler.
			if c.Token == "" {
				return res(false, "Travis CI: depo bulunamadı ya da özel (API belirteci girin)")
			}
			return res(false, "Travis CI: depo bulunamadı ya da belirtecin erişimi yok")
		case resp.StatusCode >= 300 && resp.StatusCode < 400:
			return res(false, fmt.Sprintf("Travis CI yönlendirme döndürdü (HTTP %d): API adresini denetleyin", resp.StatusCode))
		}
		var bs travisBuilds
		if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &bs) != nil || bs.Type != "builds" {
			return res(false, fmt.Sprintf("Yanıt Travis CI API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
		}
		up, msg, found := travisBuildEval(bs.Builds, c, time.Now())
		if found || len(bs.Builds) < ciPageSize || page == ciMaxPages {
			return res(up, msg)
		}
	}
}
