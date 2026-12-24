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

// CockroachDB izleyicisi. Yönetim arayüzü portundaki (8080) kimliksiz
// /health?ready=1 ucu okunur: 503 (düğüm boşaltılıyor ya da canlı değil)
// çalışmıyor sayılır. check_nodes ile /api/v2/nodes/ okunur ve canlılık
// durumu DEAD, UNAVAILABLE ya da UNKNOWN olan düğüm sayısı max_dead'i aşarsa
// çalışmıyor sayılır; DECOMMISSIONED düğümler atlanır, count_draining ile
// DRAINING/DECOMMISSIONING de sayılır; kapalıyken yalnız iletide görünürler
// (düzgün kapatılan düğüm DEAD olana dek DRAINING kalır). Güvenli kümede
// kullanıcı adı + parola ile /api/v2/login/ oturumu açılır
// (X-Cockroach-API-Session). Güvensiz (--insecure) kümede giriş ucu her
// kullanıcıyı 401 ile reddeder ama liste kimliksiz açıktır; bu yüzden 401'den
// sonra liste bir kez oturumsuz denenir. Oturum denetim
// sonunda /api/v2/logout/ ile kapatılır.

const (
	crdbReadyPath  = "/health?ready=1"
	crdbNodesPath  = "/api/v2/nodes/"
	crdbLoginPath  = "/api/v2/login/"
	crdbLogoutPath = "/api/v2/logout/"
	crdbSession    = "X-Cockroach-API-Session"
)

