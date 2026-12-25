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

// OPNsense izleyicisi (REST API). Basic kimlik (API anahtarı:gizli) ile
// GET /api/routes/gateway/status okunur: status değeri "none" (Online)
// olmayan ağ geçidi sorunlu sayılır; sayı max_down sınırını aşarsa down, ilk
// 5 ad durumuyla iletide. Boş liste down (configd durunca HTTP 200 ile boş
// gelir); izlemesi kapalı ağ geçitleri (monitor "~") iletide sayılır. gateways (virgülle, sonda * önek) süzgeci ada
// uygulanır, hiçbiri uymazsa down. GET /api/core/firmware/status en iyi
// çabayla okunur: bekleyen güncelleme iletiye yazılır, upgrade_down açıksa
// down yapar; sürüm iletiye eklenir. Yönlendirme izlenmez.

type OPNsenseConfig struct {
	URL         string `json:"url"` // ör. https://fw.ornek.com
	Key         string `json:"key"`
	Secret      string `json:"secret,omitempty"`
	MaxDown     int    `json:"max_down"`
	Gateways    string `json:"gateways,omitempty"`
	UpgradeDown bool   `json:"upgrade_down"`
	IgnoreTLS   bool   `json:"ignore_tls"`
}

type opnsenseChecker struct{}

func init() { Register("opnsense", opnsenseChecker{}) }

