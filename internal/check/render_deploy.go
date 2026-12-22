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

// Render servis dağıtımı izleyicisi. GET /v1/services/{servis}/deploys?limit=20
// (Bearer API anahtarı) ile servisin son 20 dağıtımı okunur (yeni önce).
// Render servisi tek dala bağlı olduğundan dal süzgeci yok. Biten ilk
// dağıtım değerlendirilir: live ve deactivated (sonradan yerine yenisi geçmiş)
// başarılı; build_failed, update_failed, pre_deploy_failed çalışmıyor (commit
// iletisi iletide); canceled canceled_down kapalıyken geçilir; süren durumlar
// (created, queued, build_in_progress, update_in_progress,
// pre_deploy_in_progress) beklenmez. max_age_h > 0 ise en yeni biten dağıtım o
// kadar saatten eskiyse bayat. Servis: kimlik (srv-..., crn-...) ya da
// https://dashboard.render.com/<tür>/<kimlik> adresi. Render API anahtarının
// salt okunur türü yok (tüm hesaba yetkili); izleyici yalnız GET yapar,
// anahtar sır olarak saklanır ve iletiye yazılmaz. Yönlendirme izlenmez.

type RenderDeployConfig struct {
	Service      string `json:"service"`
	Token        string `json:"token"`
	MaxAgeH      int    `json:"max_age_h"`
	CanceledDown bool   `json:"canceled_down"`
}

type renderDeployChecker struct{}

func init() { Register("render_deploy", renderDeployChecker{}) }

// renderAPI testte httptest adresine çevrilir.
var renderAPI = "https://api.render.com"

var renderIDRe = regexp.MustCompile(`^(srv|crn)-[a-z0-9]{8,40}$`)

func (renderDeployChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c RenderDeployConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	s := strings.TrimSpace(c.Service)
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || strings.ToLower(u.Hostname()) != "dashboard.render.com" {
			return nil, invalid("Render servisi srv-... kimliği ya da https://dashboard.render.com/<tür>/<kimlik> adresi olmalı")
		}
		s = ""
		for _, p := range strings.Split(strings.Trim(u.Path, "/"), "/") {
			if renderIDRe.MatchString(strings.ToLower(p)) {
				s = p
				break
			}
		}
		if s == "" {
			return nil, invalid("Render servisi srv-... kimliği ya da https://dashboard.render.com/<tür>/<kimlik> adresi olmalı")
		}
	}
	s = strings.ToLower(s)
	if s == "" {
		return nil, invalid("Render servis kimliği gerekli")
	}
	if !renderIDRe.MatchString(s) {
		return nil, invalid("Render servis kimliği srv- ya da crn- ile başlamalı")
	}
	c.Service = s
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Render API anahtarı gerekli")
	}
	if len(c.Token) > 1000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Render API anahtarı geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (renderDeployChecker) Target(raw json.RawMessage) string {
	var c RenderDeployConfig
	json.Unmarshal(raw, &c)
	return "render:" + c.Service
}

type renderDeploy struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Commit *struct {
		ID      string `json:"id"`
		Message string `json:"message"`
	} `json:"commit"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
	FinishedAt string `json:"finishedAt"`
}

type renderDeployItem struct {
	Deploy *renderDeploy `json:"deploy"`
}

// renderVerdict dağıtımları değerlendirir (saf; yeni önce).
func renderVerdict(ds []renderDeploy, c RenderDeployConfig, now time.Time) (bool, string) {
	name := c.Service
	for _, d := range ds {
		var withMsg, noMsg string
		bad, canceled := false, false
		switch strings.ToLower(d.Status) {
		case "live", "deactivated":
		case "build_failed":
			bad, withMsg, noMsg = true, "Render: %s dağıtımı başarısız (derleme), %s önce: %s", "Render: %s dağıtımı başarısız (derleme), %s önce"
		case "update_failed":
			bad, withMsg, noMsg = true, "Render: %s dağıtımı başarısız (güncelleme), %s önce: %s", "Render: %s dağıtımı başarısız (güncelleme), %s önce"
		case "pre_deploy_failed":
			bad, withMsg, noMsg = true, "Render: %s dağıtımı başarısız (ön dağıtım komutu), %s önce: %s", "Render: %s dağıtımı başarısız (ön dağıtım komutu), %s önce"
		case "canceled", "cancelled":
			if !c.CanceledDown {
				continue
			}
			bad, canceled = true, true
		default: // created, queued, build_in_progress, update_in_progress, pre_deploy_in_progress ...
			continue
		}
		var age time.Duration
		for _, ts := range []string{d.FinishedAt, d.UpdatedAt, d.CreatedAt} {
			if at, err := time.Parse(time.RFC3339, ts); err == nil && ts != "" {
				if age = now.Sub(at); age < 0 {
					age = 0
				}
				break
			}
		}
		if bad {
			if canceled {
				return false, fmt.Sprintf("Render: %s dağıtımı iptal edildi, %s önce", name, ghAgo(age))
			}
			msg := ""
			if d.Commit != nil {
				msg = netlifyFirstLine(d.Commit.Message, 100)
			}
			if msg != "" {
				return false, fmt.Sprintf(withMsg, name, ghAgo(age), msg)
			}
			return false, fmt.Sprintf(noMsg, name, ghAgo(age))
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Render: %s son dağıtım %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Render: %s yayında, %s önce", name, ghAgo(age))
	}
	return false, fmt.Sprintf("Render: %s için biten dağıtım yok", name)
}

func (renderDeployChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c RenderDeployConfig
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
		renderAPI+"/v1/services/"+url.PathEscape(c.Service)+"/deploys?limit=20", nil)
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
		return res(false, "Render yetki reddi (HTTP 401): API anahtarını denetleyin")
	case resp.StatusCode == http.StatusForbidden:
		return res(false, "Render yetki reddi (HTTP 403): anahtarın bu servise erişimi yok")
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "Render: servis bulunamadı (kimliği denetleyin)")
	case resp.StatusCode == http.StatusTooManyRequests:
		return res(false, "Render istek sınırı aşıldı (HTTP 429): denetim aralığını artırın")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Render yönlendirme döndürdü (HTTP %d)", resp.StatusCode))
	}
	var items []renderDeployItem
	if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &items) != nil || items == nil {
		return res(false, fmt.Sprintf("Yanıt Render API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	ds := make([]renderDeploy, 0, len(items))
	for _, it := range items {
		if it.Deploy != nil {
			ds = append(ds, *it.Deploy)
		}
	}
	up, msg := renderVerdict(ds, c, time.Now())
	return res(up, msg)
}
