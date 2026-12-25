package check

import (
	"context"
	"crypto/tls"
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

// HestiaCP izleyicisi. API'ye (POST /api/, form: hash=<erişim>:<gizli>,
// cmd=v-list-sys-services, arg1=json, returncode=no) servis listesi sorulur.
// STATE running dışı servis down; ilk 5 adı iletide. Servis süzgeci verilirse
// yalnız onlara bakılır, bulunamayan da down. Yalnız okunur; yönlendirme
// izlenmez. Anahtar yönetici kullanıcıya ait olmalı ve ya izinsiz (tam yetkili)
// ya da v-list-sys-services içeren bir izin kümesiyle (data/api/<ad>) açılmalı;
// hazır kümelerin hiçbirinde bu komut yok (HestiaCP 1.10.11'de ölçüldü).

type HestiaConfig struct {
	URL       string `json:"url"`
	AccessKey string `json:"access_key"`
	SecretKey string `json:"secret_key"`
	Services  string `json:"services"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type hestiaChecker struct{}

func init() { Register("hestia", hestiaChecker{}) }

// hestiaKeyOK: erişim kimliği yalnız harf, rakam, - ve _ içerir; gizli anahtarı Hestia
// "| . + / ^ ~ = %" ile de üretir (func/main.sh is_secret_access_key_format_valid).
func hestiaKeyOK(s, extra string) bool {
	if s == "" || len(s) > 200 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || strings.ContainsRune(extra, r)) {
			return false
		}
	}
	return true
}

func (hestiaChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c HestiaConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "api", "login", "list", "add", "edit")
	if c.URL == "" {
		return nil, invalid("HestiaCP adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("HestiaCP adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.AccessKey = strings.TrimSpace(c.AccessKey)
	c.SecretKey = strings.TrimSpace(c.SecretKey)
	if c.AccessKey == "" || c.SecretKey == "" {
		return nil, invalid("HestiaCP erişim ve gizli anahtar gerekli")
	}
	if !hestiaKeyOK(c.AccessKey, "") || !hestiaKeyOK(c.SecretKey, "|.+/^~=%") {
		return nil, invalid("HestiaCP anahtarı geçersiz")
	}
	var parts []string
	for _, s := range strings.Split(c.Services, ",") {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) > 50 || len(strings.Join(parts, ",")) > 1000 {
		return nil, invalid("HestiaCP servis süzgeci çok uzun")
	}
	c.Services = strings.Join(parts, ",")
	return encode(c), nil
}

func (hestiaChecker) Target(raw json.RawMessage) string {
	var c HestiaConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type hestiaService struct {
	State string `json:"STATE"`
}

// hestiaVerdict servis listesini değerlendirir (saf).
func hestiaVerdict(svcs map[string]hestiaService, filter string) (bool, string) {
	var down, missing []string
	checked := 0
	if filter == "" {
		names := make([]string, 0, len(svcs))
		for n := range svcs {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			checked++
			if !strings.EqualFold(strings.TrimSpace(svcs[n].State), "running") {
				down = append(down, n)
			}
		}
	} else {
		by := map[string]string{}
		for n := range svcs {
			by[strings.ToLower(n)] = n
		}
		for _, f := range strings.Split(filter, ",") {
			n, ok := by[strings.ToLower(f)]
			switch {
			case !ok:
				missing = append(missing, f)
			default:
				checked++
				if !strings.EqualFold(strings.TrimSpace(svcs[n].State), "running") {
					down = append(down, n)
				}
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
		return false, fmt.Sprintf("HestiaCP: %d servis çalışmıyor: %s", len(down), first(down))
	}
	if len(missing) > 0 {
		return false, fmt.Sprintf("HestiaCP: servis bulunamadı: %s", first(missing))
	}
	if checked == 0 {
		return false, "HestiaCP servis listesi boş"
	}
	return true, fmt.Sprintf("HestiaCP: %d servis çalışıyor", checked)
}

func hestiaStatus(base string, code int, loc string, text string) string {
	if code >= 300 && code < 400 {
		// 8083 portuna http ile gelen isteği Hestia https'ye yönlendirir.
		if strings.HasPrefix(base, "http://") && strings.HasPrefix(loc, "https://") {
			return "HestiaCP https istiyor: adresi https:// ile yazın"
		}
		if loc != "" {
			return fmt.Sprintf("HestiaCP yönlendirdi (HTTP %d -> %s): adresi denetleyin (genelde https://<sunucu>:8083)", code, truncate(loc, 100))
		}
		return fmt.Sprintf("HestiaCP yönlendirdi (HTTP %d): adresi denetleyin (genelde https://<sunucu>:8083)", code)
	}
	low := strings.ToLower(text)
	switch {
	case strings.Contains(low, "ip is not allowed"):
		return "HestiaCP bu IP'den API erişimine izin vermiyor: Bekci'nin IP'sini API izin listesine ekleyin"
	case strings.Contains(low, "api has been disabled"), strings.Contains(low, "api disabled"):
		// Kapalı API, 20/40 karakterden farklı anahtar ve yönetici olmayan
		// kullanıcının anahtarı aynı metni verir.
		return "HestiaCP API'yi kapalı bildirdi: API kapalı, anahtar eksik kopyalanmış ya da yönetici kullanıcıya ait değil"
	case strings.Contains(low, "permission to run the command"):
		return "HestiaCP anahtarının v-list-sys-services izni yok"
	case strings.Contains(low, "does not declare a user argument"):
		return "HestiaCP anahtarı yönetici kullanıcıya ait olmalı"
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		if text != "" {
			return fmt.Sprintf("HestiaCP anahtarı reddedildi: %s", text)
		}
		return fmt.Sprintf("HestiaCP anahtarı reddedildi (HTTP %d)", code)
	case text != "":
		return fmt.Sprintf("HestiaCP API hata verdi: %s", text)
	}
	return fmt.Sprintf("HestiaCP yanıtı HTTP %d", code)
}

// hestiaErrText "Error: ..." biçimli düz metin yanıtın ilk satırını verir;
// Hestia hatada erişim anahtarını da yazdığı için o gizlenir.
func hestiaErrText(body, accessKey string) string {
	b := strings.TrimSpace(body)
	if len(b) < 6 || !strings.EqualFold(b[:6], "error:") {
		return ""
	}
	b, _, _ = strings.Cut(b[6:], "\n")
	if accessKey != "" {
		b = strings.ReplaceAll(b, accessKey, "***")
	}
	return truncate(strings.TrimSpace(b), 150)
}

func (hestiaChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c HestiaConfig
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
	form := url.Values{
		"hash":       {c.AccessKey + ":" + c.SecretKey},
		"cmd":        {"v-list-sys-services"},
		"arg1":       {"json"},
		"returncode": {"no"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/api/", strings.NewReader(form.Encode()))
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return res(false, hestiaStatus(c.URL, resp.StatusCode, resp.Header.Get("Location"), hestiaErrText(string(b), c.AccessKey)))
	}
	var svcs map[string]hestiaService
	if json.Unmarshal(b, &svcs) != nil {
		if t := hestiaErrText(string(b), c.AccessKey); t != "" {
			return res(false, hestiaStatus(c.URL, resp.StatusCode, "", t))
		}
		return res(false, "HestiaCP API yanıtı okunamadı: adres bir HestiaCP sunucusu değil olabilir")
	}
	up, msg := hestiaVerdict(svcs, c.Services)
	return res(up, msg)
}
