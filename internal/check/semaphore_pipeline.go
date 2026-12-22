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
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Semaphore CI boru hattı sonucu izleyicisi. Proje adı verilirse önce
// GET /api/v1alpha/projects/{ad} ile kimliği bulunur (UUID verilirse doğrudan
// kullanılır), sonra GET /api/v1alpha/pipelines?project_id=..[&branch_name=]
// ile son boru hatları okunur (yeni önce). Biten (state DONE) ilk boru hattı
// değerlendirilir: FAILED çalışmıyor; stopped_down açıkken elle durdurulan
// (STOPPED) da hata, kapalıyken geçilir; otomatik iptal (CANCELED) hep
// geçilir. Çekme isteği boru hatları (dal adı pull-request-N) sayılmaz.
// max_age_h > 0 ise son boru hattı o kadar saatten eskiyse bayat. Belirteç
// zorunlu ("Authorization: Token ..."). Yalnız okunur; yönlendirme izlenmez.

type SemaphorePipelineConfig struct {
	URL         string `json:"url"`
	Project     string `json:"project"`
	Branch      string `json:"branch,omitempty"`
	Token       string `json:"token"`
	MaxAgeH     int    `json:"max_age_h"`
	StoppedDown bool   `json:"stopped_down"`
	IgnoreTLS   bool   `json:"ignore_tls"`
}

type semaphorePipelineChecker struct{}

func init() { Register("semaphore_pipeline", semaphorePipelineChecker{}) }

var (
	semaphoreOrgRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	semaphoreProjRe = regexp.MustCompile(`^[A-Za-z0-9_.\-]{1,100}$`)
	semaphoreUUIDRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

func (semaphorePipelineChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c SemaphorePipelineConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, "/api/v1alpha"), "/")
	if c.URL == "" {
		return nil, invalid("Semaphore adresi gerekli (https://<kuruluş>.semaphoreci.com)")
	}
	// Yalnız kuruluş adı yazıldıysa adres tamamlanır.
	if semaphoreOrgRe.MatchString(strings.ToLower(c.URL)) {
		c.URL = "https://" + strings.ToLower(c.URL) + ".semaphoreci.com"
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Semaphore adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Semaphore adresinde sorgu ya da kimlik olmamalı")
	}
	// Arayüzden kopyalanan adresin yolu atılır (semaphoreci.com kökünde API).
	if strings.HasSuffix(strings.ToLower(u.Hostname()), ".semaphoreci.com") {
		c.URL = u.Scheme + "://" + u.Host
	}
	p := strings.TrimSpace(c.Project)
	// https://<kuruluş>.semaphoreci.com/projects/<ad> yapıştırılırsa ad alınır.
	if strings.Contains(p, "://") {
		if pu, err := url.Parse(p); err == nil {
			parts := strings.Split(strings.Trim(pu.Path, "/"), "/")
			for i, s := range parts {
				if s == "projects" && i+1 < len(parts) {
					p = parts[i+1]
					break
				}
			}
		}
	}
	p = strings.Trim(p, "/")
	if p == "" {
		return nil, invalid("Semaphore proje adı gerekli")
	}
	if !semaphoreProjRe.MatchString(p) || strings.Contains(p, "..") {
		return nil, invalid("Semaphore proje adı geçersiz")
	}
	c.Project = p
	c.Branch = strings.TrimSpace(c.Branch)
	if len(c.Branch) > 255 || strings.ContainsAny(c.Branch, " \r\n\t") {
		return nil, invalid("Dal adı geçersiz")
	}
	c.Token = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.Token), "Token "))
	if c.Token == "" {
		return nil, invalid("Semaphore API belirteci gerekli")
	}
	if len(c.Token) > 1000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Semaphore API belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (semaphorePipelineChecker) Target(raw json.RawMessage) string {
	var c SemaphorePipelineConfig
	json.Unmarshal(raw, &c)
	h := c.URL
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		h = u.Host
	}
	return h + "/" + c.Project
}

// semaphoreTime v1alpha zaman alanı: {"seconds":..,"nanos":..} ya da metin
// (RFC3339 veya unix saniye). Çözülemezse sıfır.
type semaphoreTime time.Time

func (t *semaphoreTime) UnmarshalJSON(b []byte) error {
	var o struct {
		Seconds json.Number `json:"seconds"`
	}
	if json.Unmarshal(b, &o) == nil && o.Seconds != "" {
		if n, err := o.Seconds.Int64(); err == nil && n > 0 {
			*t = semaphoreTime(time.Unix(n, 0))
		}
		return nil
	}
	var s string
	if json.Unmarshal(b, &s) == nil {
		if tt, err := time.Parse(time.RFC3339, s); err == nil {
			*t = semaphoreTime(tt)
		} else if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
			*t = semaphoreTime(time.Unix(n, 0))
		}
	}
	return nil
}

