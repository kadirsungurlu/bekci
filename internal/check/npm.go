package check

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Nginx Proxy Manager izleyicisi. Önce POST /api/tokens (identity + secret)
// ile belirteç alınır, ardından:
//   - GET /api/nginx/proxy-hosts: etkin vekil ana makinelerden
//     meta.nginx_online false olanların sayısı max_offline sınırını aşarsa
//     down, ilk 5 alan adı ve nginx hatası iletide. Devre dışı sayılmaz.
//   - GET /api/nginx/certificates: sayılan ana makinelerin kullandığı
//     sertifikalardan bitişine min_cert_days günden az kalan varsa down
//     (0 kapatır), en yakın biten iletide.
//   - GET /api/ (kimliksiz): sürüm iletiye eklenir (okunamazsa yok sayılır).
//
// names (virgülle, sonda * önek) alan adlarından birine uyan ana makineleri
// seçer; uyan yoksa down. Yalnız okuma; yönlendirme izlenmez, parola ve
// belirteç iletiye girmez.

type NPMConfig struct {
	URL         string `json:"url"`
	Email       string `json:"email"`
	Password    string `json:"password,omitempty"`
	Names       string `json:"names,omitempty"`
	MaxOffline  int    `json:"max_offline"`
	MinCertDays int    `json:"min_cert_days"`
	IgnoreTLS   bool   `json:"ignore_tls"`
}

type npmChecker struct{}

func init() { Register("npm", npmChecker{}) }

