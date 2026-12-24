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

// Harbor kayıt izleyicisi: kimliksiz /api/v2.0/health okunur. Yanıtta genel
// status ve bileşen listesi (core, portal, jobservice, registry, registryctl,
// database, redis, trivy ...) bulunur; durumu "healthy" olmayan bileşen
// çalışmıyor sayılır, hata metni iletide gösterilir. components verilirse
// yalnız onlara bakılır, listede olmayan bileşen çalışmıyor sayılır; exclude
// ile bileşen (ör. trivy) yok sayılır.

const harborHealthPath = "/api/v2.0/health"

var harborNameRe = regexp.MustCompile(`^[a-z0-9_.-]{1,40}$`)

type HarborConfig struct {
	URL        string `json:"url"`                  // ör. https://harbor.example.com
	Components string `json:"components,omitempty"` // virgülle ayrılmış: yalnız bunlar
	Exclude    string `json:"exclude,omitempty"`    // virgülle ayrılmış: yok sayılanlar
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type harborChecker struct{}

func init() { Register("harbor", harborChecker{}) }

func harborNames(s string) ([]string, error) {
	list := caddyList(strings.ToLower(s))
	for _, n := range list {
		if !harborNameRe.MatchString(n) {
			return nil, invalid("Geçersiz Harbor bileşen adı: %s", n)
		}
	}
	return list, nil
}

func (harborChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c HarborConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Tarayıcıdan kopyalanan portal adresi (/harbor/projects/1/repositories,
	// /account/sign-in) köke iner; portal her yolda 200 + HTML verir.
	c.URL = panoKoku(c.URL, "harbor", "account", "api", "devcenter-api-2.0")
	if c.URL == "" {
		return nil, invalid("Harbor adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Harbor adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Harbor adresinde sorgu ya da kimlik olmamalı")
	}
	inc, err := harborNames(c.Components)
	if err != nil {
		return nil, err
	}
	exc, err := harborNames(c.Exclude)
	if err != nil {
		return nil, err
	}
	c.Components, c.Exclude = strings.Join(inc, ","), strings.Join(exc, ",")
	return encode(c), nil
}

func (harborChecker) Target(raw json.RawMessage) string {
	var c HarborConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type harborHealth struct {
	Status     string `json:"status"`
	Components []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
		Error  string `json:"error"`
	} `json:"components"`
}

func (harborChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c HarborConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+harborHealthPath, nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return down(harborErr(ctx, err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(harborErr(ctx, err))
	}
	var h harborHealth
	if resp.StatusCode >= 500 {
		// Veritabanına ulaşamayan core, bağlantı denemeleri bitince 500 verir.
		var e struct {
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		if json.Unmarshal(body, &e) == nil && len(e.Errors) > 0 && e.Errors[0].Message != "" {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Harbor çekirdeği hata verdi (HTTP %d: %s); veritabanı ya da Redis erişilemiyor olabilir", resp.StatusCode, truncate(e.Errors[0].Message, 160))}
		}
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &h) != nil || h.Status == "" || len(h.Components) == 0 {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Harbor sağlık ucu gibi görünmüyor (HTTP %d)", resp.StatusCode)}
	}
	return harborVerdict(c, h, ping)
}

// harborErr istek hatasını açıklar: core veritabanına ya da Redis'e ulaşamazken
// sağlık ucu yanıtı 30 sn'den uzun bekletir.
func harborErr(ctx context.Context, err error) string {
	if strings.Contains(err.Error(), "server gave HTTP response to HTTPS client") {
		return "Sunucu HTTPS değil düz HTTP yanıt verdi; adresi http:// ile girin"
	}
	if ctx.Err() != nil {
		return "Harbor sağlık ucu yanıt vermedi (zaman aşımı); çekirdek veritabanına ya da Redis'e bağlanamıyor olabilir (Harbor bileşen denetimi 30 sn sürebilir)"
	}
	return describeErr(ctx, err)
}

// harborVerdict bileşen durumlarını değerlendirir (saf).
func harborVerdict(c HarborConfig, h harborHealth, ping int64) Result {
	inc, exc := caddyList(c.Components), caddyList(c.Exclude)
	has := func(list []string, n string) bool {
		for _, x := range list {
			if x == n {
				return true
			}
		}
		return false
	}
	seen := map[string]bool{}
	var bad []string
	n := 0
	for _, comp := range h.Components {
		name := strings.ToLower(comp.Name)
		seen[name] = true
		if has(exc, name) || (len(inc) > 0 && !has(inc, name)) {
			continue
		}
		n++
		if comp.Status != "healthy" {
			s := name + " (" + comp.Status
			if e := strings.TrimSpace(comp.Error); e != "" {
				if len(e) > 160 {
					e = e[:160] + "..."
				}
				s += ": " + e
			}
			bad = append(bad, s+")")
		}
	}
	for _, name := range inc {
		if !seen[name] && !has(exc, name) {
			bad = append(bad, fmt.Sprintf("%s (bulunamadı)", name))
		}
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Harbor sağlıksız: " + strings.Join(bad, ", ")}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Harbor sağlıklı: %d bileşen", n)}
}
