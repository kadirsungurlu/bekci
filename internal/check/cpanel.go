package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// cPanel/WHM izleyicisi. WHM API 1 servicestatus ucu
// (GET /json-api/servicestatus?api.version=1, başlık
// "Authorization: whm <kullanıcı>:<API belirteci>") okunur. Kurulu, etkin ve
// izlenen olup çalışmayan servis varsa down; ilk 5 adı iletide. Servis
// süzgeci verilirse yalnız o servislere bakılır (izlenmeyen de olsa). Yalnız
// okunur; yönlendirme izlenmez.

type CPanelConfig struct {
	URL       string `json:"url"`
	User      string `json:"user"`
	Token     string `json:"token"`
	Services  string `json:"services"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type cpanelChecker struct{}

func init() { Register("cpanel", cpanelChecker{}) }

func (cpanelChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CPanelConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("WHM adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("WHM adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	p := strings.TrimRight(u.Path, "/")
	p = strings.TrimSuffix(p, "/json-api")
	u.Path, u.RawPath = p, ""
	c.URL = u.String()
	c.User = strings.TrimSpace(c.User)
	if c.User == "" {
		c.User = "root"
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("WHM API belirteci gerekli")
	}
	if len(c.User) > 64 || len(c.Token) > 200 || strings.ContainsAny(c.User+c.Token, ":\r\n ") {
		return nil, invalid("WHM kullanıcı adı ya da API belirteci geçersiz")
	}
	var parts []string
	for _, s := range strings.Split(c.Services, ",") {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) > 50 || len(strings.Join(parts, ",")) > 1000 {
		return nil, invalid("WHM servis süzgeci çok uzun")
	}
	c.Services = strings.Join(parts, ",")
	return encode(c), nil
}

func (cpanelChecker) Target(raw json.RawMessage) string {
	var c CPanelConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type cpanelService struct {
	Name        string  `json:"name"`
	DisplayName string  `json:"display_name"`
	Enabled     omvBool `json:"enabled"`
	Installed   omvBool `json:"installed"`
	Monitored   omvBool `json:"monitored"`
	Running     omvBool `json:"running"`
}

// cpanelVerdict servis listesini değerlendirir (saf). filter boşsa kurulu,
// etkin ve izlenen servisler; doluysa yalnız adı geçenler (bulunmayan da
// sorun sayılır).
func cpanelVerdict(svcs []cpanelService, filter string) (bool, string) {
	var down, missing []string
	checked := 0
	if filter == "" {
		for _, s := range svcs {
			if !(s.Installed && s.Enabled && s.Monitored) {
				continue
			}
			checked++
			if !s.Running {
				down = append(down, s.Name)
			}
		}
	} else {
		by := map[string]cpanelService{}
		for _, s := range svcs {
			by[strings.ToLower(s.Name)] = s
		}
		for _, n := range strings.Split(filter, ",") {
			s, ok := by[strings.ToLower(n)]
			switch {
			case !ok || !bool(s.Installed):
				missing = append(missing, n)
			case !bool(s.Running):
				checked++
				down = append(down, s.Name)
			default:
				checked++
			}
		}
	}
	first := func(s []string) string {
		if len(s) > 5 {
			return strings.Join(s[:5], ", ") + ", ..."
		}
		return strings.Join(s, ", ")
	}
	if len(down) > 0 {
		return false, fmt.Sprintf("WHM: %d servis çalışmıyor: %s", len(down), first(down))
	}
	if len(missing) > 0 {
		return false, fmt.Sprintf("WHM: servis bulunamadı ya da kurulu değil: %s", first(missing))
	}
	if checked == 0 {
		return false, "WHM izlenen servis listesi boş"
	}
	return true, fmt.Sprintf("WHM: %d servis çalışıyor", checked)
}

func cpanelStatus(code int, loc string) string {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("WHM API belirteci reddedildi (HTTP %d): kullanıcı adını ve belirteci denetleyin", code)
	case code >= 300 && code < 400:
		if loc != "" {
			return fmt.Sprintf("WHM yönlendirdi (HTTP %d -> %s): adresi denetleyin (genelde https://<sunucu>:2087)", code, truncate(loc, 100))
		}
		return fmt.Sprintf("WHM yönlendirdi (HTTP %d): adresi denetleyin (genelde https://<sunucu>:2087)", code)
	}
	return fmt.Sprintf("WHM yanıtı HTTP %d", code)
}

func (cpanelChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CPanelConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/json-api/servicestatus?api.version=1", nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "whm "+c.User+":"+c.Token)
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return res(false, cpanelStatus(resp.StatusCode, resp.Header.Get("Location")))
	}
	var out struct {
		Metadata *struct {
			Result omvBool `json:"result"`
			Reason string  `json:"reason"`
		} `json:"metadata"`
		Data struct {
			Service []cpanelService `json:"service"`
		} `json:"data"`
	}
	if json.Unmarshal(b, &out) != nil || out.Metadata == nil {
		return res(false, "WHM API yanıtı okunamadı: adres bir WHM sunucusu değil olabilir")
	}
	if !out.Metadata.Result {
		return res(false, fmt.Sprintf("WHM API hata verdi: %s", truncate(strings.TrimSpace(out.Metadata.Reason), 150)))
	}
	up, msg := cpanelVerdict(out.Data.Service, c.Services)
	return res(up, msg)
}
