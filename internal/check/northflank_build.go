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

// Northflank servis derleme sonucu izleyicisi. REST API
// (GET https://api.northflank.com/v1/projects/<proje>/services/<servis>/build?per_page=20,
// "Authorization: Bearer", yalnız okuma yetkili API rolü yeter) servisin son
// derlemeleri okunur, oluşturulma zamanına göre yeni önce sıralanır. Süren
// derleme (PENDING, CLONING, BUILDING, UPLOADING ...) beklenmez; ABORTED
// canceled_down kapalıyken geçilir. Biten ilk derleme: SUCCESS başarılı,
// FAILURE çalışmıyor (iletide commit iletisinin ilk satırı, yoksa kısa
// commit). branch verilirse yalnız o dalın derlemeleri sayılır. max_age_h > 0
// ise en yeni biten derleme o kadar saatten eskiyse bayat. Servis: kimlik ya
// da panelde servis açıkken tarayıcı adresi
// (app.northflank.com/t/<ekip>/project/<proje>/services/<servis>); adres
// verilirse proje oradan alınır. Yalnız GET, belirteç sır, yönlendirme
// izlenmez.

type NorthflankBuildConfig struct {
	Project      string `json:"project"`
	Service      string `json:"service"`
	Token        string `json:"token"`
	Branch       string `json:"branch"`
	CanceledDown bool   `json:"canceled_down"`
	MaxAgeH      int    `json:"max_age_h"`
}

type northflankBuildChecker struct{}

func init() { Register("northflank_build", northflankBuildChecker{}) }

// northflankAPI testte değişir.
var northflankAPI = "https://api.northflank.com"

var northflankIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

const northflankSvcMsg = "Northflank servisi kimlik ya da panelde servis açıkken tarayıcı adresi (app.northflank.com/t/<ekip>/project/<proje>/services/<servis>) olmalı"

func (northflankBuildChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c NorthflankBuildConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	s := strings.TrimSpace(c.Service)
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
			return nil, invalid(northflankSvcMsg)
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		s = ""
		proj := ""
		for i := 0; i+1 < len(parts); i++ {
			switch parts[i] {
			case "project", "projects":
				proj = parts[i+1]
			case "services":
				if s == "" {
					s = parts[i+1]
				}
			}
		}
		if s == "" || proj == "" {
			return nil, invalid(northflankSvcMsg)
		}
		c.Project = proj
	}
	c.Project = strings.ToLower(strings.TrimSpace(c.Project))
	s = strings.ToLower(s)
	if s == "" {
		return nil, invalid("Northflank servis kimliği gerekli")
	}
	if !northflankIDRe.MatchString(s) {
		return nil, invalid(northflankSvcMsg)
	}
	c.Service = s
	if c.Project == "" {
		return nil, invalid("Northflank proje kimliği gerekli")
	}
	if !northflankIDRe.MatchString(c.Project) {
		return nil, invalid("Northflank proje kimliği küçük harf, rakam ve tire içermeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Northflank API belirteci gerekli")
	}
	if len(c.Token) > 4000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Northflank API belirteci geçersiz")
	}
	c.Branch = strings.TrimSpace(c.Branch)
	if len(c.Branch) > 255 || strings.ContainsAny(c.Branch, " \t\r\n") {
		return nil, invalid("Dal adı geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (northflankBuildChecker) Target(raw json.RawMessage) string {
	var c NorthflankBuildConfig
	json.Unmarshal(raw, &c)
	return "northflank:" + c.Project + "/" + c.Service
}

type northflankBuild struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	Success     *bool  `json:"success"`
	Concluded   bool   `json:"concluded"`
	Sha         string `json:"sha"`
	Branch      string `json:"branch"`
	Message     string `json:"message"`
	CreatedAt   string `json:"createdAt"`
	ConcludedAt string `json:"concludedAt"`
}

func (b northflankBuild) note() string {
	if m := netlifyFirstLine(b.Message, 100); m != "" {
		return m
	}
	if c := strings.TrimSpace(b.Sha); c != "" {
		if len(c) > 7 {
			c = c[:7]
		}
		return "commit " + c
	}
	return ""
}

// northflankBuildVerdict derlemeleri değerlendirir (saf; yeni önce).
func northflankBuildVerdict(bs []northflankBuild, c NorthflankBuildConfig, now time.Time) (bool, string) {
	name := c.Service
	if c.Branch != "" {
		name += " (" + c.Branch + ")"
	}
	for _, b := range bs {
		if c.Branch != "" && b.Branch != c.Branch {
			continue
		}
		var f [2]string // iletili, iletisiz biçim
		st := strings.ToUpper(strings.TrimSpace(b.Status))
		switch {
		case st == "SUCCESS":
		case st == "FAILURE" || st == "FAILED" || st == "ERROR":
			f = [2]string{"Northflank: %s son derlemesi başarısız, %s önce: %s", "Northflank: %s son derlemesi başarısız, %s önce"}
		case st == "ABORTED" || strings.HasPrefix(st, "CANCEL"):
			if !c.CanceledDown {
				continue
			}
			f = [2]string{"Northflank: %s son derlemesi iptal edildi, %s önce: %s", "Northflank: %s son derlemesi iptal edildi, %s önce"}
		case st == "" && b.Concluded && b.Success != nil:
			if !*b.Success {
				f = [2]string{"Northflank: %s son derlemesi başarısız, %s önce: %s", "Northflank: %s son derlemesi başarısız, %s önce"}
			}
		default:
			continue // süren derleme
		}
		var age time.Duration
		for _, ts := range []string{b.ConcludedAt, b.CreatedAt} {
			if at, err := time.Parse(time.RFC3339, strings.TrimSpace(ts)); err == nil {
				if age = now.Sub(at); age < 0 {
					age = 0
				}
				break
			}
		}
		if f[0] != "" {
			if m := b.note(); m != "" {
				return false, fmt.Sprintf(f[0], name, ghAgo(age), m)
			}
			return false, fmt.Sprintf(f[1], name, ghAgo(age))
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Northflank: %s son derleme %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Northflank: %s derlemesi başarılı, %s önce", name, ghAgo(age))
	}
	return false, fmt.Sprintf("Northflank: %s için biten derleme yok", name)
}

func (northflankBuildChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c NorthflankBuildConfig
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
	u := northflankAPI + "/v1/projects/" + url.PathEscape(c.Project) + "/services/" + url.PathEscape(c.Service) + "/build?per_page=20"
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
		return res(false, fmt.Sprintf("Northflank yetki reddi (HTTP %d): API belirtecini ve rolün derleme okuma iznini denetleyin", resp.StatusCode))
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "Northflank: proje ya da servis bulunamadı (kimlikleri denetleyin)")
	case resp.StatusCode == http.StatusTooManyRequests:
		return res(false, "Northflank istek sınırı aşıldı (HTTP 429): denetim aralığını artırın")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Northflank yönlendirme döndürdü (HTTP %d)", resp.StatusCode))
	}
	var body struct {
		Data *struct {
			Builds []northflankBuild `json:"builds"`
		} `json:"data"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &body) != nil || body.Data == nil || body.Data.Builds == nil {
		return res(false, fmt.Sprintf("Yanıt Northflank API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	bs := body.Data.Builds
	sort.SliceStable(bs, func(i, j int) bool {
		a, _ := time.Parse(time.RFC3339, bs[i].CreatedAt)
		b, _ := time.Parse(time.RFC3339, bs[j].CreatedAt)
		return a.After(b)
	})
	up, msg := northflankBuildVerdict(bs, c, time.Now())
	return res(up, msg)
}
