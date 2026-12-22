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
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Coolify dağıtım sonucu izleyicisi. Kendi Coolify v4 kurulumunun API'sinden
// (GET <panel>/api/v1/deployments/applications/<uuid>?skip=0&take=20,
// "Authorization: Bearer", yalnız okuma yetkili belirteç yeter) uygulamanın
// dağıtım kuyruğu okunur, oluşturulma zamanına göre yeni önce sıralanır.
// Çekme isteği (önizleme) dağıtımları sayılmaz; kuyruktaki/süren dağıtım
// beklenmez; cancelled-* canceled_down kapalıyken geçilir. Biten ilk dağıtım:
// finished başarılı, failed çalışmıyor (iletide commit iletisinin ilk satırı,
// yoksa kısa commit). max_age_h > 0 ise en yeni biten dağıtım o kadar
// saatten eskiyse bayat. Uygulama: UUID ya da panelde uygulama açıkken
// tarayıcı adresi (.../application/<uuid>); adres verilirse panel adresi
// oradan alınır. Uygulama durumu (çalışıyor/sağlıklı) ayrı tür: coolify.
// Yalnız GET yapılır, belirteç sır olarak saklanır. Yönlendirme izlenmez.

type CoolifyDeployConfig struct {
	URL          string `json:"url"`
	App          string `json:"app"`
	Token        string `json:"token"`
	CanceledDown bool   `json:"canceled_down"`
	MaxAgeH      int    `json:"max_age_h"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type coolifyDeployChecker struct{}

func init() { Register("coolify_deploy", coolifyDeployChecker{}) }

var coolifyUUIDRe = regexp.MustCompile(`^[A-Za-z0-9-]{4,64}$`)

const coolifyAppMsg = "Coolify uygulaması UUID ya da panelde uygulama açıkken tarayıcı adresi (.../application/<uuid>) olmalı"

func (coolifyDeployChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CoolifyDeployConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	s := strings.TrimSpace(c.App)
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
			return nil, invalid(coolifyAppMsg)
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		s = ""
		for i := 0; i+1 < len(parts); i++ {
			if parts[i] == "application" {
				s = parts[i+1]
			}
		}
		if s == "" {
			return nil, invalid(coolifyAppMsg)
		}
		if strings.TrimSpace(c.URL) == "" {
			c.URL = u.Scheme + "://" + u.Host
		}
	}
	if s == "" {
		return nil, invalid("Coolify uygulama UUID'si gerekli")
	}
	if !coolifyUUIDRe.MatchString(s) {
		return nil, invalid(coolifyAppMsg)
	}
	c.App = s
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimSuffix(c.URL, "/api/v1")
	c.URL = strings.TrimSuffix(c.URL, "/api")
	c.URL = strings.TrimRight(c.URL, "/")
	if c.URL == "" {
		return nil, invalid("Coolify adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Coolify adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Coolify API belirteci gerekli")
	}
	if len(c.Token) > 1000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Coolify API belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (coolifyDeployChecker) Target(raw json.RawMessage) string {
	var c CoolifyDeployConfig
	json.Unmarshal(raw, &c)
	h := c.URL
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		h = u.Host
	}
	return "coolify:" + h + "/" + c.App
}

type coolifyDeploy struct {
	Status        string `json:"status"`
	Commit        string `json:"commit"`
	CommitMessage string `json:"commit_message"`
	PullRequestID int64  `json:"pull_request_id"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
	FinishedAt    string `json:"finished_at"`
	AppName       string `json:"application_name"`
}

func (d coolifyDeploy) note() string {
	if m := netlifyFirstLine(d.CommitMessage, 100); m != "" {
		return m
	}
	if c := strings.TrimSpace(d.Commit); c != "" && !strings.EqualFold(c, "HEAD") {
		if len(c) > 7 {
			c = c[:7]
		}
		return "commit " + c
	}
	return ""
}

// coolifyTime Laravel zamanını (RFC 3339 ya da "2006-01-02 15:04:05" UTC) çözer.
func coolifyTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	if t, err := time.Parse("2006-01-02 15:04:05", s); err == nil {
		return t, true
	}
	return time.Time{}, false
}

// coolifyDeployVerdict dağıtımları değerlendirir (saf; yeni önce).
func coolifyDeployVerdict(ds []coolifyDeploy, c CoolifyDeployConfig, now time.Time) (bool, string) {
	name := c.App
	for _, d := range ds {
		if n := strings.TrimSpace(d.AppName); n != "" {
			name = netlifyFirstLine(n, 60)
			break
		}
	}
	if len(name) > 60 {
		name = name[:60]
	}
	for _, d := range ds {
		if d.PullRequestID != 0 {
			continue
		}
		var f [2]string // iletili, iletisiz biçim
		st := strings.ToLower(strings.TrimSpace(d.Status))
		switch {
		case st == "finished":
		case st == "failed":
			f = [2]string{"Coolify: %s son dağıtımı başarısız, %s önce: %s", "Coolify: %s son dağıtımı başarısız, %s önce"}
		case strings.HasPrefix(st, "cancel"):
			if !c.CanceledDown {
				continue
			}
			f = [2]string{"Coolify: %s son dağıtımı iptal edildi, %s önce: %s", "Coolify: %s son dağıtımı iptal edildi, %s önce"}
		default:
			continue // queued, in_progress
		}
		var age time.Duration
		for _, ts := range []string{d.FinishedAt, d.UpdatedAt, d.CreatedAt} {
			if at, ok := coolifyTime(ts); ok {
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
			return false, fmt.Sprintf("Coolify: %s son dağıtım %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Coolify: %s dağıtımı başarılı, %s önce", name, ghAgo(age))
	}
	return false, fmt.Sprintf("Coolify: %s için biten dağıtım yok", name)
}

// coolifyDeployList yanıtı çözer: {"count":N,"deployments":[...]} ya da düz dizi.
func coolifyDeployList(b []byte) ([]coolifyDeploy, bool) {
	var obj struct {
		Deployments []coolifyDeploy `json:"deployments"`
	}
	if json.Unmarshal(b, &obj) == nil && obj.Deployments != nil {
		return obj.Deployments, true
	}
	var ds []coolifyDeploy
	if json.Unmarshal(b, &ds) == nil && ds != nil {
		return ds, true
	}
	return nil, false
}

func (coolifyDeployChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CoolifyDeployConfig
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
	u := c.URL + "/api/v1/deployments/applications/" + url.PathEscape(c.App) + "?skip=0&take=20"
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
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return res(false, fmt.Sprintf("Coolify yetki reddi (HTTP %d): API belirtecini ve API erişiminin açık olduğunu denetleyin", resp.StatusCode))
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "Coolify: uygulama ya da API bulunamadı (UUID'yi ve panel adresini denetleyin)")
	case resp.StatusCode == http.StatusTooManyRequests:
		return res(false, "Coolify istek sınırı aşıldı (HTTP 429): denetim aralığını artırın")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Coolify yönlendirme döndürdü (HTTP %d)", resp.StatusCode))
	}
	ds, ok := coolifyDeployList(b)
	if resp.StatusCode != http.StatusOK || !ok {
		return res(false, fmt.Sprintf("Yanıt Coolify API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	sort.SliceStable(ds, func(i, j int) bool {
		a, _ := coolifyTime(ds[i].CreatedAt)
		b, _ := coolifyTime(ds[j].CreatedAt)
		return a.After(b)
	})
	up, msg := coolifyDeployVerdict(ds, c, time.Now())
	return res(up, msg)
}