type semaphorePipeline struct {
	Name         string        `json:"name"`
	State        string        `json:"state"`  // QUEUING, PENDING, RUNNING, STOPPING, DONE
	Result       string        `json:"result"` // PASSED, FAILED, STOPPED, CANCELED
	ResultReason string        `json:"result_reason"`
	BranchName   string        `json:"branch_name"`
	YAMLFile     string        `json:"yaml_file_name"`
	DoneAt       semaphoreTime `json:"done_at"`
}

// semaphorePipelineVerdict boru hatlarını değerlendirir (saf; yeni önce).
func semaphorePipelineVerdict(ps []semaphorePipeline, c SemaphorePipelineConfig, now time.Time) (bool, string) {
	name := c.Project
	if c.Branch != "" {
		name += " (" + c.Branch + ")"
	}
	for _, p := range ps {
		if strings.HasPrefix(p.BranchName, "pull-request-") {
			continue
		}
		if c.Branch != "" && p.BranchName != c.Branch {
			continue
		}
		if !strings.EqualFold(p.State, "DONE") {
			continue
		}
		res := strings.ToUpper(p.Result)
		bad := false
		switch res {
		case "PASSED":
		case "FAILED":
			bad = true
		case "STOPPED":
			if !c.StoppedDown {
				continue
			}
			bad = true
		default: // CANCELED ve bilinmeyen
			continue
		}
		var age time.Duration
		if d := time.Time(p.DoneAt); !d.IsZero() {
			if age = now.Sub(d); age < 0 {
				age = 0
			}
		}
		pl := p.Name
		if pl == "" {
			pl = p.YAMLFile
		}
		if bad {
			reason := strings.ToLower(p.ResultReason)
			if reason == "" {
				return false, fmt.Sprintf("Semaphore: %s %q başarısız: %s, %s önce", name, pl, strings.ToLower(res), ghAgo(age))
			}
			return false, fmt.Sprintf("Semaphore: %s %q başarısız: %s (%s), %s önce", name, pl, strings.ToLower(res), reason, ghAgo(age))
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Semaphore: %s son boru hattı %s önce, en fazla %d sa olmalı", name, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("Semaphore: %s %q sonuç passed, %s önce", name, pl, ghAgo(age))
	}
	return false, fmt.Sprintf("Semaphore: %s için biten boru hattı yok", name)
}

func (semaphorePipelineChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c SemaphorePipelineConfig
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
	get := func(path string) ([]byte, string, bool) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/v1alpha/"+path, nil)
		if err != nil {
			return nil, describeErr(ctx, err), false
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", "Token "+c.Token)
		resp, err := client.Do(req)
		if err != nil {
			return nil, describeErr(ctx, err), false
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		switch {
		case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
			return nil, fmt.Sprintf("Semaphore yetki reddi (HTTP %d): API belirtecini ve proje erişimini denetleyin", resp.StatusCode), false
		case resp.StatusCode == http.StatusNotFound:
			return nil, "Semaphore: proje bulunamadı (kuruluş adresini ve proje adını denetleyin)", false
		case resp.StatusCode >= 300 && resp.StatusCode < 400:
			return nil, fmt.Sprintf("Semaphore yönlendirme döndürdü (HTTP %d): adresi denetleyin", resp.StatusCode), false
		case resp.StatusCode != http.StatusOK:
			return nil, fmt.Sprintf("Yanıt Semaphore API'si gibi görünmüyor (HTTP %d)", resp.StatusCode), false
		}
		return b, "", true
	}
	id := c.Project
	if !semaphoreUUIDRe.MatchString(id) {
		b, msg, ok := get("projects/" + url.PathEscape(c.Project))
		if !ok {
			return res(false, msg)
		}
		var pr struct {
			Metadata struct {
				ID string `json:"id"`
			} `json:"metadata"`
		}
		if json.Unmarshal(b, &pr) != nil || pr.Metadata.ID == "" {
			return res(false, fmt.Sprintf("Yanıt Semaphore API'si gibi görünmüyor (HTTP %d)", 200))
		}
		id = pr.Metadata.ID
	}
	q := url.Values{"project_id": {id}}
	if c.Branch != "" {
		q.Set("branch_name", c.Branch)
	}
	b, msg, ok := get("pipelines?" + q.Encode())
	if !ok {
		return res(false, msg)
	}
	var ps []semaphorePipeline
	if json.Unmarshal(b, &ps) != nil {
		return res(false, fmt.Sprintf("Yanıt Semaphore API'si gibi görünmüyor (HTTP %d)", 200))
	}
	up, m := semaphorePipelineVerdict(ps, c, time.Now())
	return res(up, m)
}