type CockroachConfig struct {
	URL        string `json:"url"` // ör. https://crdb.example.com:8080
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"`
	CheckNodes bool   `json:"check_nodes,omitempty"`
	MaxDead    int    `json:"max_dead,omitempty"`
	CountDrain bool   `json:"count_draining,omitempty"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type cockroachChecker struct{}

func init() { Register("cockroach", cockroachChecker{}) }

func (cockroachChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CockroachConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoAdresi(c.URL, "/health", "/_status/vars", "/api/v2/nodes", "/api/v2")
	if c.URL == "" {
		return nil, invalid("CockroachDB adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("CockroachDB adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("CockroachDB adresinde sorgu ya da kimlik olmamalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 200 || strings.ContainsAny(c.Username, "\r\n") {
		return nil, invalid("Geçersiz CockroachDB kullanıcı adı")
	}
	if !c.CheckNodes {
		c.Username, c.Password, c.MaxDead, c.CountDrain = "", "", 0, false
	}
	if c.Username == "" {
		c.Password = ""
	}
	if c.MaxDead < 0 || c.MaxDead > 10000 {
		return nil, invalid("Ölü düğüm sınırı 0-10000 olmalı")
	}
	return encode(c), nil
}

func (cockroachChecker) Target(raw json.RawMessage) string {
	var c CockroachConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type crdbNode struct {
	NodeID   int `json:"node_id"`
	Liveness int `json:"liveness_status"`
	Address  struct {
		Addr string `json:"address_field"`
	} `json:"address"`
}

// Canlılık durumları (livenesspb.NodeLivenessStatus).
const (
	crdbUnknown         = 0
	crdbDead            = 1
	crdbUnavailable     = 2
	crdbLive            = 3
	crdbDecommissioning = 4
	crdbDecommissioned  = 5
	crdbDraining        = 6
)

func (cockroachChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CockroachConfig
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
	do := func(method, path, session string, form url.Values, limit int64) (int, []byte, error) {
		var body io.Reader
		if form != nil {
			body = strings.NewReader(form.Encode())
		}
		req, err := http.NewRequestWithContext(ctx, method, c.URL+path, body)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if session != "" {
			req.Header.Set(crdbSession, session)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, b, err
	}
	start := time.Now()
	code, body, err := do(http.MethodGet, crdbReadyPath, "", nil, 64<<10)
	ping := time.Since(start).Milliseconds()
	switch {
	case err != nil:
		return down(describeErr(ctx, err))
	case code == http.StatusServiceUnavailable:
		msg := "CockroachDB düğümü hazır değil (HTTP 503)"
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &e) == nil && strings.TrimSpace(e.Error) != "" {
			m := strings.TrimSpace(e.Error)
			if len(m) > 160 {
				m = m[:160] + "..."
			}
			msg += ": " + m
		}
		return Result{Up: false, PingMs: ping, Message: msg}
	case code != http.StatusOK:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt CockroachDB sağlık ucu gibi görünmüyor (HTTP %d)", code)}
	}
	if htmlPage(body) {
		return Result{Up: false, PingMs: ping, Message: htmlPageMsg("CockroachDB")}
	}
	if !c.CheckNodes {
		return Result{Up: true, PingMs: ping, Message: "CockroachDB düğümü hazır"}
	}
	session, denied := "", false
	if c.Username != "" {
		code, body, err := do(http.MethodPost, crdbLoginPath, "", url.Values{"username": {c.Username}, "password": {c.Password}}, 64<<10)
		if err != nil {
			return down(describeErr(ctx, err))
		}
		var s struct {
			Session string `json:"session"`
		}
		if code != http.StatusOK || json.Unmarshal(body, &s) != nil || s.Session == "" {
			if code == http.StatusUnauthorized {
				denied = true
			} else if code == http.StatusOK {
				return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "CockroachDB girişi başarısız (kullanıcı adı ya da parola)"}
			}
			if !denied {
				return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("CockroachDB girişi başarısız (HTTP %d)", code)}
			}
		}
		session = s.Session
		defer func() {
			if session == "" {
				return
			}
			lctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			if req, err := http.NewRequestWithContext(lctx, http.MethodPost, c.URL+crdbLogoutPath, nil); err == nil {
				req.Header.Set(crdbSession, session)
				if resp, err := client.Do(req); err == nil {
					resp.Body.Close()
				}
			}
		}()
	}
	code, body, err = do(http.MethodGet, crdbNodesPath, session, nil, 32<<20)
	ping = time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	switch code {
	case http.StatusUnauthorized:
		if denied {
			return Result{Up: false, PingMs: ping, Message: "CockroachDB girişi başarısız (kullanıcı adı ya da parola)"}
		}
		return Result{Up: false, PingMs: ping, Message: "CockroachDB düğüm listesi için giriş gerekli (HTTP 401): kullanıcı adı ve parola yazın"}
	case http.StatusForbidden:
		return Result{Up: false, PingMs: ping, Message: "CockroachDB kullanıcısının düğüm listesini okuma yetkisi yok (HTTP 403): VIEWCLUSTERMETADATA ya da admin gerekir"}
	}
	var nodes struct {
		Nodes []crdbNode `json:"nodes"`
	}
	if code != http.StatusOK || json.Unmarshal(body, &nodes) != nil {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt CockroachDB düğüm listesi gibi görünmüyor (HTTP %d)", code)}
	}
	return cockroachVerdict(c, nodes.Nodes, ping)
}

// cockroachVerdict düğüm canlılığını değerlendirir (saf).
func cockroachVerdict(c CockroachConfig, nodes []crdbNode, ping int64) Result {
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].NodeID < nodes[j].NodeID })
	var bad []string
	total, live, drain := 0, 0, 0
	for _, n := range nodes {
		var st string
		switch n.Liveness {
		case crdbDecommissioned:
			continue
		case crdbLive:
			live++
		case crdbDead:
			st = "DEAD"
		case crdbUnavailable:
			st = "UNAVAILABLE"
		case crdbDraining:
			drain++
			if c.CountDrain {
				st = "DRAINING"
			}
		case crdbDecommissioning:
			drain++
			if c.CountDrain {
				st = "DECOMMISSIONING"
			}
		default:
			st = "UNKNOWN"
		}
		total++
		if st != "" {
			s := fmt.Sprintf("n%d %s", n.NodeID, st)
			if a := n.Address.Addr; a != "" {
				s = fmt.Sprintf("n%d (%s) %s", n.NodeID, a, st)
			}
			bad = append(bad, s)
		}
	}
	if total == 0 {
		return Result{Up: false, PingMs: ping, Message: "CockroachDB düğüm listesi boş"}
	}
	if nb := len(bad); nb > c.MaxDead {
		if nb > 10 {
			bad = append(bad[:10], "...")
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("CockroachDB: %d düğüm sağlıksız (sınır %d): %s", nb, c.MaxDead, strings.Join(bad, ", "))}
	}
	if drain > 0 {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("CockroachDB hazır: %d/%d düğüm canlı, %d düğüm boşaltılıyor ya da kapatılmış", live, total, drain)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("CockroachDB hazır: %d/%d düğüm canlı", live, total)}
}