func (opnsenseChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c OPNsenseConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "api", "ui", "index.php")
	if c.URL == "" {
		return nil, invalid("OPNsense adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("OPNsense adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Key = strings.TrimSpace(c.Key)
	c.Secret = strings.TrimSpace(c.Secret)
	if c.Key == "" || c.Secret == "" {
		return nil, invalid("OPNsense API anahtarı ve gizli değeri gerekli")
	}
	if strings.ContainsAny(c.Key, " \t\r\n:") || strings.ContainsAny(c.Secret, " \t\r\n") || len(c.Key) > 512 || len(c.Secret) > 512 {
		return nil, invalid("OPNsense API anahtarı boşluk ya da iki nokta içermemeli")
	}
	if c.MaxDown < 0 || c.MaxDown > 10000 {
		return nil, invalid("OPNsense sorunlu ağ geçidi sınırı 0-10000 olmalı")
	}
	parts := argocdList(c.Gateways)
	for _, p := range parts {
		if len(p) > 255 || strings.Contains(strings.TrimSuffix(p, "*"), "*") {
			return nil, invalid("OPNsense ağ geçidi adı geçersiz: %s", p)
		}
	}
	if len(parts) > 100 {
		return nil, invalid("OPNsense ağ geçidi listesi en çok 100 ad")
	}
	c.Gateways = strings.Join(parts, ",")
	return encode(c), nil
}

func (opnsenseChecker) Target(raw json.RawMessage) string {
	var c OPNsenseConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type opnsenseGateway struct {
	Name             string `json:"name"`
	Status           string `json:"status"`
	StatusTranslated string `json:"status_translated"`
	Monitor          string `json:"monitor"` // izleme adresi; dpinger izlemiyorsa "~"
}

type opnsenseGatewayList struct {
	Items *[]opnsenseGateway `json:"items"`
}

type opnsenseFirmware struct {
	Status         string `json:"status"`
	ProductVersion string `json:"product_version"`
	Product        struct {
		ProductVersion string          `json:"product_version"`
		ProductCheck   json.RawMessage `json:"product_check"`
	} `json:"product"`
}

// opnsenseUpdateUnknown güncelleme durumunun neden bilinmediğini söyler (saf);
// biliniyorsa boş döner. Açılıştan sonra denetim yapılana dek product_check
// null, status yine "none" gelir.
func opnsenseUpdateUnknown(f opnsenseFirmware) string {
	switch {
	case strings.EqualFold(strings.TrimSpace(f.Status), "error"):
		return "OPNsense güncelleme sunucusunu denetleyemedi"
	case string(f.Product.ProductCheck) == "null":
		return "OPNsense güncelleme denetimi yapmamış"
	}
	return ""
}

// opnsenseVerdict ağ geçidi listesini değerlendirir (saf).
func opnsenseVerdict(c OPNsenseConfig, gws []opnsenseGateway) (bool, string) {
	var names []string
	if c.Gateways != "" {
		names = strings.Split(c.Gateways, ",")
	}
	if len(gws) == 0 {
		// configd yanıt vermezse OPNsense HTTP 200 ile boş liste döner
		return false, "OPNsense ağ geçidi listesi boş: configd durmuş ya da hiç ağ geçidi tanımlı değil"
	}
	var bad []string
	total, unwatched := 0, 0
	for _, g := range gws {
		if names != nil && !netbirdMatch(names, g.Name) {
			continue
		}
		total++
		st := strings.ToLower(strings.TrimSpace(g.Status))
		if st == "none" {
			// dpinger'ın izlemediği ağ geçidi hep Online görünür
			if g.Monitor == "~" {
				unwatched++
			}
			continue
		}
		label := strings.TrimSpace(g.StatusTranslated)
		if label == "" {
			label = st
		}
		if label == "" {
			label = "?"
		}
		bad = append(bad, truncate(g.Name, 60)+" ("+truncate(label, 30)+")")
	}
	if names != nil && total == 0 {
		return false, "OPNsense: süzgece uyan ağ geçidi yok"
	}
	if len(bad) > c.MaxDown {
		if len(bad) > 5 {
			return false, fmt.Sprintf("OPNsense: %d/%d ağ geçidi sorunlu: %s ve %d ağ geçidi daha", len(bad), total, strings.Join(bad[:5], ", "), len(bad)-5)
		}
		return false, fmt.Sprintf("OPNsense: %d/%d ağ geçidi sorunlu: %s", len(bad), total, strings.Join(bad, ", "))
	}
	msg := fmt.Sprintf("OPNsense çalışıyor: %d ağ geçidi", total)
	if len(bad) > 0 {
		msg += "; " + fmt.Sprintf("sorunlu %d (sınır %d)", len(bad), c.MaxDown)
	}
	if unwatched > 0 {
		msg += "; " + fmt.Sprintf("%d ağ geçidini OPNsense izlemiyor, durumu bilinmiyor", unwatched)
	}
	return true, msg
}

// opnsenseFirmwareInfo güncelleme durumunu ve sürümü çıkarır (saf).
func opnsenseFirmwareInfo(f opnsenseFirmware) (pending bool, version string) {
	switch strings.ToLower(strings.TrimSpace(f.Status)) {
	case "update", "upgrade":
		pending = true
	}
	version = strings.TrimSpace(f.Product.ProductVersion)
	if version == "" {
		version = strings.TrimSpace(f.ProductVersion)
	}
	if len(version) > 60 || strings.ContainsAny(version, "<>{}\r\n\t ") {
		version = ""
	}
	return pending, version
}

func (opnsenseChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c OPNsenseConfig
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
		req.SetBasicAuth(c.Key, c.Secret)
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, resp.Header.Get("Content-Type"), body, nil
	}
	start := time.Now()
	code, ctype, body, err := get("/api/routes/gateway/status", 8<<20)
	ping := time.Since(start).Milliseconds()
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	var list opnsenseGatewayList
	switch {
	case code == http.StatusUnauthorized:
		return fail("OPNsense kimliği reddetti (HTTP 401): API anahtarını ve gizli değerini denetleyin")
	case code == http.StatusForbidden:
		return fail("OPNsense erişimi reddetti (HTTP 403): kullanıcıya System: Gateways yetkisini verin")
	case code == http.StatusNotFound:
		return fail("OPNsense API ucu bulunamadı (HTTP 404): adresi denetleyin")
	case code >= 300 && code < 400 && strings.HasPrefix(c.URL, "https:"):
		return fail(fmt.Sprintf("OPNsense yönlendirdi (HTTP %d): yalnız kök adresi girin", code))
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("OPNsense yönlendirdi (HTTP %d): adresi https:// ile yazın", code))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("OPNsense yanıtı HTTP %d", code))
	case !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, &list) != nil || list.Items == nil:
		return fail("OPNsense yanıtı okunamadı: adres OPNsense API'si değil olabilir")
	}
	up, msg := opnsenseVerdict(c, *list.Items)
	if !up {
		return fail(msg)
	}
	fc, fct, fb, ferr := get("/api/core/firmware/status", 1<<20)
	var fw opnsenseFirmware
	if ferr == nil && fc == http.StatusOK && strings.Contains(strings.ToLower(fct), "json") && json.Unmarshal(fb, &fw) == nil {
		pending, ver := opnsenseFirmwareInfo(fw)
		if pending && c.UpgradeDown {
			return fail("OPNsense: bekleyen güncelleme var")
		}
		if pending {
			msg += "; " + "güncelleme var"
		} else if why := opnsenseUpdateUnknown(fw); why != "" && c.UpgradeDown {
			msg += "; " + why
		}
		if ver != "" {
			msg += "; " + fmt.Sprintf("OPNsense sürümü %s", ver)
		}
	} else if c.UpgradeDown {
		msg += "; " + "güncelleme durumu okunamadı"
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
