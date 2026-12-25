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

// Octopus Deploy izleyicisi. GET /api/{space}/machines (dağıtım hedefleri)
// "X-Octopus-ApiKey" başlığıyla sayfalı okunur (take=500, en çok 20 sayfa).
// HealthStatus Unhealthy ya da Unavailable olan ve devre dışı (IsDisabled)
// olmayan hedef sayısı max_unhealthy sınırını aşarsa down; ilk 5 ad iletide.
// HasWarnings yalnız iletiye yazılır (warn_down açıksa sorunlu sayılır).
// names (virgülle, sonda * önek) süzgeci hedef adına uygulanır; uyan yoksa
// down. Unknown (hiç sağlık denetimi görmemiş) hedef arıza sayılmaz ama sayısı
// iletiye yazılır. Sağlıklıyken GET /api sürümü iletiye eklenir. Yönlendirme izlenmez.

type OctopusConfig struct {
	URL          string `json:"url"`             // ör. https://octopus.ornek.com
	Token        string `json:"token,omitempty"` // API anahtarı (API-...)
	Space        string `json:"space,omitempty"` // ör. Spaces-1; boşsa varsayılan alan
	Names        string `json:"names,omitempty"`
	MaxUnhealthy int    `json:"max_unhealthy"`
	WarnDown     bool   `json:"warn_down,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type octopusChecker struct{}

func init() { Register("octopus", octopusChecker{}) }

var octopusSpaceRe = regexp.MustCompile(`^Spaces-[0-9]{1,9}$`)

func (octopusChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c OctopusConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Panelden kopyalanan /app#/Spaces-1/... ve /api adresleri köke iner; sanal dizin korunur.
	c.URL = panoKoku(c.URL, "app", "api")
	if c.URL == "" {
		return nil, invalid("Octopus adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Octopus adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Octopus API anahtarı gerekli")
	}
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n \t") {
		return nil, invalid("Octopus API anahtarı geçersiz")
	}
	c.Space = strings.TrimSpace(c.Space)
	if c.Space != "" && !octopusSpaceRe.MatchString(c.Space) {
		return nil, invalid("Octopus alan kimliği Spaces-<sayı> biçiminde olmalı, ör. Spaces-1")
	}
	parts := argocdList(c.Names)
	if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
		return nil, invalid("Octopus hedef süzgeci çok uzun")
	}
	c.Names = strings.Join(parts, ",")
	if c.MaxUnhealthy < 0 || c.MaxUnhealthy > 100000 {
		return nil, invalid("Octopus sorunlu hedef sınırı 0-100000 olmalı")
	}
	return encode(c), nil
}

func (octopusChecker) Target(raw json.RawMessage) string {
	var c OctopusConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type octopusMachine struct {
	Name         string `json:"Name"`
	HealthStatus string `json:"HealthStatus"`
	IsDisabled   bool   `json:"IsDisabled"`
}

type octopusPage struct {
	Items        []octopusMachine `json:"Items"`
	TotalResults int              `json:"TotalResults"`
}

// octopusPageErr bir sayfa yanıtının hata iletisini verir ("" = sorun yok).
func octopusPageErr(code int, ctype string, body []byte, page *octopusPage) string {
	switch {
	case code == http.StatusUnauthorized:
		return "Octopus API anahtarı reddedildi (HTTP 401)"
	case code == http.StatusForbidden:
		return "Octopus erişimi reddetti (HTTP 403): API anahtarının kullanıcısına bu alanda MachineView izni verin"
	case code == http.StatusNotFound:
		return "Octopus API ucu ya da alan bulunamadı (HTTP 404): adresi ve alan kimliğini denetleyin"
	case code >= 300 && code < 400:
		return fmt.Sprintf("Octopus yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code != http.StatusOK:
		return fmt.Sprintf("Octopus yanıtı HTTP %d", code)
	}
	if !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, page) != nil || page.Items == nil {
		return "Octopus yanıtı okunamadı: adres Octopus Deploy API'si değil olabilir"
	}
	return ""
}

// octopusVerdict hedef listesini değerlendirir (saf).
func octopusVerdict(c OctopusConfig, machines []octopusMachine) (bool, string) {
	var names []string
	if c.Names != "" {
		names = strings.Split(c.Names, ",")
	}
	var bad []string
	total, warn, unknown := 0, 0, 0
	for _, m := range machines {
		if m.IsDisabled {
			continue
		}
		if names != nil && !netbirdMatch(names, m.Name) {
			continue
		}
		total++
		st := m.HealthStatus
		switch {
		case st == "Unhealthy" || st == "Unavailable" || (st == "HasWarnings" && c.WarnDown):
			bad = append(bad, truncate(m.Name, 60)+" ("+truncate(st, 20)+")")
		case st == "HasWarnings":
			warn++
		case st != "Healthy":
			unknown++
		}
	}
	if names != nil && total == 0 {
		return false, "Octopus: süzgece uyan dağıtım hedefi yok"
	}
	if len(bad) > c.MaxUnhealthy {
		list := bad
		if len(list) > 5 {
			list = list[:5]
		}
		if len(bad) > 5 {
			return false, fmt.Sprintf("Octopus: %d/%d dağıtım hedefi sorunlu: %s ve %d hedef daha", len(bad), total, strings.Join(list, ", "), len(bad)-5)
		}
		return false, fmt.Sprintf("Octopus: %d/%d dağıtım hedefi sorunlu: %s", len(bad), total, strings.Join(list, ", "))
	}
	suffix := ""
	switch {
	case len(bad) > 0 && warn > 0:
		suffix = fmt.Sprintf(", sorunlu %d (sınır %d), %d uyarılı", len(bad), c.MaxUnhealthy, warn)
	case len(bad) > 0:
		suffix = fmt.Sprintf(", sorunlu %d (sınır %d)", len(bad), c.MaxUnhealthy)
	case warn > 0:
		suffix = fmt.Sprintf(", %d uyarılı", warn)
	}
	msg := fmt.Sprintf("Octopus çalışıyor: %d dağıtım hedefi%s", total, suffix)
	switch {
	case total == 0:
		msg += "; " + "bu alanda anahtarın gördüğü etkin hedef yok"
	case unknown > 0:
		msg += "; " + fmt.Sprintf("%d hedefin sağlığı henüz bilinmiyor", unknown)
	}
	return true, msg
}

// octopusVersion GET /api yanıtından sürümü okur.
func octopusVersion(body []byte) string {
	var resp struct {
		Version string `json:"Version"`
	}
	if json.Unmarshal(body, &resp) != nil {
		return ""
	}
	v := strings.TrimSpace(resp.Version)
	if v == "" || len(v) > 60 || strings.ContainsAny(v, "<>{}\r\n\t") {
		return ""
	}
	return v
}

// octopusTake testte küçültülür.
var octopusTake = 500

const octopusMaxPages = 20

func (octopusChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c OctopusConfig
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
	get := func(path string, limit int64) (int, string, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, "", nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("X-Octopus-ApiKey", c.Token)
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, resp.Header.Get("Content-Type"), body, nil
	}
	base := "/api/machines"
	if c.Space != "" {
		base = "/api/" + c.Space + "/machines"
	}
	start := time.Now()
	var machines []octopusMachine
	var ping int64
	for p := 0; p < octopusMaxPages; p++ {
		code, ctype, body, err := get(fmt.Sprintf("%s?skip=%d&take=%d", base, p*octopusTake, octopusTake), 16<<20)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = time.Since(start).Milliseconds()
			return r
		}
		if p == 0 {
			ping = time.Since(start).Milliseconds()
		}
		var page octopusPage
		if msg := octopusPageErr(code, ctype, body, &page); msg != "" {
			return Result{Up: false, PingMs: ping, Message: msg}
		}
		machines = append(machines, page.Items...)
		if len(page.Items) < octopusTake || len(machines) >= page.TotalResults {
			break
		}
	}
	up, msg := octopusVerdict(c, machines)
	if !up {
		return Result{Up: false, PingMs: ping, Message: msg}
	}
	if vc, _, vb, err := get("/api", 64<<10); err == nil && vc == http.StatusOK {
		if v := octopusVersion(vb); v != "" {
			msg += "; " + fmt.Sprintf("Octopus sürümü %s", v)
		}
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
