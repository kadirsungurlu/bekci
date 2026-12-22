package check

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Koyeb dağıtım sonucu izleyicisi. REST API
// (GET https://app.koyeb.com/v1/deployments?service_id=<id>&limit=20, Bearer)
// ile servisin son 20 dağıtımı okunur ve oluşturulma zamanına göre yeni önce
// sıralanır. Süren dağıtım (PENDING, PROVISIONING, SCHEDULED, ALLOCATING,
// STARTING, CANCELING, STOPPING) beklenmez; STASHED (yerine yenisi geçti)
// geçilir; CANCELED canceled_down kapalıyken geçilir. Biten ilk dağıtım:
// HEALTHY ve SLEEPING (ölçeği sıfıra inmiş) başarılı; ERROR/ERRORING
// (derleme ya da dağıtım başarısız), UNHEALTHY (sağlık denetimi geçmiyor),
// DEGRADED (bazı örnekler sağlıksız) ve STOPPED (servis duraklatıldı)
// çalışmıyor; iletide Koyeb'in son iletisi, yoksa commit iletisinin ilk
// satırı. max_age_h > 0 ise en yeni biten dağıtım o kadar saatten eskiyse
// bayat. Servis: UUID ya da app.koyeb.com/.../services/<id> adresi. Koyeb
// belirteçlerinin salt okunur türü yok; izleyici yalnız GET yapar, belirteç
// sır olarak saklanır, iletiye yazılmaz. Yönlendirme izlenmez.

type KoyebDeployConfig struct {
	Service      string `json:"service"`
	Token        string `json:"token"`
	CanceledDown bool   `json:"canceled_down"`
	MaxAgeH      int    `json:"max_age_h"`
}

type koyebDeployChecker struct{}

func init() { Register("koyeb_deploy", koyebDeployChecker{}) }

// koyebAPI testte httptest adresine çevrilir.
var koyebAPI = "https://app.koyeb.com"

const koyebServiceMsg = "Koyeb servisi UUID ya da https://app.koyeb.com/.../services/<kimlik> adresi olmalı"

func (koyebDeployChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c KoyebDeployConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	s := strings.TrimSpace(c.Service)
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		h := ""
		if err == nil {
			h = strings.ToLower(u.Hostname())
		}
		if h != "app.koyeb.com" {
			return nil, invalid(koyebServiceMsg)
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		s = ""
		for i := 0; i+1 < len(parts); i++ {
			if parts[i] == "services" {
				s = parts[i+1]
			}
		}
	}
	s = strings.ToLower(s)
	if s == "" {
		return nil, invalid("Koyeb servis kimliği gerekli")
	}
	if !railwayUUIDRe.MatchString(s) {
		return nil, invalid(koyebServiceMsg)
	}
	c.Service = s
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Koyeb API belirteci gerekli")
	}
	if len(c.Token) > 1000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Koyeb API belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (koyebDeployChecker) Target(raw json.RawMessage) string {
	var c KoyebDeployConfig
	json.Unmarshal(raw, &c)
	return "koyeb:" + c.Service
}

type koyebDeploy struct {
	ID        string   `json:"id"`
	Status    string   `json:"status"`
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at"`
	Messages  []string `json:"messages"`
	Metadata  struct {
		Trigger struct {
			Git struct {
				Message string `json:"message"`
			} `json:"git"`
		} `json:"trigger"`
	} `json:"metadata"`
}

// note Koyeb'in son boş olmayan iletisi, yoksa commit iletisi (ilk satır).
func (d koyebDeploy) note() string {
	for i := len(d.Messages) - 1; i >= 0; i-- {
		if m := netlifyFirstLine(d.Messages[i], 120); m != "" {
			return m
		}
	}
	return netlifyFirstLine(d.Metadata.Trigger.Git.Message, 100)
}

// koyebVerdict dağıtımları değerlendirir (saf; yeni önce).
func koyebVerdict(ds []koyebDeploy, c KoyebDeployConfig, now time.Time) (bool, string) {
	name := c.Service[:8]
	for _, d := range ds {
		st := strings.ToUpper(d.Status)
		var f [2]string // iletili, iletisiz biçim
		switch st {
		case "HEALTHY", "SLEEPING":
		case "ERROR", "ERRORING":
			f = [2]string{"Koyeb: %s son dağıtımı başarısız, %s önce: %s", "Koyeb: %s son dağıtımı başarısız, %s önce"}
		case "UNHEALTHY":
			f = [2]string{"Koyeb: %s son dağıtımı sağlıksız, %s önce: %s", "Koyeb: %s son dağıtımı sağlıksız, %s önce"}
		case "DEGRADED":
			f = [2]string{"Koyeb: %s son dağıtımında bazı örnekler sağlıksız, %s önce: %s", "Koyeb: %s son dağıtımında bazı örnekler sağlıksız, %s önce"}
		case "STOPPED":
			f = [2]string{"Koyeb: %s servisi durduruldu, %s önce: %s", "Koyeb: %s servisi durduruldu, %s önce"}
		case "CANCELED":
			if !c.CanceledDown {
				continue
			}
			f = [2]string{"Koyeb: %s son dağıtımı iptal edildi, %s önce: %s", "Koyeb: %s son dağıtımı iptal edildi, %s önce"}
		default:
			continue // süren, STASHED
		}
		var age time.Duration
		for _, ts := range []string{d.CreatedAt, d.UpdatedAt} {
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
			return false, fmt.Sprintf("Koyeb: %s son dağıtım %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Koyeb: %s dağıtımı yayında, %s önce", name, ghAgo(age))
	}
	return false, fmt.Sprintf("Koyeb: %s için biten dağıtım yok", name)
}

func (koyebDeployChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c KoyebDeployConfig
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
	u := koyebAPI + "/v1/deployments?service_id=" + url.QueryEscape(c.Service) + "&limit=20"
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
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return res(false, fmt.Sprintf("Koyeb yetki reddi (HTTP %d): API belirtecini denetleyin", resp.StatusCode))
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "Koyeb: servis bulunamadı (kimliği ve belirtecin kuruluşunu denetleyin)")
	case resp.StatusCode == http.StatusTooManyRequests:
		return res(false, "Koyeb istek sınırı aşıldı (HTTP 429): denetim aralığını artırın")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Koyeb yönlendirme döndürdü (HTTP %d)", resp.StatusCode))
	}
	var out struct {
		Deployments *[]koyebDeploy `json:"deployments"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &out) != nil || out.Deployments == nil {
		return res(false, fmt.Sprintf("Yanıt Koyeb API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	ds := *out.Deployments
	sort.SliceStable(ds, func(i, j int) bool { return ds[i].CreatedAt > ds[j].CreatedAt })
	up, msg := koyebVerdict(ds, c, time.Now())
	return res(up, msg)
}
