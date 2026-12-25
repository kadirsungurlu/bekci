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

// mailcow izleyicisi. X-API-Key (salt okunur anahtar yeterli) ile
// GET /api/v1/get/status/containers okunur: state "running" olmayan kapsayıcı
// sayısı max_stopped (0) sınırını aşarsa down, ilk 5 ad iletide; ignore
// (virgüllü ad parçaları) eşleşen kapsayıcılar sayılmaz. max_queue > 0 ise
// GET /api/v1/get/mailq/all öğe sayısı sınırı aşarsa down, ertelenenler
// iletide. Sürüm /api/v1/get/status/version (hata yok sayılır). Yalnız okuma;
// yönlendirme izlenmez, anahtar iletiye girmez.

type MailcowConfig struct {
	URL        string `json:"url"`
	APIKey     string `json:"api_key"`
	MaxStopped int    `json:"max_stopped"`
	MaxQueue   int    `json:"max_queue"`
	Ignore     string `json:"ignore"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

// mailcowMailqTavan mailcow'un kuyruk listesinde verdiği en çok ileti sayısı
// (functions.mailq.inc.php); üstündeki sınır hiç aşılamaz.
const mailcowMailqTavan = 10000

type mailcowChecker struct{}

func init() { Register("mailcow", mailcowChecker{}) }

func (mailcowChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	c := MailcowConfig{MaxQueue: -1}
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Tarayıcıdan kopyalanan arayüz adresi (/admin/dashboard, /mailbox, /SOGo/so) köke iner.
	c.URL = panoKoku(c.URL, "api", "admin", "domainadmin", "user", "mailbox", "queue", "debug", "quarantine",
		"edit", "sogo", "reset-password", "index.php")
	if c.URL == "" {
		return nil, invalid("mailcow adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("mailcow adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	if c.APIKey == "" {
		return nil, invalid("mailcow API anahtarı gerekli")
	}
	if len(c.APIKey) > 256 || strings.ContainsAny(c.APIKey, "\r\n ") {
		return nil, invalid("mailcow API anahtarı geçersiz")
	}
	if c.MaxStopped < 0 || c.MaxStopped > 100 {
		return nil, invalid("mailcow çalışmayan kapsayıcı sınırı 0-100 olmalı")
	}
	if c.MaxQueue == -1 {
		c.MaxQueue = 100
	}
	if c.MaxQueue < 0 || c.MaxQueue >= mailcowMailqTavan {
		return nil, invalid("mailcow kuyruk sınırı 0-9999 olmalı: mailcow en çok 10000 ileti listeler")
	}
	var ign []string
	for _, p := range strings.Split(c.Ignore, ",") {
		if p = strings.TrimSpace(p); p != "" {
			ign = append(ign, p)
		}
	}
	c.Ignore = strings.Join(ign, ",")
	if len(c.Ignore) > 500 {
		return nil, invalid("mailcow yok sayılan kapsayıcı listesi çok uzun")
	}
	return encode(c), nil
}

func (mailcowChecker) Target(raw json.RawMessage) string {
	var c MailcowConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// mailcowErr HTTP kodu ve gövdeden hata iletisini çıkarır; boş dönerse yanıt
// değerlendirilebilir. mailcow kendi bağımlılıkları durunca HTTP 500 ile
// "Connection to ... failed" sayfası verir; gövdedeki ayrıntı iletiye girmez.
func mailcowErr(code int, body []byte) string {
	var e struct {
		Type string `json:"type"`
		Msg  string `json:"msg"`
	}
	msg := ""
	if json.Unmarshal(body, &e) == nil && e.Type == "error" {
		msg = strings.ToLower(e.Msg)
	}
	text := string(body)
	switch {
	case strings.HasPrefix(msg, "api access denied for ip "):
		return fmt.Sprintf("mailcow bu IP adresine API izni vermiyor: %s adresini API'nin izinli IP listesine ekleyin",
			truncate(strings.TrimPrefix(msg, "api access denied for ip "), 45))
	case strings.Contains(msg, "auth"):
		return "mailcow API anahtarını reddetti: anahtar yanlış ya da API kapalı"
	case code == http.StatusOK:
		return ""
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("mailcow API anahtarını reddetti (HTTP %d): anahtarı ve API'ye izinli IP listesini denetleyin", code)
	case code == http.StatusBadRequest && strings.Contains(text, "plain HTTP request was sent to HTTPS port"):
		return "Bu port HTTPS bekliyor: adresi https:// ile girin"
	case code == http.StatusNotFound:
		return "mailcow API ucu bulunamadı (HTTP 404): adres mailcow arayüzü olmalı"
	case code >= 300 && code < 400:
		return fmt.Sprintf("mailcow yönlendirdi (HTTP %d): adresi https:// ile ve MAILCOW_HOSTNAME adıyla girin", code)
	case code == http.StatusInternalServerError && strings.Contains(text, "Connection to Redis failed"):
		return "mailcow arayüzü Redis'e ulaşamıyor (redis-mailcow durmuş olabilir)"
	case code == http.StatusInternalServerError && strings.Contains(text, "Connection to database failed"):
		return "mailcow arayüzü veritabanına ulaşamıyor (mysql-mailcow durmuş olabilir)"
	case code == http.StatusInternalServerError && strings.Contains(text, "Connection to dockerapi container failed"):
		return "mailcow arayüzü dockerapi'ye ulaşamıyor (dockerapi-mailcow durmuş olabilir)"
	case code == http.StatusBadGateway || code == http.StatusGatewayTimeout:
		return fmt.Sprintf("mailcow arayüzü yanıt vermiyor (HTTP %d): php-fpm-mailcow durmuş ya da açılıyor olabilir", code)
	}
	return fmt.Sprintf("mailcow yanıtı HTTP %d", code)
}

// mailcowContainers kapsayıcı durum yanıtını değerlendirir (saf). ok=false ise
// ileti down nedenidir; ok=true ise özet iletidir.
func mailcowContainers(c MailcowConfig, code int, body []byte) (bool, string) {
	if m := mailcowErr(code, body); m != "" {
		return false, m
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(body, &raw) != nil {
		return false, "mailcow yanıtı okunamadı: adres mailcow değil olabilir"
	}
	var ign []string
	if c.Ignore != "" {
		ign = strings.Split(strings.ToLower(c.Ignore), ",")
	}
	if len(raw) == 0 {
		return false, "mailcow kapsayıcı listesi boş: dockerapi-mailcow yanıt vermiyor olabilir"
	}
	names := make([]string, 0, len(raw))
	for k := range raw {
		names = append(names, k)
	}
	sort.Strings(names)
	ignored := mailcowIgnored(names, ign)
	total := 0
	var stopped []string
	for _, k := range names {
		var ct struct {
			Container string `json:"container"`
			State     string `json:"state"`
		}
		if json.Unmarshal(raw[k], &ct) != nil {
			continue
		}
		name := strings.TrimSpace(ct.Container)
		if name == "" {
			name = k
		}
		if ignored[k] {
			continue
		}
		total++
		if st := strings.ToLower(strings.TrimSpace(ct.State)); st != "running" {
			label := truncate(name, 60)
			if st != "" && st != "exited" {
				label += " (" + truncate(st, 20) + ")"
			}
			stopped = append(stopped, label)
		}
	}
	if total == 0 {
		return false, "mailcow kapsayıcılarının hepsi yok sayılıyor: yok sayma listesini daraltın"
	}
	if len(stopped) > c.MaxStopped {
		list := strings.Join(stopped, ", ")
		if len(stopped) > 5 {
			list = strings.Join(stopped[:5], ", ") + ", ..."
		}
		return false, fmt.Sprintf("mailcow'da %d/%d kapsayıcı çalışmıyor (sınır %d): %s", len(stopped), total, c.MaxStopped, list)
	}
	msg := fmt.Sprintf("mailcow çalışıyor: %d/%d kapsayıcı", total-len(stopped), total)
	if len(stopped) > 0 {
		msg += "; " + fmt.Sprintf("Çalışmayan kapsayıcılar sınır içinde: %s", strings.Join(stopped, ", "))
	}
	return true, msg
}

// mailcowIgnored yok sayılan kapsayıcıları bulur. Tam ad ("postfix" ya da
// "postfix-mailcow") varsa yalnız o atlanır; yoksa ad parçası aranır. Böylece
// "postfix" yazmak postfix-tlspol-mailcow'u gizlemez.
func mailcowIgnored(names, ign []string) map[string]bool {
	out := map[string]bool{}
	for _, p := range ign {
		exact := false
		for _, n := range names {
			if l := strings.ToLower(n); l == p || l == p+"-mailcow" {
				out[n], exact = true, true
			}
		}
		if exact {
			continue
		}
		for _, n := range names {
			if strings.Contains(strings.ToLower(n), p) {
				out[n] = true
			}
		}
	}
	return out
}

// mailcowPostfixDown postfix kapsayıcısının listede olup çalışmadığını söyler:
// o durumda mailcow kuyruğu hata yerine boş liste olarak verir.
func mailcowPostfixDown(body []byte) bool {
	var raw map[string]struct {
		State string `json:"state"`
	}
	if json.Unmarshal(body, &raw) != nil {
		return false
	}
	ct, ok := raw["postfix-mailcow"]
	return ok && !strings.EqualFold(strings.TrimSpace(ct.State), "running")
}

// mailcowQueue posta kuyruğu yanıtını değerlendirir (saf).
func mailcowQueue(c MailcowConfig, code int, body []byte) (bool, string) {
	if m := mailcowErr(code, body); m != "" {
		return false, m
	}
	var items []struct {
		Queue string `json:"queue_name"`
	}
	if json.Unmarshal(body, &items) != nil {
		return false, "mailcow posta kuyruğu okunamadı"
	}
	deferred := 0
	for _, it := range items {
		if strings.EqualFold(it.Queue, "deferred") {
			deferred++
		}
	}
	if len(items) > c.MaxQueue {
		return false, fmt.Sprintf("mailcow posta kuyruğunda %d ileti var, %d ertelenmiş (sınır %d)", len(items), deferred, c.MaxQueue)
	}
	return true, fmt.Sprintf("Posta kuyruğu %d ileti, %d ertelenmiş", len(items), deferred)
}

func (mailcowChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c MailcowConfig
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
	get := func(path string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("X-API-Key", c.APIKey)
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		return resp.StatusCode, body, nil
	}
	start := time.Now()
	code, body, err := get("/api/v1/get/status/containers")
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	ok, msg := mailcowContainers(c, code, body)
	if !ok {
		return Result{Up: false, PingMs: ping, Message: msg}
	}
	parts := []string{msg}
	if c.MaxQueue > 0 && mailcowPostfixDown(body) {
		parts = append(parts, "Posta kuyruğu okunamadı: postfix-mailcow çalışmıyor")
	} else if c.MaxQueue > 0 {
		code, body, err := get("/api/v1/get/mailq/all")
		if err != nil {
			return Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}
		}
		qok, qmsg := mailcowQueue(c, code, body)
		if !qok {
			return Result{Up: false, PingMs: ping, Message: qmsg}
		}
		parts = append(parts, qmsg)
	}
	if code, body, err := get("/api/v1/get/status/version"); err == nil && code == http.StatusOK {
		var v struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(body, &v) == nil && strings.TrimSpace(v.Version) != "" {
			parts = append(parts, fmt.Sprintf("mailcow sürümü %s", truncate(strings.TrimSpace(v.Version), 40)))
		}
	}
	return Result{Up: true, PingMs: ping, Message: strings.Join(parts, "; ")}
}