func (npmChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	c := NPMConfig{MinCertDays: -1}
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoAdresi(c.URL, "/api", "/login", "/nginx/proxy", "/nginx/redirection", "/nginx/stream", "/nginx/404", "/nginx/access", "/access", "/nginx/certificates", "/certificates", "/users", "/audit-log", "/settings")
	if c.URL == "" {
		return nil, invalid("Nginx Proxy Manager adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Nginx Proxy Manager adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Email = strings.TrimSpace(c.Email)
	if c.Email == "" || c.Password == "" {
		return nil, invalid("Nginx Proxy Manager e-posta adresi ve parolası gerekli")
	}
	if len(c.Email) > 256 || len(c.Password) > 1024 || strings.ContainsAny(c.Email, "\r\n") {
		return nil, invalid("Nginx Proxy Manager e-posta adresi ya da parolası geçersiz")
	}
	parts := argocdList(c.Names)
	if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
		return nil, invalid("Nginx Proxy Manager alan adı süzgeci çok uzun")
	}
	c.Names = strings.Join(parts, ",")
	if c.MaxOffline < 0 || c.MaxOffline > 100000 {
		return nil, invalid("En çok çevrimdışı vekil 0-100000 olmalı")
	}
	if c.MinCertDays == -1 {
		c.MinCertDays = 7
	}
	if c.MinCertDays < 0 || c.MinCertDays > 365 {
		return nil, invalid("Sertifika için en az kalan gün 0-365 olmalı")
	}
	return encode(c), nil
}

func (npmChecker) Target(raw json.RawMessage) string {
	var c NPMConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func npmHTTPErr(code int) string {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("Nginx Proxy Manager kullanıcısının yetkisi yok (HTTP %d): vekil ana makine ve sertifika görme izni verin", code)
	case code == http.StatusNotFound:
		return "Nginx Proxy Manager API ucu bulunamadı (HTTP 404): adresi denetleyin"
	case code >= 300 && code < 400:
		return fmt.Sprintf("Nginx Proxy Manager yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("Nginx Proxy Manager yanıtı HTTP %d", code)
}

// npmTruthy true, 1 ve "1" değerlerini doğru sayar (eski SQLite kurulumları
// etkin alanını sayı olarak döndürür).
func npmTruthy(v json.RawMessage) bool {
	s := strings.Trim(string(bytes.TrimSpace(v)), `"`)
	return s == "true" || s == "1"
}

// npmOwnOnly kullanıcının yönetici olmadığını ve yalnız kendi kayıtlarını
// gördüğünü bildirir (/api/users/me?expand=permissions yanıtı).
func npmOwnOnly(body []byte) bool {
	var me struct {
		Roles       []string `json:"roles"`
		Permissions struct {
			Visibility string `json:"visibility"`
		} `json:"permissions"`
	}
	if json.Unmarshal(body, &me) != nil {
		return false
	}
	for _, r := range me.Roles {
		if r == "admin" {
			return false
		}
	}
	return me.Permissions.Visibility == "user"
}

type npmHost struct {
	Domains []string        `json:"domain_names"`
	Enabled json.RawMessage `json:"enabled"`
	CertID  json.RawMessage `json:"certificate_id"`
	Meta    struct {
		Online *bool   `json:"nginx_online"`
		Err    *string `json:"nginx_err"`
	} `json:"meta"`
}

type npmCert struct {
	ID       json.RawMessage `json:"id"`
	Nice     string          `json:"nice_name"`
	Domains  []string        `json:"domain_names"`
	Expires  string          `json:"expires_on"`
	Provider string          `json:"provider"`
}

func npmName(d []string) string {
	if len(d) == 0 {
		return "?"
	}
	return truncate(d[0], 60)
}

func npmMatch(filter, domains []string) bool {
	if len(filter) == 0 {
		return true
	}
	for _, d := range domains {
		if netbirdMatch(filter, d) {
			return true
		}
	}
	return false
}

// npmExpiry expires_on alanını ayrıştırır (eski "2006-01-02 15:04:05" UTC
// ya da ISO 8601).
func npmExpiry(s string) (time.Time, bool) {
	for _, l := range []string{time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02T15:04:05.000Z", "2006-01-02"} {
		if t, err := time.Parse(l, strings.TrimSpace(s)); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// npmHostsVerdict vekil ana makine listesini değerlendirir (saf); sayılan
// ana makinelerin sertifika kimliklerini de döndürür.
func npmHostsVerdict(c NPMConfig, body []byte) (bool, string, int, map[string]bool) {
	var hosts *[]npmHost
	if json.Unmarshal(body, &hosts) != nil || hosts == nil {
		return false, "Nginx Proxy Manager yanıtı okunamadı: adres Nginx Proxy Manager API'si değil olabilir", 0, nil
	}
	var filter []string
	if c.Names != "" {
		filter = strings.Split(c.Names, ",")
	}
	total := 0
	var bad []string
	certs := map[string]bool{}
	for _, h := range *hosts {
		if !npmTruthy(h.Enabled) || !npmMatch(filter, h.Domains) {
			continue
		}
		total++
		if id := strings.Trim(string(h.CertID), `" `); id != "" && id != "0" && id != "null" && id != "new" {
			certs[id] = true
		}
		if h.Meta.Online != nil && !*h.Meta.Online {
			s := npmName(h.Domains)
			if h.Meta.Err != nil && strings.TrimSpace(*h.Meta.Err) != "" {
				s += " (" + truncate(strings.TrimSpace(*h.Meta.Err), 80) + ")"
			}
			bad = append(bad, s)
		}
	}
	if total == 0 && filter != nil {
		return false, "Nginx Proxy Manager: süzgece uyan vekil yok", 0, nil
	}
	if len(bad) > c.MaxOffline {
		list := bad
		if len(list) > 5 {
			list = list[:5]
		}
		return false, fmt.Sprintf("Nginx Proxy Manager: %d/%d vekil çevrimdışı: %s", len(bad), total, strings.Join(list, ", ")), total, certs
	}
	if len(bad) > 0 {
		return true, fmt.Sprintf("Nginx Proxy Manager çalışıyor: %d vekil, %d çevrimdışı", total, len(bad)), total, certs
	}
	return true, fmt.Sprintf("Nginx Proxy Manager çalışıyor: %d vekil", total), total, certs
}

// npmCertsVerdict kullanılan sertifikaların bitişini değerlendirir (saf).
// İkinci dönüş en yakın bitişin iletideki parçasıdır.
func npmCertsVerdict(c NPMConfig, body []byte, used map[string]bool, now time.Time) (bool, string) {
	var certs *[]npmCert
	if json.Unmarshal(body, &certs) != nil || certs == nil {
		return false, "Nginx Proxy Manager yanıtı okunamadı: adres Nginx Proxy Manager API'si değil olabilir"
	}
	type due struct {
		name string
		days int
	}
	var list []due
	for _, ct := range *certs {
		if !used[strings.Trim(string(ct.ID), `" `)] {
			continue
		}
		exp, ok := npmExpiry(ct.Expires)
		if !ok {
			continue
		}
		name := ct.Nice
		if name == "" {
			name = npmName(ct.Domains)
		}
		list = append(list, due{truncate(name, 60), int(math.Floor(exp.Sub(now).Hours() / 24))})
	}
	if len(list) == 0 {
		return true, ""
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].days < list[j].days })
	var expired, soon []string
	for _, d := range list {
		switch {
		case d.days < 0:
			expired = append(expired, d.name)
		case c.MinCertDays > 0 && d.days < c.MinCertDays:
			soon = append(soon, d.name)
		}
	}
	first5 := func(l []string) string {
		if len(l) > 5 {
			l = l[:5]
		}
		return strings.Join(l, ", ")
	}
	if len(expired) > 0 && c.MinCertDays > 0 {
		return false, fmt.Sprintf("Nginx Proxy Manager: %d sertifikanın süresi dolmuş: %s", len(expired), first5(expired))
	}
	if len(soon) > 0 {
		return false, fmt.Sprintf("Nginx Proxy Manager: %d sertifikanın bitişine %d günden az var, en yakını %d gün: %s", len(soon), c.MinCertDays, list[0].days, first5(soon))
	}
	return true, fmt.Sprintf("en yakın sertifika bitişi %d gün", list[0].days)
}

func (npmChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c NPMConfig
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
	fail := func(msg string) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: msg}
	}
	do := func(method, path, token string, body []byte) (int, []byte, error) {
		var rd io.Reader
		if body != nil {
			rd = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.URL+path, rd)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		return resp.StatusCode, b, nil
	}

	login, _ := json.Marshal(map[string]string{"identity": c.Email, "secret": c.Password})
	code, body, err := do(http.MethodPost, "/api/tokens", "", login)
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	ping := time.Since(start).Milliseconds()
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden || code == http.StatusBadRequest:
		return fail(fmt.Sprintf("Nginx Proxy Manager e-posta adresi ya da parolası reddedildi (HTTP %d)", code))
	case code != http.StatusOK:
		return fail(npmHTTPErr(code))
	}
	var auth struct {
		Token       string `json:"token"`
		Requires2FA bool   `json:"requires_2fa"`
	}
	if json.Unmarshal(body, &auth) != nil || auth.Token == "" || auth.Requires2FA {
		if auth.Requires2FA {
			return fail("Nginx Proxy Manager kullanıcısında iki adımlı doğrulama açık: izleme için ayrı kullanıcı açın")
		}
		return fail("Nginx Proxy Manager yanıtı okunamadı: adres Nginx Proxy Manager API'si değil olabilir")
	}
	tok := auth.Token

	code, body, err = do(http.MethodGet, "/api/nginx/proxy-hosts", tok, nil)
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	if code != http.StatusOK {
		return fail(npmHTTPErr(code))
	}
	up, msg, total, used := npmHostsVerdict(c, body)
	if !up {
		return Result{Up: false, PingMs: ping, Message: msg}
	}
	if total == 0 {
		// "Yalnız kendi kayıtları" görünürlüğündeki kullanıcı başkalarının
		// vekillerini hiç görmez; boş liste sağlıklı sayılmamalı.
		code, body, err := do(http.MethodGet, "/api/users/me?expand=permissions", tok, nil)
		if err == nil && code == http.StatusOK && npmOwnOnly(body) {
			return Result{Up: false, PingMs: ping, Message: "Nginx Proxy Manager kullanıcısı hiç vekil görmüyor: görünürlüğü yalnız kendi kayıtları; izinlerinden tüm kayıtları görmesine izin verin"}
		}
	}
	if len(used) > 0 {
		code, body, err = do(http.MethodGet, "/api/nginx/certificates", tok, nil)
		if err != nil {
			return fail(describeErr(ctx, err))
		}
		if code != http.StatusOK {
			return fail(npmHTTPErr(code))
		}
		ok, part := npmCertsVerdict(c, body, used, time.Now())
		if !ok {
			return Result{Up: false, PingMs: ping, Message: part}
		}
		if part != "" {
			msg += "; " + part
		}
	}
	if code, body, err := do(http.MethodGet, "/api/", "", nil); err == nil && code == http.StatusOK {
		var info struct {
			Version struct {
				Major, Minor, Revision *int
			} `json:"version"`
		}
		if json.Unmarshal(body, &info) == nil && info.Version.Major != nil && info.Version.Minor != nil && info.Version.Revision != nil {
			msg += "; " + fmt.Sprintf("Nginx Proxy Manager sürümü %s", fmt.Sprintf("%d.%d.%d", *info.Version.Major, *info.Version.Minor, *info.Version.Revision))
		}
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
