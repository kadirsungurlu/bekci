package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Plesk izleyicisi. XML API (POST /enterprise/control/agent.php, başlık
// "KEY: <gizli anahtar>") ile <server><get><services_state/></get></server>
// okunur. Durumu stopped olan servis varsa down; ilk 5 adı iletide. Servis
// süzgeci (id ya da ad) verilirse yalnız onlara bakılır, running dışı her
// durum ve bulunamayan servis down. Yalnız okunur; yönlendirme izlenmez.
// Plesk, hiçbir sitenin kullanmadığı PHP sürümünün FPM servisini kapalı tutar
// (18.0.83'te ölçüldü); bu yüzden durmuş PHP-FPM süzgeçte adı geçmedikçe down
// yapmaz, yalnız iletide yazılır.

type PleskConfig struct {
	URL       string `json:"url"`
	Key       string `json:"key"`
	Services  string `json:"services"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type pleskChecker struct{}

func init() { Register("plesk", pleskChecker{}) }

func (pleskChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c PleskConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "enterprise", "login_up.php", "login.php", "admin", "smb", "modules")
	if c.URL == "" {
		return nil, invalid("Plesk adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Plesk adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Key = strings.TrimSpace(c.Key)
	if c.Key == "" {
		return nil, invalid("Plesk API anahtarı gerekli")
	}
	if len(c.Key) > 200 || strings.ContainsAny(c.Key, "\r\n ") {
		return nil, invalid("Plesk API anahtarı geçersiz")
	}
	var parts []string
	for _, s := range strings.Split(c.Services, ",") {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) > 50 || len(strings.Join(parts, ",")) > 1000 {
		return nil, invalid("Plesk servis süzgeci çok uzun")
	}
	c.Services = strings.Join(parts, ",")
	return encode(c), nil
}

func (pleskChecker) Target(raw json.RawMessage) string {
	var c PleskConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type pleskService struct {
	ID    string `xml:"id"`
	Name  string `xml:"title"`
	State string `xml:"state"`
}

// pleskFPM id bir PHP sürümünün FPM servisi mi (plesk-php84-fpm)?
func pleskFPM(id string) bool {
	id = strings.ToLower(id)
	return strings.Contains(id, "php") && strings.HasSuffix(id, "-fpm")
}

// pleskVerdict servis listesini değerlendirir (saf).
func pleskVerdict(svcs []pleskService, filter string) (bool, string) {
	var down, missing, idle []string
	checked := 0
	if filter == "" {
		for _, s := range svcs {
			switch strings.ToLower(strings.TrimSpace(s.State)) {
			case "running":
				checked++
			case "stopped":
				if pleskFPM(s.ID) {
					idle = append(idle, s.ID)
					continue
				}
				checked++
				down = append(down, s.ID)
			}
		}
	} else {
		by := map[string]pleskService{}
		for _, s := range svcs {
			by[strings.ToLower(strings.TrimSpace(s.ID))] = s
			if n := strings.ToLower(strings.TrimSpace(s.Name)); n != "" {
				if _, ok := by[n]; !ok {
					by[n] = s
				}
			}
		}
		for _, n := range strings.Split(filter, ",") {
			s, ok := by[strings.ToLower(n)]
			switch {
			case !ok:
				missing = append(missing, n)
			case !strings.EqualFold(strings.TrimSpace(s.State), "running"):
				checked++
				down = append(down, s.ID)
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
		return false, fmt.Sprintf("Plesk: %d servis çalışmıyor: %s", len(down), first(down))
	}
	if len(missing) > 0 {
		return false, fmt.Sprintf("Plesk: servis bulunamadı: %s", first(missing))
	}
	if checked == 0 {
		return false, "Plesk servis listesi boş"
	}
	if len(idle) > 0 {
		return true, fmt.Sprintf("Plesk: %d servis çalışıyor (kapalı PHP-FPM: %s)", checked, first(idle))
	}
	return true, fmt.Sprintf("Plesk: %d servis çalışıyor", checked)
}

func pleskStatus(code int, loc string) string {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("Plesk API anahtarı reddedildi (HTTP %d)", code)
	case code == http.StatusMethodNotAllowed || code == http.StatusServiceUnavailable:
		// Bakım kipinde panel 503 sayfası verir, POST isteğinde bu 405 olarak döner.
		return fmt.Sprintf("Plesk bakım kipinde (HTTP %d): panel açılıyor ya da güncelleniyor olabilir", code)
	case code == http.StatusBadGateway || code == http.StatusGatewayTimeout:
		return fmt.Sprintf("Plesk paneli yanıt vermiyor (HTTP %d): sw-engine servisi durmuş olabilir", code)
	case code >= 300 && code < 400:
		if loc != "" {
			return fmt.Sprintf("Plesk yönlendirdi (HTTP %d -> %s): adresi denetleyin (genelde https://<sunucu>:8443)", code, truncate(loc, 100))
		}
		return fmt.Sprintf("Plesk yönlendirdi (HTTP %d): adresi denetleyin (genelde https://<sunucu>:8443)", code)
	}
	return fmt.Sprintf("Plesk yanıtı HTTP %d", code)
}

type pleskErr struct {
	Status  string `xml:"status"`
	Errcode string `xml:"errcode"`
	Errtext string `xml:"errtext"`
}

func (e pleskErr) message() string {
	t := truncate(strings.TrimSpace(e.Errtext), 150)
	switch code := strings.TrimSpace(e.Errcode); {
	case code == "11003" && strings.Contains(t, "key is not found"):
		return "Plesk API anahtarı reddedildi: sunucuda böyle bir anahtar yok"
	case code == "11003" && strings.Contains(t, "Invalid secret key usage"):
		return "Plesk API anahtarı reddedildi: anahtar bu IP adresinden kullanılamıyor"
	case code == "1006" && strings.Contains(t, "via HTTP"):
		return "Plesk API http:// ile çalışmaz: adresi https://<sunucu>:8443 olarak girin"
	case code == "1002" && strings.HasPrefix(t, "DB query failed"):
		return "Plesk kendi veritabanına ulaşamıyor (MySQL/MariaDB durmuş olabilir)"
	case code == "1001" || code == "11003":
		return fmt.Sprintf("Plesk API anahtarı reddedildi: %s", t)
	}
	return fmt.Sprintf("Plesk API hata verdi: %s", t)
}

const pleskPacket = `<?xml version="1.0" encoding="UTF-8"?><packet><server><get><services_state/></get></server></packet>`

func (pleskChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c PleskConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/enterprise/control/agent.php", strings.NewReader(pleskPacket))
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Content-Type", "text/xml")
	req.Header.Set("HTTP_PRETTY_PRINT", "FALSE")
	req.Header.Set("KEY", c.Key)
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return res(false, pleskStatus(resp.StatusCode, resp.Header.Get("Location")))
	}
	var out struct {
		XMLName xml.Name  `xml:"packet"`
		System  *pleskErr `xml:"system"`
		Server  *struct {
			Get struct {
				Result *struct {
					pleskErr
					Services []pleskService `xml:"services_state>srv"`
				} `xml:"result"`
			} `xml:"get"`
		} `xml:"server"`
	}
	if xml.Unmarshal(b, &out) != nil {
		return res(false, "Plesk API yanıtı okunamadı: adres bir Plesk sunucusu değil olabilir")
	}
	if out.System != nil && !strings.EqualFold(strings.TrimSpace(out.System.Status), "ok") {
		return res(false, out.System.message())
	}
	if out.Server == nil || out.Server.Get.Result == nil {
		return res(false, "Plesk API yanıtı okunamadı: adres bir Plesk sunucusu değil olabilir")
	}
	r := out.Server.Get.Result
	if !strings.EqualFold(strings.TrimSpace(r.Status), "ok") {
		return res(false, r.pleskErr.message())
	}
	up, msg := pleskVerdict(r.Services, c.Services)
	return res(up, msg)
}
