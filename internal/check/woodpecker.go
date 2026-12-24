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

// Woodpecker CI izleyicisi. Sunucunun /healthz ucu (kimliksiz, 200/204)
// her zaman denetlenir. Belirteç (yönetici kişisel erişim belirteci)
// verilirse GET /api/queue/info okunur: kuyruk duraklatılmışsa, bekleyen
// iş max_pending sınırını aşarsa ya da bağlı işçi min_workers altına
// düşerse down.

type WoodpeckerConfig struct {
	URL        string `json:"url"` // ör. https://ci.example.com
	Token      string `json:"token,omitempty"`
	MaxPending int    `json:"max_pending,omitempty"`
	MinWorkers int    `json:"min_workers,omitempty"`
	PausedOK   bool   `json:"paused_ok,omitempty"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type woodpeckerChecker struct{}

func init() { Register("woodpecker", woodpeckerChecker{}) }

func (woodpeckerChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c WoodpeckerConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.Token = strings.TrimSpace(c.Token)
	if c.URL == "" {
		return nil, invalid("Woodpecker sunucu adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Woodpecker sunucu adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Woodpecker sunucu adresinde sorgu ya da kimlik olmamalı")
	}
	c.URL = woodpeckerRoot(c.URL)
	if c.MaxPending < 0 || c.MaxPending > 100000 {
		return nil, invalid("Bekleyen iş sınırı 0-100000 arasında olmalı")
	}
	if c.MinWorkers < 0 || c.MinWorkers > 10000 {
		return nil, invalid("İşçi alt sınırı 0-10000 arasında olmalı")
	}
	return encode(c), nil
}

func (woodpeckerChecker) Target(raw json.RawMessage) string {
	var c WoodpeckerConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// woodpeckerRoot tarayıcıdan kopyalanan sayfa adresini (.../repos/1/pipeline/3,
// .../admin/queue) sunucu köküne indirir; alt yolda sunulan sunucunun yolu kalır.
func woodpeckerRoot(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return s
	}
	if m := wpPageRe.FindStringIndex(u.Path); m != nil {
		u.Path, u.RawPath = u.Path[:m[0]], ""
		return strings.TrimRight(u.String(), "/")
	}
	return s
}

var wpPageRe = regexp.MustCompile(`/(?:repos(?:/(?:\d+(?:/.*)?|add))?|admin/.+|login)$`)

// woodpeckerQueue /api/queue/info yanıtının kullanılan kısmı.
type woodpeckerQueue struct {
	Stats *struct {
		Workers       int `json:"worker_count"`
		Pending       int `json:"pending_count"`
		WaitingOnDeps int `json:"waiting_on_deps_count"`
		Running       int `json:"running_count"`
	} `json:"stats"`
	Paused bool `json:"paused"`
}

// woodpeckerVerdict kuyruk bilgisini değerlendirir (saf).
func woodpeckerVerdict(c WoodpeckerConfig, q woodpeckerQueue, ping int64) Result {
	s := q.Stats
	detail := fmt.Sprintf("işçi %d, bekleyen %d, çalışan %d", s.Workers, s.Pending, s.Running)
	var bad []string
	if q.Paused && !c.PausedOK {
		bad = append(bad, "kuyruk duraklatılmış")
	}
	if c.MaxPending > 0 && s.Pending > c.MaxPending {
		bad = append(bad, fmt.Sprintf("bekleyen iş %d (en çok %d)", s.Pending, c.MaxPending))
	}
	if c.MinWorkers > 0 && s.Workers < c.MinWorkers {
		bad = append(bad, fmt.Sprintf("bağlı işçi %d (en az %d)", s.Workers, c.MinWorkers))
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Woodpecker: " + strings.Join(append(bad, detail), "; ")}
	}
	if q.Paused {
		detail = fmt.Sprintf("işçi %d, bekleyen %d, çalışan %d, kuyruk duraklatılmış", s.Workers, s.Pending, s.Running)
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Woodpecker sağlıklı: %s", detail)}
}

func (woodpeckerChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c WoodpeckerConfig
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
	get := func(path string, auth bool) (int, []byte, *Result) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return 0, nil, &r
		}
		if auth {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = time.Since(start).Milliseconds()
			return 0, nil, &r
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			return 0, nil, &Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: describeErr(ctx, err)}
		}
		return resp.StatusCode, body, nil
	}
	code, _, r := get("/healthz", false)
	if r != nil {
		return *r
	}
	ping := time.Since(start).Milliseconds()
	if code == http.StatusNotFound {
		return Result{Up: false, PingMs: ping, Message: "Yanıt Woodpecker sunucusu gibi görünmüyor (HTTP 404): adres sunucunun web adresi olmalı (varsayılan 8000)"}
	}
	if code != http.StatusOK && code != http.StatusNoContent {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Woodpecker sağlıksız (/healthz HTTP %d)", code)}
	}
	if c.Token == "" {
		return Result{Up: true, PingMs: ping, Message: "Woodpecker ayakta (/healthz)"}
	}
	code, body, r := get("/api/queue/info", true)
	if r != nil {
		return *r
	}
	ping = time.Since(start).Milliseconds()
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Woodpecker belirteci reddedildi (HTTP %d): kuyruk bilgisi yönetici belirteci ister", code)}
	case code != http.StatusOK:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Woodpecker kuyruk bilgisi alınamadı (HTTP %d)", code)}
	}
	var q woodpeckerQueue
	if err := json.Unmarshal(body, &q); err != nil || q.Stats == nil {
		return Result{Up: false, PingMs: ping, Message: "Woodpecker kuyruk yanıtı okunamadı"}
	}
	return woodpeckerVerdict(c, q, ping)
}
