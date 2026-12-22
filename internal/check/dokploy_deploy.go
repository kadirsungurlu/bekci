package check

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Dokploy dağıtım sonucu izleyicisi. Kendi kurulumun API'sinden
// (GET <panel>/api/deployment.all?applicationId=<id> ya da
// deployment.allByCompose?composeId=<id>, x-api-key) uygulamanın ya da
// compose servisinin dağıtımları okunur, oluşturulma zamanına göre yeni önce
// sıralanır. Önizleme dağıtımları sayılmaz; süren (running) beklenmez;
// cancelled canceled_down kapalıyken geçilir. Biten ilk dağıtım: done
// başarılı, error çalışmıyor (iletide Dokploy'un hata iletisi, yoksa dağıtım
// başlığının ilk satırı). max_age_h > 0 ise en yeni biten dağıtım o kadar
// saatten eskiyse bayat. Servis: kimlik ya da panelde servis açıkken
// tarayıcı adresi (.../services/application/<id> ya da .../compose/<id>);
// adres verilirse panel adresi ve tür oradan alınır. Yalnız GET yapılır,
// anahtar sır olarak saklanır, iletiye yazılmaz. Yönlendirme izlenmez.

type DokployDeployConfig struct {
	URL          string `json:"url"`
	Service      string `json:"service"`
	Kind         string `json:"kind"` // application | compose
	Token        string `json:"token"`
	CanceledDown bool   `json:"canceled_down"`
	MaxAgeH      int    `json:"max_age_h"`
}

type dokployDeployChecker struct{}

func init() { Register("dokploy_deploy", dokployDeployChecker{}) }

var dokployIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

const dokployServiceMsg = "Dokploy servisi kimlik ya da panelde servis açıkken tarayıcı adresi (.../services/application/<kimlik>) olmalı"

func (dokployDeployChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c DokployDeployConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	s := strings.TrimSpace(c.Service)
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
			return nil, invalid(dokployServiceMsg)
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		s = ""
		for i := 0; i+1 < len(parts); i++ {
			if parts[i] == "application" || parts[i] == "compose" {
				s, c.Kind = parts[i+1], parts[i]
			}
		}
		if s == "" {
			return nil, invalid(dokployServiceMsg)
		}
		if strings.TrimSpace(c.URL) == "" {
			c.URL = u.Scheme + "://" + u.Host
		}
	}
	if s == "" {
		return nil, invalid("Dokploy servis kimliği gerekli")
	}
	if !dokployIDRe.MatchString(s) {
		return nil, invalid(dokployServiceMsg)
	}
	c.Service = s
	c.Kind = strings.ToLower(strings.TrimSpace(c.Kind))
	if c.Kind == "" {
		c.Kind = "application"
	}
	if c.Kind != "application" && c.Kind != "compose" {
		return nil, invalid("Dokploy servis türü application ya da compose olmalı")
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimSuffix(c.URL, "/api")
	c.URL = strings.TrimRight(c.URL, "/")
	if c.URL == "" {
		return nil, invalid("Dokploy adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Dokploy adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Dokploy API anahtarı gerekli")
	}
	if len(c.Token) > 1000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Dokploy API anahtarı geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (dokployDeployChecker) Target(raw json.RawMessage) string {
	var c DokployDeployConfig
	json.Unmarshal(raw, &c)
	h := c.URL
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		h = u.Host
	}
	return "dokploy:" + h + "/" + c.Service
}

type dokployDeploy struct {
	Title        string `json:"title"`
	Status       string `json:"status"`
	CreatedAt    string `json:"createdAt"`
	FinishedAt   string `json:"finishedAt"`
	ErrorMessage string `json:"errorMessage"`
	Preview      bool   `json:"isPreviewDeployment"`
}

// note Dokploy hata iletisi, yoksa dağıtım başlığı (ilk satır).
func (d dokployDeploy) note() string {
	if m := netlifyFirstLine(d.ErrorMessage, 120); m != "" {
		return m
	}
	return netlifyFirstLine(d.Title, 100)
}

// dokployVerdict dağıtımları değerlendirir (saf; yeni önce).
func dokployVerdict(ds []dokployDeploy, c DokployDeployConfig, now time.Time) (bool, string) {
	name := c.Service
	if len(name) > 12 {
		name = name[:12]
	}
	for _, d := range ds {
		if d.Preview {
			continue
		}
		var f [2]string // iletili, iletisiz biçim
		switch strings.ToLower(d.Status) {
		case "done":
		case "error":
			f = [2]string{"Dokploy: %s son dağıtımı başarısız, %s önce: %s", "Dokploy: %s son dağıtımı başarısız, %s önce"}
		case "cancelled", "canceled":
			if !c.CanceledDown {
				continue
			}
			f = [2]string{"Dokploy: %s son dağıtımı iptal edildi, %s önce: %s", "Dokploy: %s son dağıtımı iptal edildi, %s önce"}
		default:
			continue // running, idle
		}
		var age time.Duration
		for _, ts := range []string{d.FinishedAt, d.CreatedAt} {
			if at, err := time.Parse(time.RFC3339, ts); err == nil && ts != "" {
				if age = now.Sub(at); age < 0 {
					age = 0
				}
				break
			}
		}
		if f[0] != "" {
			if m := d.note(); m != "" {
				return false, fmt.Sprintf(f[0], name, ghAgo(age), m)
			}
			return false, fmt.Sprintf(f[1], name, ghAgo(age))
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Dokploy: %s son dağıtım %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Dokploy: %s dağıtımı başarılı, %s önce", name, ghAgo(age))
	}
	return false, fmt.Sprintf("Dokploy: %s için biten dağıtım yok", name)
}

func (dokployDeployChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c DokployDeployConfig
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
	u := c.URL + "/api/deployment.all?applicationId=" + url.QueryEscape(c.Service)
	if c.Kind == "compose" {
		u = c.URL + "/api/deployment.allByCompose?composeId=" + url.QueryEscape(c.Service)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-api-key", c.Token)
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return res(false, fmt.Sprintf("Dokploy yetki reddi (HTTP %d): API anahtarını denetleyin", resp.StatusCode))
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "Dokploy: servis ya da API bulunamadı (kimliği, türü ve panel adresini denetleyin)")
	case resp.StatusCode == http.StatusTooManyRequests:
		return res(false, "Dokploy istek sınırı aşıldı (HTTP 429): denetim aralığını artırın")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Dokploy yönlendirme döndürdü (HTTP %d)", resp.StatusCode))
	}
	var ds []dokployDeploy
	if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &ds) != nil || ds == nil {
		return res(false, fmt.Sprintf("Yanıt Dokploy API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	sort.SliceStable(ds, func(i, j int) bool { return ds[i].CreatedAt > ds[j].CreatedAt })
	up, msg := dokployVerdict(ds, c, time.Now())
	return res(up, msg)
}
