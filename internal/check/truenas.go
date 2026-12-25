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

	"github.com/coder/websocket"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// TrueNAS izleyicisi (SCALE / CORE). Önce kimliksiz GET /api/versions sorulur:
//   - Sürüm listesi dönerse (25.04 ve sonrası; REST 26'dan beri yok) WebSocket
//     üstünden JSON-RPC 2.0 kullanılır (/api/current): auth.login_with_api_key,
//     pool.query, alert.list, system.version.
//   - Dönmezse eski REST API v2.0: Bearer anahtarıyla GET /api/v2.0/pool,
//     /alert/list ve /system/version.
// status ONLINE olmayan ya da healthy false olan havuz sorunlu sayılır; sayı
// max_down sınırını aşarsa down, ilk 5 ad durumuyla iletide. Kapatılmamış
// (dismissed false) CRITICAL/ERROR/ALERT/EMERGENCY uyarı sayısı max_alerts
// sınırını aşarsa down (ilk 5 uyarı sınıfı iletide); WARNING uyarılar yalnız
// iletide. TrueNAS 25.04+ düz HTTP ile kullanılan anahtarı iptal eder: sürüm
// sorgusu adresin HTTP olduğunu gösterirse anahtar hiç gönderilmez.

type TrueNASConfig struct {
	URL       string `json:"url"` // ör. https://nas.ornek.com
	Token     string `json:"token,omitempty"`
	MaxDown   int    `json:"max_down"`
	MaxAlerts int    `json:"max_alerts"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type truenasChecker struct{}

func init() { Register("truenas", truenasChecker{}) }

func (truenasChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c TrueNASConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "ui", "api")
	if c.URL == "" {
		return nil, invalid("TrueNAS adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("TrueNAS adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("TrueNAS API anahtarı gerekli")
	}
	if strings.ContainsAny(c.Token, " \t\r\n") || len(c.Token) > 512 {
		return nil, invalid("TrueNAS API anahtarı boşluk içermemeli")
	}
	if c.MaxDown < 0 || c.MaxDown > 10000 {
		return nil, invalid("TrueNAS sorunlu havuz sınırı 0-10000 olmalı")
	}
	if c.MaxAlerts < 0 || c.MaxAlerts > 10000 {
		return nil, invalid("TrueNAS kritik uyarı sınırı 0-10000 olmalı")
	}
	return encode(c), nil
}

func (truenasChecker) Target(raw json.RawMessage) string {
	var c TrueNASConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type truenasPool struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Healthy *bool  `json:"healthy"`
}

type truenasAlert struct {
	Level     string `json:"level"`
	Klass     string `json:"klass"`
	Dismissed bool   `json:"dismissed"`
}

// truenasVerdict havuz ve uyarı listelerini değerlendirir (saf).
func truenasVerdict(c TrueNASConfig, pools []truenasPool, alerts []truenasAlert) (bool, string) {
	var bad []string
	for _, p := range pools {
		st := strings.ToUpper(strings.TrimSpace(p.Status))
		if st == "ONLINE" && (p.Healthy == nil || *p.Healthy) {
			continue
		}
		label := st
		if st == "ONLINE" {
			label = "unhealthy"
		} else if st == "" {
			label = "?"
		}
		bad = append(bad, truncate(p.Name, 60)+" ("+truncate(label, 30)+")")
	}
	var crit []string
	seen := map[string]bool{}
	ncrit, warn := 0, 0
	for _, a := range alerts {
		if a.Dismissed {
			continue
		}
		switch strings.ToUpper(a.Level) {
		case "CRITICAL", "ERROR", "ALERT", "EMERGENCY":
			ncrit++
			k := truncate(strings.TrimSpace(a.Klass), 60)
			if k == "" {
				k = "?"
			}
			if !seen[k] {
				seen[k] = true
				crit = append(crit, k)
			}
		case "WARNING":
			warn++
		}
	}
	var down []string
	if len(bad) > c.MaxDown {
		if len(bad) > 5 {
			down = append(down, fmt.Sprintf("TrueNAS: %d/%d havuz sorunlu: %s ve %d havuz daha", len(bad), len(pools), strings.Join(bad[:5], ", "), len(bad)-5))
		} else {
			down = append(down, fmt.Sprintf("TrueNAS: %d/%d havuz sorunlu: %s", len(bad), len(pools), strings.Join(bad, ", ")))
		}
	}
	if ncrit > c.MaxAlerts {
		if len(crit) > 5 {
			down = append(down, fmt.Sprintf("TrueNAS: %d kritik uyarı: %s ve %d tür daha", ncrit, strings.Join(crit[:5], ", "), len(crit)-5))
		} else {
			down = append(down, fmt.Sprintf("TrueNAS: %d kritik uyarı: %s", ncrit, strings.Join(crit, ", ")))
		}
	}
	if len(down) > 0 {
		return false, strings.Join(down, "; ")
	}
	msg := fmt.Sprintf("TrueNAS çalışıyor: %d havuz", len(pools))
	if len(bad) > 0 {
		msg += "; " + fmt.Sprintf("sorunlu %d (sınır %d)", len(bad), c.MaxDown)
	}
	if ncrit > 0 {
		msg += "; " + fmt.Sprintf("kritik uyarı %d (sınır %d)", ncrit, c.MaxAlerts)
	}
	if warn > 0 {
		msg += "; " + fmt.Sprintf("uyarı %d", warn)
	}
	return true, msg
}

// truenasVersion GET /api/v2.0/system/version yanıtını (JSON metin) okur.
func truenasVersion(body []byte) string {
	var v string
	if json.Unmarshal(body, &v) != nil {
		return ""
	}
	v = strings.TrimSpace(v)
	if v == "" || len(v) > 60 || strings.ContainsAny(v, "<>{}\r\n\t ") {
		return ""
	}
	return v
}

func (truenasChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c TrueNASConfig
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
	get := func(path string, limit int64, auth bool) (int, string, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, "", nil, err
		}
		req.Header.Set("Accept", "application/json")
		if auth {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, resp.Header.Get("Content-Type"), body, nil
	}
	start := time.Now()
	var ping int64
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	read := func(path string, out any) *Result {
		code, ctype, body, err := get(path, 16<<20, true)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = ping
			return &r
		}
		var r Result
		switch {
		case code == http.StatusUnauthorized:
			r = fail("TrueNAS kimliği reddetti (HTTP 401): API anahtarını denetleyin; HTTP üzerinden kullanılan anahtarı TrueNAS iptal eder, https kullanın")
		case code == http.StatusForbidden && len(strings.TrimSpace(string(body))) == 0:
			// 25.04+ REST, /api/versions'a ulaşılamayınca buraya düşülür: salt okunur
			// yönetici anahtarına her uçta boş gövdeli 403 verir (25.10.1'de ölçüldü).
			r = fail("TrueNAS erişimi reddetti (HTTP 403): TrueNAS 25.04 ve sonrasında REST API salt okunur anahtarı kabul etmez; aradaki vekilde /api/versions ve /api/current (WebSocket) erişimini açın ya da tam yönetici anahtarı kullanın")
		case code == http.StatusForbidden:
			r = fail("TrueNAS erişimi reddetti (HTTP 403): anahtarın kullanıcısına salt okunur yönetici (Read-Only Admin) rolü verin")
		case code == http.StatusNotFound:
			r = fail("TrueNAS API ucu bulunamadı (HTTP 404): adresi denetleyin (TrueNAS web arayüzünün adresi)")
		case code >= 300 && code < 400:
			r = fail(fmt.Sprintf("TrueNAS yönlendirdi (HTTP %d): adresi https:// ile yazın", code))
		case code != http.StatusOK:
			r = fail(fmt.Sprintf("TrueNAS yanıtı HTTP %d", code))
		case !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, out) != nil:
			r = fail("TrueNAS yanıtı okunamadı: adres TrueNAS API'si değil olabilir")
		default:
			return nil
		}
		return &r
	}
	code, _, body, err := get("/api/versions", 1<<20, false)
	ping = time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	if code >= 300 && code < 400 {
		return fail(fmt.Sprintf("TrueNAS yönlendirdi (HTTP %d): adresi https:// ile yazın", code))
	}
	var versions []string
	if code == http.StatusOK && json.Unmarshal(body, &versions) == nil && len(versions) > 0 {
		if !strings.HasPrefix(strings.ToLower(c.URL), "https:") {
			return fail("TrueNAS düz HTTP ile kullanılan API anahtarını iptal eder; anahtar gönderilmedi, adresi https:// ile yazın")
		}
		up, msg := truenasRPC(ctx, client, c)
		return Result{Up: up, PingMs: ping, Message: msg}
	}
	var pools []truenasPool
	if r := read("/api/v2.0/pool", &pools); r != nil {
		return *r
	}
	var alerts []truenasAlert
	if r := read("/api/v2.0/alert/list", &alerts); r != nil {
		return *r
	}
	up, msg := truenasVerdict(c, pools, alerts)
	if !up {
		return fail(msg)
	}
	if vc, _, vb, err := get("/api/v2.0/system/version", 64<<10, true); err == nil && vc == http.StatusOK {
		if v := truenasVersion(vb); v != "" {
			msg += "; " + fmt.Sprintf("TrueNAS sürümü %s", v)
		}
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}

// truenasRPCError JSON-RPC hata nesnesi; TrueNAS ayrıntıyı data altında verir.
type truenasRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Errname string `json:"errname"`
		Reason  string `json:"reason"`
	} `json:"data"`
}

// truenasRPCFail yöntem hatasını iletiye çevirir (saf).
func truenasRPCFail(method string, e truenasRPCError) string {
	if e.Data.Errname == "EACCES" || e.Data.Errname == "EPERM" || e.Data.Errname == "ENOTAUTHENTICATED" {
		return fmt.Sprintf("TrueNAS erişimi reddetti (%s): anahtarın kullanıcısına salt okunur yönetici (Read-Only Admin) rolü verin", method)
	}
	why := strings.Join(strings.Fields(e.Data.Reason), " ")
	if why == "" {
		why = strings.Join(strings.Fields(e.Message), " ")
	}
	return fmt.Sprintf("TrueNAS hata döndürdü (%s): %s", method, truncate(why, 200))
}

// truenasRPC 25.04 ve sonrasının WebSocket JSON-RPC API'siyle denetler.
func truenasRPC(ctx context.Context, client *http.Client, c TrueNASConfig) (bool, string) {
	conn, resp, err := websocket.Dial(ctx, c.URL+"/api/current", &websocket.DialOptions{HTTPClient: client})
	if err != nil {
		if resp != nil && resp.StatusCode != http.StatusSwitchingProtocols {
			return false, fmt.Sprintf("TrueNAS WebSocket bağlantısı kurulamadı (HTTP %d): aradaki ters vekil WebSocket geçirmeli", resp.StatusCode)
		}
		return false, describeErr(ctx, err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(16 << 20)
	id := 0
	// call yanıtı out'a yazar; boş olmayan dönüş hata iletisidir.
	call := func(method string, out any, params ...any) string {
		id++
		if params == nil {
			params = []any{}
		}
		req, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
		if err := conn.Write(ctx, websocket.MessageText, req); err != nil {
			return describeErr(ctx, err)
		}
		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				if websocket.CloseStatus(err) == websocket.StatusPolicyViolation {
					return "TrueNAS bağlantıyı kapattı: bu adresin web arayüzüne erişim izni yok (izinli IP listesi)"
				}
				return describeErr(ctx, err)
			}
			var m struct {
				ID     *int             `json:"id"`
				Result json.RawMessage  `json:"result"`
				Error  *truenasRPCError `json:"error"`
			}
			if json.Unmarshal(data, &m) != nil {
				return "TrueNAS yanıtı okunamadı: adres TrueNAS API'si değil olabilir"
			}
			if m.Error != nil && (m.ID == nil || *m.ID == id) {
				return truenasRPCFail(method, *m.Error)
			}
			if m.ID == nil || *m.ID != id {
				continue // bildirim
			}
			if json.Unmarshal(m.Result, out) != nil {
				return "TrueNAS yanıtı okunamadı: adres TrueNAS API'si değil olabilir"
			}
			return ""
		}
	}
	var ok bool
	if msg := call("auth.login_with_api_key", &ok, c.Token); msg != "" {
		return false, msg
	}
	if !ok {
		return false, "TrueNAS API anahtarını reddetti: anahtar yanlış, süresi dolmuş ya da iptal edilmiş (düz HTTP ile kullanılan anahtarı TrueNAS iptal eder) ya da kullanıcısının TrueNAS yetkisi yok"
	}
	var pools []truenasPool
	if msg := call("pool.query", &pools); msg != "" {
		return false, msg
	}
	var alerts []truenasAlert
	if msg := call("alert.list", &alerts); msg != "" {
		return false, msg
	}
	up, msg := truenasVerdict(c, pools, alerts)
	if !up {
		return false, msg
	}
	var ver json.RawMessage
	if call("system.version", &ver) == "" {
		if v := truenasVersion(ver); v != "" {
			msg += "; " + fmt.Sprintf("TrueNAS sürümü %s", v)
		}
	}
	conn.Close(websocket.StatusNormalClosure, "")
	return true, msg
}
