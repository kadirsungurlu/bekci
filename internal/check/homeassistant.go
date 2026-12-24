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

// Home Assistant izleyicisi (REST API). Uzun ömürlü erişim belirteciyle
// (Authorization: Bearer) önce GET /api/ ("API running."), sonra GET
// /api/config (sürüm, konum adı) ve GET /api/states okunur. Durumu
// "unavailable" olan varlıklar (include_unknown açıksa "unknown" olanlar da)
// sorunlu sayılır; sayı max_unavailable sınırını aşarsa down, ilk 5
// entity_id iletide. Varlık süzgeci (virgülle, sonda * önek; ör. sensor.*)
// yalnız uyan varlıkları sayar, hiçbiri uymazsa down. Salt okunur: hiçbir
// servis çağrılmaz. Yönlendirme izlenmez; belirteç iletiye yazılmaz.

type HomeAssistantConfig struct {
	URL            string `json:"url"` // ör. http://homeassistant.local:8123
	Token          string `json:"token,omitempty"`
	MaxUnavailable int    `json:"max_unavailable"`
	IncludeUnknown bool   `json:"include_unknown"`
	Entities       string `json:"entities,omitempty"`
	IgnoreTLS      bool   `json:"ignore_tls"`
}

type homeAssistantChecker struct{}

func init() { Register("homeassistant", homeAssistantChecker{}) }

func (homeAssistantChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c HomeAssistantConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, "/api"), "/")
	if c.URL == "" {
		return nil, invalid("Home Assistant adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Home Assistant adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Home Assistant uzun ömürlü erişim belirteci gerekli")
	}
	if len(c.Token) > 2048 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Home Assistant belirteci geçersiz")
	}
	if c.MaxUnavailable < 0 || c.MaxUnavailable > 100000 {
		return nil, invalid("Home Assistant varlık sınırı 0-100000 olmalı")
	}
	if c.Entities, err = prtgNames(c.Entities, "Home Assistant varlık adı geçersiz: %s", "Home Assistant varlık listesi en çok 100 ad"); err != nil {
		return nil, err
	}
	return encode(c), nil
}

func (homeAssistantChecker) Target(raw json.RawMessage) string {
	var c HomeAssistantConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type haState struct {
	EntityID string `json:"entity_id"`
	State    string `json:"state"`
}

// homeAssistantVerdict varlık durumlarını değerlendirir (saf).
func homeAssistantVerdict(c HomeAssistantConfig, states []haState) (bool, string) {
	var filter []string
	if c.Entities != "" {
		filter = strings.Split(c.Entities, ",")
	}
	var bad []string
	n, unknown := 0, 0
	for _, s := range states {
		id := strings.TrimSpace(s.EntityID)
		if id == "" || !netbirdMatch(filter, id) {
			continue
		}
		n++
		switch strings.ToLower(strings.TrimSpace(s.State)) {
		case "unavailable":
		case "unknown":
			if !c.IncludeUnknown {
				unknown++
				continue
			}
		default:
			continue
		}
		bad = append(bad, truncate(id, 80))
	}
	if filter != nil && n == 0 {
		return false, "Home Assistant: süzgece uyan varlık yok"
	}
	if len(bad) > c.MaxUnavailable {
		if len(bad) > 5 {
			return false, fmt.Sprintf("Home Assistant: %d varlık kullanılamıyor: %s ve %d varlık daha", len(bad), strings.Join(bad[:5], ", "), len(bad)-5)
		}
		return false, fmt.Sprintf("Home Assistant: %d varlık kullanılamıyor: %s", len(bad), strings.Join(bad, ", "))
	}
	msg := fmt.Sprintf("Home Assistant çalışıyor: %d varlık", n)
	if len(bad) > 0 {
		msg += "; " + fmt.Sprintf("kullanılamayan %d (sınır %d)", len(bad), c.MaxUnavailable)
	}
	if unknown > 0 {
		msg += "; " + fmt.Sprintf("bilinmeyen durumda %d", unknown)
	}
	return true, msg
}

// homeAssistantVersion GET /api/config yanıtından sürümü ve kurtarma kipini
// okur (saf). Yapılandırma okunamazsa Home Assistant kurtarma kipinde açılır:
// API yanıt verir ama tümleştirmeler ve varlıkları yüklenmez.
func homeAssistantVersion(body []byte) (string, bool) {
	var cfg struct {
		Version  string `json:"version"`
		Recovery bool   `json:"recovery_mode"`
	}
	if json.Unmarshal(body, &cfg) != nil {
		return "", false
	}
	v := strings.TrimSpace(cfg.Version)
	if v == "" || len(v) > 40 || strings.ContainsAny(v, "<>{}\r\n\t ") {
		v = ""
	}
	return v, cfg.Recovery
}

func (homeAssistantChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c HomeAssistantConfig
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
	var ping int64
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	get := func(path string) ([]byte, string) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return nil, "Home Assistant isteği hazırlanamadı"
		}
		req.Header.Set("Authorization", "Bearer "+c.Token)
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if ping == 0 {
			ping = time.Since(start).Milliseconds()
		}
		if err != nil {
			return nil, describeErr(ctx, err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		code := resp.StatusCode
		switch {
		case code == http.StatusUnauthorized:
			return nil, "Home Assistant belirteci reddetti (HTTP 401): profil sayfasında yeni bir uzun ömürlü erişim belirteci oluşturun"
		case code == http.StatusForbidden:
			return nil, "Home Assistant erişimi reddetti (HTTP 403): belirteci ve ip_ban/güvenilir ağ ayarlarını denetleyin"
		case code == http.StatusNotFound:
			return nil, "Home Assistant API ucu bulunamadı (HTTP 404): adresi denetleyin (ör. http://homeassistant.local:8123)"
		case code >= 300 && code < 400:
			return nil, fmt.Sprintf("Home Assistant yönlendirdi (HTTP %d): adresi doğru şema ve bağlantı noktasıyla yazın", code)
		case code != http.StatusOK:
			return nil, fmt.Sprintf("Home Assistant yanıtı HTTP %d", code)
		case !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "json"):
			return nil, "Home Assistant yanıtı okunamadı: adres Home Assistant API'si değil olabilir"
		}
		return body, ""
	}
	body, msg := get("/api/")
	if msg != "" {
		return fail(msg)
	}
	var ok struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &ok) != nil || !strings.Contains(strings.ToLower(ok.Message), "api running") {
		return fail("Home Assistant yanıtı okunamadı: adres Home Assistant API'si değil olabilir")
	}
	version := ""
	if body, msg = get("/api/config"); msg == "" {
		var recovery bool
		if version, recovery = homeAssistantVersion(body); recovery {
			return fail("Home Assistant kurtarma kipinde (recovery_mode): yapılandırma yüklenemedi, tümleştirmeler çalışmıyor")
		}
	}
	body, msg = get("/api/states")
	if msg != "" {
		return fail(msg)
	}
	var states []haState
	if json.Unmarshal(body, &states) != nil {
		return fail("Home Assistant yanıtı okunamadı: adres Home Assistant API'si değil olabilir")
	}
	up, msg := homeAssistantVerdict(c, states)
	if !up {
		return fail(msg)
	}
	if version != "" {
		msg += "; " + fmt.Sprintf("Home Assistant sürümü %s", version)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
