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

// DigitalOcean App Platform dağıtım izleyicisi. GET
// /v2/apps/{uygulama}/deployments?page=1&per_page=20 (Bearer kişisel erişim
// belirteci, app:read kapsamı yeterli) ile son 20 dağıtım okunur (yeni önce).
// Biten ilk dağıtım değerlendirilir: ACTIVE ve SUPERSEDED (sonradan yerine
// yenisi geçmiş) başarılı; ERROR çalışmıyor (hata veren adım + neden + tetik
// iletide); CANCELED canceled_down kapalıyken geçilir; süren aşamalar
// (PENDING_BUILD, BUILDING, PENDING_DEPLOY, DEPLOYING, UNKNOWN) beklenmez.
// max_age_h > 0 ise en yeni biten dağıtım o kadar saatten eskiyse bayat.
// Uygulama: UUID ya da https://cloud.digitalocean.com/apps/<uuid> adresi.
// Belirteç iletiye yazılmaz. Yönlendirme izlenmez.

type DOAppDeployConfig struct {
	App          string `json:"app"`
	Token        string `json:"token"`
	MaxAgeH      int    `json:"max_age_h"`
	CanceledDown bool   `json:"canceled_down"`
}

type doAppDeployChecker struct{}

func init() { Register("doapp_deploy", doAppDeployChecker{}) }

// doAPI testte httptest adresine çevrilir.
var doAPI = "https://api.digitalocean.com"

var doAppIDRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func (doAppDeployChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c DOAppDeployConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	s := strings.ToLower(strings.TrimSpace(c.App))
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || u.Hostname() != "cloud.digitalocean.com" {
			return nil, invalid("DigitalOcean uygulaması UUID ya da https://cloud.digitalocean.com/apps/<uuid> adresi olmalı")
		}
		s = ""
		for _, p := range strings.Split(strings.Trim(u.Path, "/"), "/") {
			if doAppIDRe.MatchString(p) {
				s = p
				break
			}
		}
		if s == "" {
			return nil, invalid("DigitalOcean uygulaması UUID ya da https://cloud.digitalocean.com/apps/<uuid> adresi olmalı")
		}
	}
	if s == "" {
		return nil, invalid("DigitalOcean uygulama kimliği gerekli")
	}
	if !doAppIDRe.MatchString(s) {
		return nil, invalid("DigitalOcean uygulama kimliği UUID biçiminde olmalı")
	}
	c.App = s
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("DigitalOcean erişim belirteci gerekli")
	}
	if len(c.Token) > 1000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("DigitalOcean erişim belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (doAppDeployChecker) Target(raw json.RawMessage) string {
	var c DOAppDeployConfig
	json.Unmarshal(raw, &c)
	return "doapp:" + c.App
}

type doAppStep struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Reason *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"reason"`
	Steps []doAppStep `json:"steps"`
}

type doAppDeployment struct {
	ID       string `json:"id"`
	Cause    string `json:"cause"`
	Phase    string `json:"phase"`
	Progress *struct {
		Steps []doAppStep `json:"steps"`
	} `json:"progress"`
	CreatedAt          string `json:"created_at"`
	UpdatedAt          string `json:"updated_at"`
	PhaseLastUpdatedAt string `json:"phase_last_updated_at"`
}

// doAppErrStep hata veren en derin adımın adını ve nedenini döndürür.
func doAppErrStep(steps []doAppStep) (string, string) {
	for _, s := range steps {
		if !strings.EqualFold(s.Status, "ERROR") {
			continue
		}
		name, reason := s.Name, ""
		if s.Reason != nil {
			reason = s.Reason.Message
			if reason == "" {
				reason = s.Reason.Code
			}
		}
		if n, r := doAppErrStep(s.Steps); n != "" {
			name = n
			if r != "" {
				reason = r
			}
		}
		return name, reason
	}
	return "", ""
}

// doAppVerdict dağıtımları değerlendirir (saf; yeni önce).
func doAppVerdict(ds []doAppDeployment, c DOAppDeployConfig, now time.Time) (bool, string) {
	name := c.App
	if len(name) > 8 {
		name = name[:8]
	}
	for _, d := range ds {
		bad, canceled := false, false
		switch strings.ToUpper(d.Phase) {
		case "ACTIVE", "SUPERSEDED":
		case "ERROR":
			bad = true
		case "CANCELED", "CANCELLED":
			if !c.CanceledDown {
				continue
			}
			bad, canceled = true, true
		default: // UNKNOWN, PENDING_BUILD, BUILDING, PENDING_DEPLOY, DEPLOYING
			continue
		}
		var age time.Duration
		for _, ts := range []string{d.PhaseLastUpdatedAt, d.UpdatedAt, d.CreatedAt} {
			if at, err := time.Parse(time.RFC3339, ts); err == nil && ts != "" {
				if age = now.Sub(at); age < 0 {
					age = 0
				}
				break
			}
		}
		if canceled {
			return false, fmt.Sprintf("DigitalOcean: %s dağıtımı iptal edildi, %s önce", name, ghAgo(age))
		}
		if bad {
			step, reason := "", ""
			if d.Progress != nil {
				step, reason = doAppErrStep(d.Progress.Steps)
			}
			detail := netlifyFirstLine(reason, 120)
			if detail == "" {
				detail = netlifyFirstLine(d.Cause, 100)
			}
			if step != "" && detail != "" {
				return false, fmt.Sprintf("DigitalOcean: %s dağıtımı başarısız (%s adımı), %s önce: %s", name, step, ghAgo(age), detail)
			}
			if step != "" {
				return false, fmt.Sprintf("DigitalOcean: %s dağıtımı başarısız (%s adımı), %s önce", name, step, ghAgo(age))
			}
			if detail != "" {
				return false, fmt.Sprintf("DigitalOcean: %s dağıtımı başarısız, %s önce: %s", name, ghAgo(age), detail)
			}
			return false, fmt.Sprintf("DigitalOcean: %s dağıtımı başarısız, %s önce", name, ghAgo(age))
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("DigitalOcean: %s son dağıtım %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("DigitalOcean: %s yayında, %s önce", name, ghAgo(age))
	}
	return false, fmt.Sprintf("DigitalOcean: %s için biten dağıtım yok", name)
}

func (doAppDeployChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c DOAppDeployConfig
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
		doAPI+"/v2/apps/"+url.PathEscape(c.App)+"/deployments?page=1&per_page=20", nil)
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
	case resp.StatusCode == http.StatusUnauthorized:
		return res(false, "DigitalOcean yetki reddi (HTTP 401): erişim belirtecini denetleyin")
	case resp.StatusCode == http.StatusForbidden:
		return res(false, "DigitalOcean yetki reddi (HTTP 403): belirtecin app:read kapsamı yok")
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "DigitalOcean: uygulama bulunamadı (kimliği denetleyin)")
	case resp.StatusCode == http.StatusTooManyRequests:
		return res(false, "DigitalOcean istek sınırı aşıldı (HTTP 429): denetim aralığını artırın")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("DigitalOcean yönlendirme döndürdü (HTTP %d)", resp.StatusCode))
	}
	var body struct {
		Deployments *[]doAppDeployment `json:"deployments"`
		Meta        *json.RawMessage   `json:"meta"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &body) != nil || (body.Deployments == nil && body.Meta == nil) {
		return res(false, fmt.Sprintf("Yanıt DigitalOcean API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var ds []doAppDeployment
	if body.Deployments != nil {
		ds = *body.Deployments
	}
	up, msg := doAppVerdict(ds, c, time.Now())
	return res(up, msg)
}
