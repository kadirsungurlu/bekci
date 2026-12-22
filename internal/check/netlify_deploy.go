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

// Netlify dağıtım sonucu izleyicisi. GET /api/v1/sites/{site}/deploys
// (Bearer kişisel erişim belirteci) ile sitenin son 20 dağıtımı okunur (yeni
// önce). Varsayılan yalnız üretim (context=production, production=true
// sorgusu); preview açıkken önizleme ve dal dağıtımları da sayılır. Dal
// verilirse yalnız o dalın dağıtımları. Biten ilk dağıtım değerlendirilir:
// state error çalışmıyor (error_message + commit başlığı iletide); iptal
// edilen (error_message "Canceled build ...") canceled_down kapalıyken
// geçilir; rejected ve süren durumlar (new, enqueued, building, uploading,
// processing ...) beklenmez. max_age_h > 0 ise en yeni biten dağıtım o kadar
// saatten eskiyse bayat. Site: kimlik (UUID), alan adı (ad.netlify.app ya da
// özel alan adı), yalın ad (ad.netlify.app yapılır) ya da
// https://app.netlify.com/sites|projects/<ad>/... adresi. Yalnız okunur;
// yönlendirme izlenmez.

type NetlifyDeployConfig struct {
	Site         string `json:"site"`
	Branch       string `json:"branch,omitempty"`
	Token        string `json:"token"`
	Preview      bool   `json:"preview"`
	MaxAgeH      int    `json:"max_age_h"`
	CanceledDown bool   `json:"canceled_down"`
}

type netlifyDeployChecker struct{}

func init() { Register("netlify_deploy", netlifyDeployChecker{}) }

// netlifyAPI testte httptest adresine çevrilir.
var netlifyAPI = "https://api.netlify.com"

var netlifySiteRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9.\-]{0,251}[A-Za-z0-9])?$`)

func (netlifyDeployChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c NetlifyDeployConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	s := strings.TrimSpace(c.Site)
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || u.Hostname() == "" {
			return nil, invalid("Netlify sitesi kimlik, alan adı ya da https://app.netlify.com/sites/<ad> adresi olmalı")
		}
		host := strings.ToLower(u.Hostname())
		if host == "app.netlify.com" {
			parts := strings.Split(strings.Trim(u.Path, "/"), "/")
			if len(parts) < 2 || (parts[0] != "sites" && parts[0] != "projects") || parts[1] == "" {
				return nil, invalid("Netlify sitesi kimlik, alan adı ya da https://app.netlify.com/sites/<ad> adresi olmalı")
			}
			s = parts[1]
		} else {
			s = host // sitenin kendi adresi
		}
	}
	s = strings.ToLower(s)
	if s == "" {
		return nil, invalid("Netlify site kimliği ya da adı gerekli")
	}
	if !netlifySiteRe.MatchString(s) || strings.Contains(s, "..") {
		return nil, invalid("Netlify site adı yalnız harf, rakam, nokta ve tire içerebilir")
	}
	// Yalın ad (UUID değil, nokta yok) -> ad.netlify.app.
	if !strings.Contains(s, ".") && !netlifyIDRe.MatchString(s) {
		s += ".netlify.app"
	}
	c.Site = s
	c.Branch = strings.TrimSpace(c.Branch)
	if len(c.Branch) > 255 || strings.ContainsAny(c.Branch, " \r\n\t") {
		return nil, invalid("Dal adı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Netlify erişim belirteci gerekli")
	}
	if len(c.Token) > 1000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Netlify erişim belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

var netlifyIDRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func (netlifyDeployChecker) Target(raw json.RawMessage) string {
	var c NetlifyDeployConfig
	json.Unmarshal(raw, &c)
	return "netlify:" + c.Site
}

type netlifyDeploy struct {
	ID           string `json:"id"`
	State        string `json:"state"`
	Context      string `json:"context"`
	Branch       string `json:"branch"`
	Title        string `json:"title"`
	ErrorMessage string `json:"error_message"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
	PublishedAt  string `json:"published_at"`
}

func netlifyFirstLine(s string, n int) string {
	s = strings.TrimSpace(strings.SplitN(strings.TrimSpace(s), "\n", 2)[0])
	if len([]rune(s)) > n {
		s = string([]rune(s)[:n]) + "..."
	}
	return s
}

// netlifyVerdict dağıtımları değerlendirir (saf; yeni önce).
func netlifyVerdict(ds []netlifyDeploy, c NetlifyDeployConfig, now time.Time) (bool, string) {
	name := c.Site
	if c.Branch != "" {
		name += " (" + c.Branch + ")"
	}
	for _, d := range ds {
		if !c.Preview && d.Context != "production" {
			continue
		}
		if c.Branch != "" && d.Branch != c.Branch {
			continue
		}
		bad, canceled := false, false
		switch strings.ToLower(d.State) {
		case "ready":
		case "error":
			bad = true
			canceled = strings.Contains(strings.ToLower(d.ErrorMessage), "canceled") ||
				strings.Contains(strings.ToLower(d.ErrorMessage), "cancelled")
			if canceled && !c.CanceledDown {
				continue
			}
		default: // new, enqueued, building, uploading, processing, rejected, retrying ...
			continue
		}
		var age time.Duration
		for _, ts := range []string{d.PublishedAt, d.UpdatedAt, d.CreatedAt} {
			if at, err := time.Parse(time.RFC3339, ts); err == nil && ts != "" {
				if age = now.Sub(at); age < 0 {
					age = 0
				}
				break
			}
		}
		if bad {
			why := netlifyFirstLine(d.ErrorMessage, 120)
			if why == "" {
				why = "error"
			}
			if canceled {
				return false, fmt.Sprintf("Netlify: %s dağıtımı iptal edildi, %s önce", name, ghAgo(age))
			}
			if t := netlifyFirstLine(d.Title, 100); t != "" {
				return false, fmt.Sprintf("Netlify: %s dağıtımı başarısız, %s önce: %s (%s)", name, ghAgo(age), why, t)
			}
			return false, fmt.Sprintf("Netlify: %s dağıtımı başarısız, %s önce: %s", name, ghAgo(age), why)
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Netlify: %s son dağıtım %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Netlify: %s yayında, %s önce", name, ghAgo(age))
	}
	return false, fmt.Sprintf("Netlify: %s için biten dağıtım yok", name)
}

func (netlifyDeployChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c NetlifyDeployConfig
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
	q := url.Values{"per_page": {"20"}}
	if !c.Preview {
		q.Set("production", "true")
	}
	if c.Branch != "" {
		q.Set("branch", c.Branch)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		netlifyAPI+"/api/v1/sites/"+url.PathEscape(c.Site)+"/deploys?"+q.Encode(), nil)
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
		return res(false, "Netlify yetki reddi (HTTP 401): erişim belirtecini denetleyin")
	case resp.StatusCode == http.StatusForbidden:
		return res(false, "Netlify yetki reddi (HTTP 403): belirtecin bu siteye erişimi yok")
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "Netlify: site bulunamadı (kimlik ya da alan adını denetleyin)")
	case resp.StatusCode == http.StatusTooManyRequests:
		return res(false, "Netlify istek sınırı aşıldı (HTTP 429): denetim aralığını artırın")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Netlify yönlendirme döndürdü (HTTP %d)", resp.StatusCode))
	}
	var ds []netlifyDeploy
	if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &ds) != nil || ds == nil {
		return res(false, fmt.Sprintf("Yanıt Netlify API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	up, msg := netlifyVerdict(ds, c, time.Now())
	return res(up, msg)
}
