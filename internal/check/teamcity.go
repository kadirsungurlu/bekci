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

// TeamCity izleyicisi. Erişim belirteciyle (Bearer) GET /app/rest/server
// okunur: yanıt gelmezse ya da sunucu başlatılıyor/bakımdaysa down.
// check_agents açıksa yetkili ve etkin olup bağlı olmayan ajan sayısı
// max_disconnected sınırını aşarsa down; min_connected bağlı ajan alt
// sınırı; max_queue kuyrukta bekleyen derleme üst sınırı.

type TeamCityConfig struct {
	URL             string `json:"url"`             // ör. https://teamcity.example.com
	Token           string `json:"token,omitempty"` // boşsa misafir erişimi (/guestAuth)
	CheckAgents     bool   `json:"check_agents,omitempty"`
	MaxDisconnected int    `json:"max_disconnected,omitempty"`
	MinConnected    int    `json:"min_connected,omitempty"`
	MaxQueue        int    `json:"max_queue,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

// teamcityPages sunucu kökünden sonra gelen bilinen TeamCity sayfaları.
var teamcityPages = map[string]bool{"project": true, "buildConfiguration": true, "build": true, "agents": true,
	"agent": true, "queue": true, "favorite": true, "admin": true, "guestAuth": true, "httpAuth": true, "app": true}

// teamcityRoot sunucu alanına yapıştırılan sayfa adresini (ör.
// .../buildConfiguration/Web_Derle?mode=builds) sunucunun köküne indirir;
// tanınmayan yol ve sorgu olduğu gibi kalır.
func teamcityRoot(s string) string {
	s = strings.TrimRight(strings.TrimSpace(s), "/")
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return s
	}
	parts := strings.Split(u.Path, "/")
	for i, p := range parts {
		if i > 0 && (teamcityPages[p] || i == len(parts)-1 && strings.HasSuffix(p, ".html")) {
			u.Path, u.RawPath, u.RawQuery, u.Fragment = strings.Join(parts[:i], "/"), "", "", ""
			return strings.TrimRight(u.String(), "/")
		}
	}
	return s
}

type teamcityChecker struct{}

func init() { Register("teamcity", teamcityChecker{}) }

func (teamcityChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c TeamCityConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = teamcityRoot(c.URL)
	c.Token = strings.TrimSpace(c.Token)
	if c.URL == "" {
		return nil, invalid("TeamCity sunucu adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("TeamCity sunucu adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("TeamCity sunucu adresinde sorgu ya da kimlik olmamalı")
	}
	if len(c.Token) > 500 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("TeamCity erişim belirteci geçersiz")
	}
	if c.MaxDisconnected < 0 || c.MaxDisconnected > 10000 {
		return nil, invalid("Bağlı olmayan ajan sınırı 0-10000 arasında olmalı")
	}
	if c.MinConnected < 0 || c.MinConnected > 10000 {
		return nil, invalid("Bağlı ajan alt sınırı 0-10000 arasında olmalı")
	}
	if c.MaxQueue < 0 || c.MaxQueue > 100000 {
		return nil, invalid("Kuyruk sınırı 0-100000 arasında olmalı")
	}
	return encode(c), nil
}

func (teamcityChecker) Target(raw json.RawMessage) string {
	var c TeamCityConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type teamcityServer struct {
	Version string `json:"version"`
}

type teamcityAgents struct {
	Count int `json:"count"`
	Agent []struct {
		Name string `json:"name"`
	} `json:"agent"`
}

type teamcityQueue struct {
	Count int `json:"count"`
}

// teamcityState değerlendirmede kullanılan toplanmış durum.
type teamcityState struct {
	Version      string
	Agents       bool
	Connected    int
	Disconnected []string
	Queue        int
	QueueRead    bool
}

// teamcityVerdict toplanmış durumu değerlendirir (saf).
func teamcityVerdict(c TeamCityConfig, s teamcityState, ping int64) Result {
	var parts []string
	if s.Agents {
		parts = append(parts, fmt.Sprintf("bağlı ajan %d, bağlı olmayan %d", s.Connected, len(s.Disconnected)))
	}
	if s.QueueRead {
		parts = append(parts, fmt.Sprintf("kuyrukta %d derleme", s.Queue))
	}
	var bad []string
	if s.Agents && len(s.Disconnected) > c.MaxDisconnected {
		names := s.Disconnected
		if len(names) > 5 {
			names = names[:5]
		}
		bad = append(bad, fmt.Sprintf("bağlı olmayan ajan %d (en çok %d): %s", len(s.Disconnected), c.MaxDisconnected, strings.Join(names, ", ")))
	}
	if s.Agents && c.MinConnected > 0 && s.Connected < c.MinConnected {
		bad = append(bad, fmt.Sprintf("bağlı ajan %d (en az %d)", s.Connected, c.MinConnected))
	}
	if s.QueueRead && c.MaxQueue > 0 && s.Queue > c.MaxQueue {
		bad = append(bad, fmt.Sprintf("kuyrukta %d derleme (en çok %d)", s.Queue, c.MaxQueue))
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "TeamCity: " + strings.Join(bad, "; ")}
	}
	if len(parts) > 0 {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("TeamCity sağlıklı (%s): %s", s.Version, strings.Join(parts, ", "))}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("TeamCity sağlıklı (%s)", s.Version)}
}

func (teamcityChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c TeamCityConfig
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
	prefix := ""
	if c.Token == "" {
		prefix = "/guestAuth"
	}
	get := func(path string, v any) *Result {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+prefix+path, nil)
		if err != nil {
			r := down(err.Error())
			return &r
		}
		if c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = time.Since(start).Milliseconds()
			return &r
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		ping := time.Since(start).Milliseconds()
		if err != nil {
			return &Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}
		}
		switch code := resp.StatusCode; {
		case code == http.StatusUnauthorized && c.Token == "":
			return &Result{Up: false, PingMs: ping, Message: "TeamCity misafir erişimi kapalı (HTTP 401): erişim belirteci girin"}
		case code == http.StatusForbidden && c.Token == "":
			return &Result{Up: false, PingMs: ping, Message: "TeamCity misafir kullanıcısının izni yok (HTTP 403): erişim belirteci girin"}
		case code == http.StatusUnauthorized:
			return &Result{Up: false, PingMs: ping, Message: "TeamCity belirteci reddedildi (HTTP 401)"}
		case code == http.StatusForbidden:
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("TeamCity erişim izni yok (HTTP 403, %s): belirtecin sahibi ajanları ve kuyruğu görebilmeli", path)}
		case code == http.StatusServiceUnavailable:
			return &Result{Up: false, PingMs: ping, Message: "TeamCity hazır değil (HTTP 503): sunucu başlatılıyor ya da bakımda"}
		case code == http.StatusNotFound:
			return &Result{Up: false, PingMs: ping, Message: "Yanıt TeamCity sunucusu gibi görünmüyor (HTTP 404): adres sunucunun kök adresi olmalı (varsayılan 8111)"}
		case code >= 300 && code < 400:
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("TeamCity yönlendirdi (HTTP %d): adres https:// ya da doğru kök adres olmalı", code)}
		case code != http.StatusOK:
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("TeamCity yanıtı HTTP %d", code)}
		}
		if err := json.Unmarshal(body, v); err != nil {
			return &Result{Up: false, PingMs: ping, Message: "TeamCity yanıtı okunamadı"}
		}
		return nil
	}
	var srv teamcityServer
	if r := get("/app/rest/server", &srv); r != nil {
		return *r
	}
	if srv.Version == "" {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "TeamCity yanıtı okunamadı"}
	}
	s := teamcityState{Version: srv.Version}
	if c.CheckAgents {
		var on, off teamcityAgents
		if r := get("/app/rest/agents?locator="+url.QueryEscape("authorized:true,enabled:true,connected:true")+"&fields=count", &on); r != nil {
			return *r
		}
		if r := get("/app/rest/agents?locator="+url.QueryEscape("authorized:true,enabled:true,connected:false")+"&fields=count,agent(name)", &off); r != nil {
			return *r
		}
		s.Agents = true
		s.Connected = on.Count
		for _, a := range off.Agent {
			s.Disconnected = append(s.Disconnected, a.Name)
		}
		for len(s.Disconnected) < off.Count {
			s.Disconnected = append(s.Disconnected, "?")
		}
	}
	if c.MaxQueue > 0 {
		var q teamcityQueue
		if r := get("/app/rest/buildQueue?fields=count", &q); r != nil {
			return *r
		}
		s.Queue, s.QueueRead = q.Count, true
	}
	return teamcityVerdict(c, s, time.Since(start).Milliseconds())
}
