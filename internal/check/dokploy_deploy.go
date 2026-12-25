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
// başlığının ilk satırı; "Manual deployment" gibi hazır başlıklar yazılmaz).
// max_age_h > 0 ise en yeni biten dağıtım o kadar
// saatten eskiyse bayat. Servis: kimlik ya da panelde servis açıkken
// tarayıcı adresi (0.32: /project/<p>?environmentId=<e>&service=<id>, eski:
// .../services/application/<id> ya da .../compose/<id>); panel adresi, varsa tür
// oradan alınır. Yalnız GET yapılır, anahtar sır olarak saklanır, iletiye
// yazılmaz. Yönlendirme izlenmez.
//
// Gerçek serviste ölçüldü (0.32.0): yanlış türün ucu hata değil boş liste döner,
// yeni panel adresi de türü söylemez; bu yüzden liste boşsa öbür tür de okunur.
// Yanlış anahtar, erişilemeyen servis ve Dokploy'un veritabanı kesintisi aynı
// 401 yanıtını verir. Olmayan imajda errorMessage boş kalır. Dokploy yeniden
// başlarsa süren dağıtım cancelled olur.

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

const dokployServiceMsg = "Dokploy servisi kimlik ya da panelde servis açıkken tarayıcı adresi (.../project/...?service=<kimlik>) olmalı"

// dokployPages panelin sayfa yollarının ilk bölümü (tarayıcıdan kopyalanan adres köke iner).
var dokployPages = []string{"api", "dashboard", "project", "projects", "home", "deployments", "monitoring", "schedules",
	"traefik", "docker", "swarm", "requests", "settings", "register", "invitation", "swagger", "services"}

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
		s = u.Query().Get("service")
		for i := 0; i+1 < len(parts); i++ {
			if parts[i] == "application" || parts[i] == "compose" {
				s, c.Kind = parts[i+1], parts[i]
			}
		}
		if s == "" {
			return nil, invalid(dokployServiceMsg)
		}
		if strings.TrimSpace(c.URL) == "" {
			c.URL = panoKoku(c.Service, dokployPages...)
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
	c.URL = panoKoku(c.URL, dokployPages...)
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

// note Dokploy hata iletisi, yoksa dağıtım başlığı (ilk satır). Panelin elle
// dağıtımda yazdığı hazır başlıklar nedeni anlatmaz, yazılmaz.
func (d dokployDeploy) note() string {
	if m := netlifyFirstLine(d.ErrorMessage, 120); m != "" {
		return m
	}
	switch t := netlifyFirstLine(d.Title, 100); t {
	case "Manual deployment", "Rebuild deployment":
		return ""
	default:
		return t
	}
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
	ds, fail := c.list(ctx, client, c.Kind)
	if fail != "" {
		return res(false, fail)
	}
	if len(ds) == 0 { // tür yanlış olabilir; öbür uç okunamazsa sonuç yine "dağıtım yok"
		other := "compose"
		if c.Kind == other {
			other = "application"
		}
		ds, _ = c.list(ctx, client, other)
	}
	sort.SliceStable(ds, func(i, j int) bool { return ds[i].CreatedAt > ds[j].CreatedAt })
	up, msg := dokployVerdict(ds, c, time.Now())
	return res(up, msg)
}

// list servisin dağıtımlarını okur; fail boş değilse denetim iletisidir.
func (c DokployDeployConfig) list(ctx context.Context, client *http.Client, kind string) (ds []dokployDeploy, fail string) {
	u := c.URL + "/api/deployment.all?applicationId=" + url.QueryEscape(c.Service)
	if kind == "compose" {
		u = c.URL + "/api/deployment.allByCompose?composeId=" + url.QueryEscape(c.Service)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, describeErr(ctx, err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-api-key", c.Token)
	resp, err := client.Do(req)
	if err != nil {
		return nil, describeErr(ctx, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, describeErr(ctx, err)
	}
	code := resp.StatusCode
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return nil, fmt.Sprintf("Dokploy yetki reddi (HTTP %d): API anahtarını ve kullanıcının bu servise erişimini denetleyin; Dokploy veritabanına ulaşamadığında da bu yanıtı verir", code)
	case code == http.StatusNotFound:
		return nil, "Dokploy: servis ya da API bulunamadı (kimliği ve panel adresini denetleyin)"
	case code == http.StatusTooManyRequests:
		return nil, "Dokploy istek sınırı aşıldı (HTTP 429): anahtarın istek sınırını ya da denetim aralığını artırın"
	case code >= 300 && code < 400 && strings.HasPrefix(c.URL, "http://") && strings.HasPrefix(strings.ToLower(resp.Header.Get("Location")), "https://"):
		return nil, "Dokploy TLS bekliyor: adresi https:// ile yazın"
	case code >= 300 && code < 400:
		return nil, fmt.Sprintf("Dokploy yönlendirme döndürdü (HTTP %d)", code)
	}
	if code != http.StatusOK || json.Unmarshal(b, &ds) != nil || ds == nil {
		return nil, fmt.Sprintf("Yanıt Dokploy API'si gibi görünmüyor (HTTP %d)", code)
	}
	return ds, ""
}
