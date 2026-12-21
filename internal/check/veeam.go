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

// Veeam Backup & Replication REST izleyicisi (v12+, varsayılan port 9419).
// POST /api/oauth2/token (grant_type=password) ile belirteç alınır, her
// istekte x-api-version başlığı (varsayılan 1.1-rev0) gönderilir.
// GET /api/v1/jobs/states (skip/limit sayfalı, en çok 20 sayfa) okunur;
// devre dışı iş sayılmaz. lastResult Failed iş sayısı max_failed sınırını
// aşarsa down, ilk 5 ad iletide. Warning iletide sayılır; warn_down açıksa
// uyarılı iş de down yapar. jobs (virgülle, sonda * önek) süzgeci iş adına
// uygulanır; uyan yoksa down. Sağlıklıyken /api/v1/serverInfo sürümü
// iletiye eklenir. Sonda POST /api/oauth2/logout ile oturum kapatılır.
// Yönlendirme izlenmez.

type VeeamConfig struct {
	URL        string `json:"url"` // ör. https://vbr.ornek.com:9419
	Username   string `json:"username"`
	Password   string `json:"password,omitempty"`
	APIVersion string `json:"api_version,omitempty"`
	MaxFailed  int    `json:"max_failed"`
	WarnDown   bool   `json:"warn_down"`
	Jobs       string `json:"jobs,omitempty"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type veeamChecker struct{}

func init() { Register("veeam", veeamChecker{}) }

var veeamAPIVersionRe = regexp.MustCompile(`^\d{1,2}\.\d{1,2}-rev\d{1,2}$`)

func (veeamChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c VeeamConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	for _, s := range []string{"/api/v1", "/api"} {
		c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, s), "/")
	}
	if c.URL == "" {
		return nil, invalid("Veeam adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Veeam adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" || c.Password == "" {
		return nil, invalid("Veeam kullanıcı adı ve parolası gerekli")
	}
	if len(c.Username) > 256 || strings.ContainsAny(c.Username, "\r\n\t") || len(c.Password) > 512 {
		return nil, invalid("Veeam kullanıcı adı ya da parolası geçersiz")
	}
	c.APIVersion = strings.TrimSpace(c.APIVersion)
	if c.APIVersion == "" {
		c.APIVersion = "1.1-rev0"
	}
	if !veeamAPIVersionRe.MatchString(c.APIVersion) {
		return nil, invalid("Veeam API sürümü 1.1-rev0 biçiminde olmalı")
	}
	if c.MaxFailed < 0 || c.MaxFailed > 10000 {
		return nil, invalid("Veeam başarısız iş sınırı 0-10000 olmalı")
	}
	parts := argocdList(c.Jobs)
	for _, p := range parts {
		if len(p) > 255 || strings.Contains(strings.TrimSuffix(p, "*"), "*") {
			return nil, invalid("Veeam iş adı geçersiz: %s", p)
		}
	}
	if len(parts) > 100 {
		return nil, invalid("Veeam iş listesi en çok 100 ad")
	}
	c.Jobs = strings.Join(parts, ",")
	return encode(c), nil
}

func (veeamChecker) Target(raw json.RawMessage) string {
	var c VeeamConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type veeamJobState struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	LastResult string `json:"lastResult"`
}

func veeamNames(xs []string) string {
	if len(xs) > 5 {
		return strings.Join(xs[:5], ", ")
	}
	return strings.Join(xs, ", ")
}

// veeamVerdict iş durumlarını değerlendirir (saf).
func veeamVerdict(c VeeamConfig, jobs []veeamJobState) (bool, string) {
	var names []string
	if c.Jobs != "" {
		names = strings.Split(c.Jobs, ",")
	}
	var failed, warned []string
	total, running := 0, 0
	for _, j := range jobs {
		if names != nil && !netbirdMatch(names, j.Name) {
			continue
		}
		if strings.EqualFold(j.Status, "disabled") {
			continue
		}
		total++
		if strings.EqualFold(j.Status, "running") {
			running++
		}
		switch strings.ToLower(j.LastResult) {
		case "failed":
			failed = append(failed, truncate(j.Name, 60))
		case "warning":
			warned = append(warned, truncate(j.Name, 60))
		}
	}
	if names != nil && total == 0 {
		return false, "Veeam: süzgece uyan iş yok"
	}
	if len(failed) > c.MaxFailed {
		if len(failed) > 5 {
			return false, fmt.Sprintf("Veeam: %d/%d iş başarısız: %s ve %d iş daha", len(failed), total, veeamNames(failed), len(failed)-5)
		}
		return false, fmt.Sprintf("Veeam: %d/%d iş başarısız: %s", len(failed), total, veeamNames(failed))
	}
	if c.WarnDown && len(warned) > 0 {
		if len(warned) > 5 {
			return false, fmt.Sprintf("Veeam: %d/%d iş uyarıyla bitti: %s ve %d iş daha", len(warned), total, veeamNames(warned), len(warned)-5)
		}
		return false, fmt.Sprintf("Veeam: %d/%d iş uyarıyla bitti: %s", len(warned), total, veeamNames(warned))
	}
	msg := fmt.Sprintf("Veeam çalışıyor: %d iş", total)
	if len(failed) > 0 {
		msg += "; " + fmt.Sprintf("başarısız %d (sınır %d)", len(failed), c.MaxFailed)
	}
	if len(warned) > 0 {
		msg += "; " + fmt.Sprintf("uyarılı %d", len(warned))
	}
	if running > 0 {
		msg += "; " + fmt.Sprintf("şu an çalışan %d", running)
	}
	return true, msg
}

// veeamVersion /api/v1/serverInfo yanıtından sürümü okur.
func veeamVersion(body []byte) string {
	var resp struct {
		BuildVersion string `json:"buildVersion"`
	}
	if json.Unmarshal(body, &resp) != nil {
		return ""
	}
	v := strings.TrimSpace(resp.BuildVersion)
	if v == "" || len(v) > 60 || strings.ContainsAny(v, "<>{}\r\n\t ") {
		return ""
	}
	return v
}

func (veeamChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c VeeamConfig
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
	token := ""
	do := func(method, full string, form url.Values, limit int64) (int, string, []byte, error) {
		var body io.Reader
		if form != nil {
			body = strings.NewReader(form.Encode())
		}
		req, err := http.NewRequestWithContext(ctx, method, full, body)
		if err != nil {
			return 0, "", nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("x-api-version", c.APIVersion)
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", nil, err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, resp.Header.Get("Content-Type"), b, nil
	}
	start := time.Now()
	var ping int64
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	httpFail := func(code int) Result {
		switch {
		case code == http.StatusUnauthorized || code == http.StatusBadRequest:
			return fail(fmt.Sprintf("Veeam kimliği reddetti (HTTP %d): kullanıcı adı ve parolayı denetleyin", code))
		case code == http.StatusForbidden:
			return fail("Veeam erişimi reddetti (HTTP 403): kullanıcıya en az Backup Viewer rolü verin")
		case code == http.StatusNotFound:
			return fail("Veeam REST ucu bulunamadı (HTTP 404): adresi ve 9419 portunu denetleyin")
		case code >= 300 && code < 400:
			return fail(fmt.Sprintf("Veeam yönlendirdi (HTTP %d): adresi denetleyin", code))
		}
		return fail(fmt.Sprintf("Veeam yanıtı HTTP %d", code))
	}
	notVeeam := "Veeam yanıtı okunamadı: adres Veeam REST API'si değil olabilir"

	form := url.Values{"grant_type": {"password"}, "username": {c.Username}, "password": {c.Password}}
	code, ctype, body, err := do(http.MethodPost, c.URL+"/api/oauth2/token", form, 64<<10)
	ping = time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	if code != http.StatusOK {
		return httpFail(code)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, &tok) != nil || tok.AccessToken == "" {
		return fail(notVeeam)
	}
	token = tok.AccessToken
	defer do(http.MethodPost, c.URL+"/api/oauth2/logout", url.Values{}, 4<<10)

	var all []veeamJobState
	const limit = 500
	for page := 0; page < 20; page++ {
		code, ctype, body, err := do(http.MethodGet, fmt.Sprintf("%s/api/v1/jobs/states?skip=%d&limit=%d", c.URL, page*limit, limit), nil, 32<<20)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = ping
			return r
		}
		if code != http.StatusOK {
			return httpFail(code)
		}
		var resp struct {
			Data       *[]veeamJobState `json:"data"`
			Pagination struct {
				Total int `json:"total"`
			} `json:"pagination"`
		}
		if !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, &resp) != nil || resp.Data == nil {
			return fail(notVeeam)
		}
		all = append(all, *resp.Data...)
		if len(*resp.Data) < limit || (resp.Pagination.Total > 0 && len(all) >= resp.Pagination.Total) {
			break
		}
	}
	up, msg := veeamVerdict(c, all)
	if !up {
		return fail(msg)
	}
	if vc, _, vb, err := do(http.MethodGet, c.URL+"/api/v1/serverInfo", nil, 64<<10); err == nil && vc == http.StatusOK {
		if v := veeamVersion(vb); v != "" {
			msg += "; " + fmt.Sprintf("Veeam sürümü %s", v)
		}
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
