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

// Cloudflare Pages dağıtım sonucu izleyicisi. GET
// /client/v4/accounts/{hesap}/pages/projects/{proje}/deployments (Bearer API
// belirteci, Pages Read) ile projenin son 20 dağıtımı okunur (yeni önce).
// Varsayılan yalnız üretim (env=production); preview açıkken önizleme
// dağıtımları da sayılır. Dal verilirse yalnız deployment_trigger.metadata.branch
// o dal olanlar. Biten ilk dağıtım değerlendirilir: latest_stage.status failure
// çalışmıyor (aşama adı + commit iletisi); canceled canceled_down kapalıyken
// geçilir; deploy aşaması success değilse (idle, active, ara aşama success)
// süren sayılıp beklenmez. max_age_h > 0 ise en yeni biten dağıtım o kadar
// saatten eskiyse bayat. Hesap + proje ya da panelden yapıştırılan
// https://dash.cloudflare.com/{hesap}/pages/view/{proje} adresi. Yalnız okunur;
// yönlendirme izlenmez.

type CFPagesDeployConfig struct {
	Account      string `json:"account"`
	Project      string `json:"project"`
	Branch       string `json:"branch,omitempty"`
	Token        string `json:"token"`
	Preview      bool   `json:"preview"`
	MaxAgeH      int    `json:"max_age_h"`
	CanceledDown bool   `json:"canceled_down"`
}

type cfPagesDeployChecker struct{}

func init() { Register("cfpages_deploy", cfPagesDeployChecker{}) }

// cfPagesAPI testte httptest adresine çevrilir.
var cfPagesAPI = "https://api.cloudflare.com"

