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

// Healthchecks.io izleyicisi (bulut ya da kendi barındırılan). GET /api/v3/checks/
// "X-Api-Key" ile okunur (salt okunur anahtar yeter). status down olan denetim
// sayısı max_down sınırını aşarsa down; ilk 5 adı iletide. names süzgeci
// (virgülle, sonda * önek; ad ya da slug) ve tags (boşlukla, hepsi bulunmalı)
// yalnız o denetimleri sayar. paused denetimler sayılmaz; grace_down açıksa
// süre aşımı (grace) da down sayılır. Yönlendirme izlenmez.

type HealthchecksConfig struct {
	URL       string `json:"url"`               // ör. https://healthchecks.io
	APIKey    string `json:"api_key,omitempty"` // proje API anahtarı (salt okunur yeter)
	Names     string `json:"names,omitempty"`   // virgülle ad/slug, sonda * önek
	Tags      string `json:"tags,omitempty"`    // boşlukla etiketler, hepsi bulunmalı
	MaxDown   int    `json:"max_down"`
	GraceDown bool   `json:"grace_down,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type healthchecksChecker struct{}

func init() { Register("healthchecks", healthchecksChecker{}) }

func (healthchecksChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c HealthchecksConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoAdresi(c.URL, "/api/v3/checks", "/api/v3", "/api")
	c.URL = panoKoku(c.URL, "projects", "checks", "accounts", "integrations", "docs")
	if c.URL == "" {
		return nil, invalid("Healthchecks adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Healthchecks adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	if c.APIKey == "" {
		return nil, invalid("Healthchecks API anahtarı gerekli")
	}
	if len(c.APIKey) > 4096 || strings.ContainsAny(c.APIKey, "\r\n \t") {
		return nil, invalid("Healthchecks API anahtarı geçersiz")
	}
	var parts []string
	for _, p := range strings.Split(c.Names, ",") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
		return nil, invalid("Healthchecks ad süzgeci çok uzun")
	}
	c.Names = strings.Join(parts, ",")
	tags := strings.Fields(c.Tags)
	if len(tags) > 20 || len(strings.Join(tags, " ")) > 500 {
		return nil, invalid("Healthchecks etiket süzgeci çok uzun")
	}
	c.Tags = strings.Join(tags, " ")
	if c.MaxDown < 0 || c.MaxDown > 100000 {
		return nil, invalid("En çok çalışmayan denetim 0-100000 olmalı")
	}
	return encode(c), nil
}

func (healthchecksChecker) Target(raw json.RawMessage) string {
	var c HealthchecksConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type hcCheck struct {
	Name   string  `json:"name"`
	Slug   string  `json:"slug"`
	Tags   string  `json:"tags"`
	Status *string `json:"status"`
}

// healthchecksVerdict yanıtı değerlendirir (saf).
func healthchecksVerdict(c HealthchecksConfig, code int, body []byte) (bool, string) {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return false, fmt.Sprintf("Healthchecks API anahtarı reddedildi (HTTP %d)", code)
	case code == http.StatusNotFound:
		return false, "Healthchecks API ucu bulunamadı (HTTP 404): adresi denetleyin"
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("Healthchecks yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code != http.StatusOK:
		return false, fmt.Sprintf("Healthchecks yanıtı HTTP %d", code)
	}
	var resp struct {
		Checks []hcCheck `json:"checks"`
	}
	if err := json.Unmarshal(body, &resp); err != nil || resp.Checks == nil {
		return false, "Healthchecks yanıtı okunamadı: adres Healthchecks API'si değil olabilir"
	}
	var filter []string
	if c.Names != "" {
		filter = strings.Split(c.Names, ",")
	}
	want := strings.Fields(strings.ToLower(c.Tags))
	total, grace, paused := 0, 0, 0
	var bad []string
	for _, ch := range resp.Checks {
		if ch.Status == nil {
			return false, "Healthchecks yanıtı okunamadı: adres Healthchecks API'si değil olabilir"
		}
		name := ch.Name
		if name == "" {
			name = ch.Slug
		}
		if !netbirdMatch(filter, name) && (ch.Slug == "" || !netbirdMatch(filter, ch.Slug)) {
			continue
		}
		if len(want) > 0 {
			have := strings.Fields(strings.ToLower(ch.Tags))
			ok := true
			for _, w := range want {
				found := false
				for _, h := range have {
					if h == w {
						found = true
						break
					}
				}
				if !found {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
		}
		switch *ch.Status {
		case "paused":
			paused++
			continue
		case "down":
			bad = append(bad, truncate(name, 60))
		case "grace":
			grace++
			if c.GraceDown {
				bad = append(bad, truncate(name, 60)+" (grace)")
			}
		}
		total++
	}
	if total == 0 && paused == 0 && (len(filter) > 0 || len(want) > 0) {
		return false, "Healthchecks: süzgece uyan denetim yok"
	}
	if total == 0 && paused == 0 {
		return false, "Healthchecks: projede denetim yok (anahtar başka projenin olabilir)"
	}
	if len(bad) > c.MaxDown {
		list := bad
		if len(list) > 5 {
			list = list[:5]
		}
		return false, fmt.Sprintf("Healthchecks: %d/%d denetim çalışmıyor: %s", len(bad), total, strings.Join(list, ", "))
	}
	msg := fmt.Sprintf("Healthchecks çalışıyor: %d denetim", total)
	if n := len(bad); n > 0 {
		msg += fmt.Sprintf(", %d çalışmıyor", n)
	}
	if grace > 0 && !c.GraceDown {
		msg += fmt.Sprintf(", %d süre aşımında", grace)
	}
	if paused > 0 {
		msg += fmt.Sprintf(", %d duraklatılmış", paused)
	}
	return true, msg
}

func (healthchecksChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c HealthchecksConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/v3/checks/", nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Api-Key", c.APIKey)
	resp, err := client.Do(req)
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	ping := time.Since(start).Milliseconds()
	up, msg := healthchecksVerdict(c, resp.StatusCode, body)
	return Result{Up: up, PingMs: ping, Message: msg}
}
