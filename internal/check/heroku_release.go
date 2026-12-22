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

// Heroku sürüm (release) sonucu izleyicisi. Platform API
// GET /apps/{uygulama}/releases (Accept application/vnd.heroku+json; version=3,
// Range "version ..; order=desc, max=20", Bearer belirteç) ile uygulamanın son
// 20 sürümü okunur (yeni önce). pending (release phase sürüyor) beklenmez;
// biten ilk sürüm değerlendirilir: succeeded başarılı, failed (release phase
// komutu başarısız; sürüm yayına alınmadı, önceki sürüm çalışmaya devam eder)
// çalışmıyor, iletide sürüm numarası ve açıklaması ("Deploy 1a2b3c4" gibi).
// max_age_h > 0 ise en yeni biten sürüm o kadar saatten eskiyse bayat.
// Uygulama: ad, UUID ya da https://dashboard.heroku.com/apps/<ad> adresi.
// Belirteç `heroku authorizations:create --scope read` ile salt okunur
// alınabilir; sır olarak saklanır, iletiye yazılmaz. Yönlendirme izlenmez.

type HerokuReleaseConfig struct {
	App     string `json:"app"`
	Token   string `json:"token"`
	MaxAgeH int    `json:"max_age_h"`
}

type herokuReleaseChecker struct{}

func init() { Register("heroku_release", herokuReleaseChecker{}) }

// herokuAPI testte httptest adresine çevrilir.
var herokuAPI = "https://api.heroku.com"

var (
	herokuNameRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,28}[a-z0-9]$`)
	herokuUUIDRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

const herokuAppMsg = "Heroku uygulaması ad, UUID ya da https://dashboard.heroku.com/apps/<ad> adresi olmalı"

func (herokuReleaseChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c HerokuReleaseConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	a := strings.TrimSpace(c.App)
	if strings.Contains(a, "://") {
		u, err := url.Parse(a)
		if err != nil || strings.ToLower(u.Hostname()) != "dashboard.heroku.com" {
			return nil, invalid(herokuAppMsg)
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) < 2 || parts[0] != "apps" {
			return nil, invalid(herokuAppMsg)
		}
		a = parts[1]
	}
	a = strings.ToLower(a)
	if a == "" {
		return nil, invalid("Heroku uygulama adı gerekli")
	}
	if !herokuNameRe.MatchString(a) && !herokuUUIDRe.MatchString(a) {
		return nil, invalid(herokuAppMsg)
	}
	c.App = a
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Heroku API belirteci gerekli")
	}
	if len(c.Token) > 1000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Heroku API belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (herokuReleaseChecker) Target(raw json.RawMessage) string {
	var c HerokuReleaseConfig
	json.Unmarshal(raw, &c)
	return "heroku:" + c.App
}

type herokuRelease struct {
	Version     int    `json:"version"`
	Status      string `json:"status"`
	Description string `json:"description"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// herokuVerdict sürümleri değerlendirir (saf; yeni önce).
func herokuVerdict(rs []herokuRelease, c HerokuReleaseConfig, now time.Time) (bool, string) {
	name := c.App
	for _, r := range rs {
		st := strings.ToLower(r.Status)
		if st != "succeeded" && st != "failed" {
			continue // pending
		}
		var age time.Duration
		for _, ts := range []string{r.UpdatedAt, r.CreatedAt} {
			if at, err := time.Parse(time.RFC3339, ts); err == nil && ts != "" {
				if age = now.Sub(at); age < 0 {
					age = 0
				}
				break
			}
		}
		if st == "failed" {
			if d := netlifyFirstLine(r.Description, 100); d != "" {
				return false, fmt.Sprintf("Heroku: %s v%d sürümü başarısız (release phase), %s önce: %s", name, r.Version, ghAgo(age), d)
			}
			return false, fmt.Sprintf("Heroku: %s v%d sürümü başarısız (release phase), %s önce", name, r.Version, ghAgo(age))
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Heroku: %s son sürüm %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Heroku: %s v%d yayında, %s önce", name, r.Version, ghAgo(age))
	}
	return false, fmt.Sprintf("Heroku: %s için biten sürüm yok", name)
}

func (herokuReleaseChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c HerokuReleaseConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		herokuAPI+"/apps/"+url.PathEscape(c.App)+"/releases", nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/vnd.heroku+json; version=3")
	req.Header.Set("Range", "version ..; order=desc, max=20")
	req.Header.Set("Authorization", "Bearer "+c.Token)
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return res(false, "Heroku yetki reddi (HTTP 401): API belirtecini denetleyin")
	case resp.StatusCode == http.StatusForbidden:
		return res(false, "Heroku yetki reddi (HTTP 403): belirtecin bu uygulamaya erişimi yok")
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "Heroku: uygulama bulunamadı (adı denetleyin)")
	case resp.StatusCode == http.StatusTooManyRequests:
		return res(false, "Heroku istek sınırı aşıldı (HTTP 429): denetim aralığını artırın")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Heroku yönlendirme döndürdü (HTTP %d)", resp.StatusCode))
	}
	var rs []herokuRelease
	ok := resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent
	if !ok || json.Unmarshal(b, &rs) != nil || rs == nil {
		return res(false, fmt.Sprintf("Yanıt Heroku API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	up, msg := herokuVerdict(rs, c, time.Now())
	return res(up, msg)
}