var (
	cfAccountRe = regexp.MustCompile(`^[0-9a-f]{32}$`)
	cfProjectRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,56}[a-z0-9])?$`)
)

func (cfPagesDeployChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CFPagesDeployConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	p := strings.TrimSpace(c.Project)
	if strings.Contains(p, "://") {
		u, err := url.Parse(p)
		if err != nil || strings.ToLower(u.Hostname()) != "dash.cloudflare.com" {
			return nil, invalid("Cloudflare Pages projesi ad ya da https://dash.cloudflare.com/<hesap>/pages/view/<proje> adresi olmalı")
		}
		// /{hesap}/pages/view/{proje}[/...] ya da /{hesap}/workers/pages/view/{proje}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		found := false
		for i := 1; i+1 < len(parts); i++ {
			if parts[i] == "view" && i >= 2 && parts[i-1] == "pages" {
				p, found = parts[i+1], true
				if strings.TrimSpace(c.Account) == "" {
					c.Account = parts[0]
				}
				break
			}
		}
		if !found {
			return nil, invalid("Cloudflare Pages projesi ad ya da https://dash.cloudflare.com/<hesap>/pages/view/<proje> adresi olmalı")
		}
	}
	c.Account = strings.ToLower(strings.TrimSpace(c.Account))
	if !cfAccountRe.MatchString(c.Account) {
		return nil, invalid("Cloudflare hesap kimliği 32 karakterlik onaltılık değer olmalı")
	}
	p = strings.ToLower(p)
	if p == "" {
		return nil, invalid("Cloudflare Pages proje adı gerekli")
	}
	if !cfProjectRe.MatchString(p) {
		return nil, invalid("Cloudflare Pages proje adı yalnız küçük harf, rakam ve tire içerebilir")
	}
	c.Project = p
	c.Branch = strings.TrimSpace(c.Branch)
	if len(c.Branch) > 255 || strings.ContainsAny(c.Branch, " \r\n\t") {
		return nil, invalid("Dal adı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Cloudflare API belirteci gerekli")
	}
	if len(c.Token) > 1000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Cloudflare API belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (cfPagesDeployChecker) Target(raw json.RawMessage) string {
	var c CFPagesDeployConfig
	json.Unmarshal(raw, &c)
	return "cfpages:" + c.Project
}

type cfPagesDeploy struct {
	ID          string `json:"id"`
	Environment string `json:"environment"`
	CreatedOn   string `json:"created_on"`
	ModifiedOn  string `json:"modified_on"`
	LatestStage struct {
		Name    string `json:"name"`
		Status  string `json:"status"`
		EndedOn string `json:"ended_on"`
	} `json:"latest_stage"`
	Trigger struct {
		Metadata struct {
			Branch        string `json:"branch"`
			CommitMessage string `json:"commit_message"`
		} `json:"metadata"`
	} `json:"deployment_trigger"`
}

type cfPagesResp struct {
	Success bool `json:"success"`
	Errors  []struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
	Result []cfPagesDeploy `json:"result"`
}

// cfPagesVerdict dağıtımları değerlendirir (saf; yeni önce).
func cfPagesVerdict(ds []cfPagesDeploy, c CFPagesDeployConfig, now time.Time) (bool, string) {
	name := c.Project
	if c.Branch != "" {
		name += " (" + c.Branch + ")"
	}
	for _, d := range ds {
		if !c.Preview && d.Environment != "production" {
			continue
		}
		if c.Branch != "" && d.Trigger.Metadata.Branch != c.Branch {
			continue
		}
		st := strings.ToLower(d.LatestStage.Status)
		switch {
		case st == "success" && strings.ToLower(d.LatestStage.Name) == "deploy":
		case st == "failure":
		case st == "canceled" || st == "cancelled":
			if !c.CanceledDown {
				continue
			}
		default: // idle, active, skipped, ara aşama success
			continue
		}
		var age time.Duration
		for _, ts := range []string{d.LatestStage.EndedOn, d.ModifiedOn, d.CreatedOn} {
			if at, err := time.Parse(time.RFC3339, ts); err == nil && ts != "" {
				if age = now.Sub(at); age < 0 {
					age = 0
				}
				break
			}
		}
		switch st {
		case "failure":
			stage := d.LatestStage.Name
			if stage == "" {
				stage = "?"
			}
			if t := netlifyFirstLine(d.Trigger.Metadata.CommitMessage, 100); t != "" {
				return false, fmt.Sprintf("Cloudflare Pages: %s dağıtımı %s aşamasında başarısız, %s önce (%s)", name, stage, ghAgo(age), t)
			}
			return false, fmt.Sprintf("Cloudflare Pages: %s dağıtımı %s aşamasında başarısız, %s önce", name, stage, ghAgo(age))
		case "canceled", "cancelled":
			return false, fmt.Sprintf("Cloudflare Pages: %s dağıtımı iptal edildi, %s önce", name, ghAgo(age))
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Cloudflare Pages: %s son dağıtım %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Cloudflare Pages: %s yayında, %s önce", name, ghAgo(age))
	}
	return false, fmt.Sprintf("Cloudflare Pages: %s için biten dağıtım yok", name)
}

func (cfPagesDeployChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CFPagesDeployConfig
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
		q.Set("env", "production")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		cfPagesAPI+"/client/v4/accounts/"+url.PathEscape(c.Account)+"/pages/projects/"+url.PathEscape(c.Project)+"/deployments?"+q.Encode(), nil)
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
		return res(false, "Cloudflare yetki reddi (HTTP 401): API belirtecini denetleyin")
	case resp.StatusCode == http.StatusForbidden:
		return res(false, "Cloudflare yetki reddi (HTTP 403): belirteçte bu hesap için Pages okuma izni yok")
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "Cloudflare Pages: proje bulunamadı (hesap kimliği ve proje adını denetleyin)")
	case resp.StatusCode == http.StatusTooManyRequests:
		return res(false, "Cloudflare istek sınırı aşıldı (HTTP 429): denetim aralığını artırın")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Cloudflare yönlendirme döndürdü (HTTP %d)", resp.StatusCode))
	}
	var r cfPagesResp
	if json.Unmarshal(b, &r) != nil || (r.Result == nil && len(r.Errors) == 0) {
		return res(false, fmt.Sprintf("Yanıt Cloudflare API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK || !r.Success {
		if len(r.Errors) > 0 {
			return res(false, fmt.Sprintf("Cloudflare API hatası %d: %s", r.Errors[0].Code, netlifyFirstLine(r.Errors[0].Message, 160)))
		}
		return res(false, fmt.Sprintf("Yanıt Cloudflare API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	up, msg := cfPagesVerdict(r.Result, c, time.Now())
	return res(up, msg)
}
