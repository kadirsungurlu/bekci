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

// Trino / Presto koordinatör izleyicisi. Kimliksiz /v1/info ucu okunur:
// starting true (açılış sürüyor) ya da state ACTIVE değilse (SHUTTING_DOWN,
// DRAINING, DRAINED, INACTIVE) çalışmıyor sayılır; coordinator false ise
// adres bir işçidir. min_workers verilirse istemci protokolüyle
// (/v1/statement) system.runtime.nodes sorgulanır: etkin işçi (coordinator
// olmayan, state active) sayısı sınırın altındaysa çalışmıyor sayılır.
// Trino 4xx sürümlerinde /v1/cluster kaldırıldı, arayüz API'si oturum ister;
// SQL yolu Presto'da da aynıdır.

const (
	trinoInfoPath      = "/v1/info"
	trinoStatementPath = "/v1/statement"
	trinoNodesSQL      = "SELECT node_id, coordinator, state FROM system.runtime.nodes"
)

type TrinoConfig struct {
	URL        string `json:"url"` // ör. http://10.0.0.5:8080
	MinWorkers int    `json:"min_workers,omitempty"`
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type trinoChecker struct{}

func init() { Register("trino", trinoChecker{}) }

func (trinoChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c TrinoConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Trino koordinatör adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Trino koordinatör adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Trino koordinatör adresinde sorgu ya da kimlik olmamalı")
	}
	if c.MinWorkers < 0 || c.MinWorkers > 100000 {
		return nil, invalid("İşçi sınırı 0-100000 arasında olmalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	return encode(c), nil
}

func (trinoChecker) Target(raw json.RawMessage) string {
	var c TrinoConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type trinoInfo struct {
	State       string `json:"state"`
	Coordinator *bool  `json:"coordinator"`
	Starting    bool   `json:"starting"`
	Environment string `json:"environment"`
	NodeVersion struct {
		Version string `json:"version"`
	} `json:"nodeVersion"`
}

type trinoNode struct {
	ID          string
	Coordinator bool
	State       string
}

type trinoStmt struct {
	NextURI string  `json:"nextUri"`
	Data    [][]any `json:"data"`
	Stats   struct {
		State string `json:"state"`
	} `json:"stats"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (trinoChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c TrinoConfig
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
	user := c.Username
	if user == "" {
		user = "bekci"
	}
	start := time.Now()
	do := func(method, full string, body string) (int, []byte, *Result) {
		var rd io.Reader
		if body != "" {
			rd = strings.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, full, rd)
		if err != nil {
			r := down(err.Error())
			return 0, nil, &r
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("X-Trino-User", user)
		req.Header.Set("X-Presto-User", user)
		if c.Username != "" && c.Password != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = time.Since(start).Milliseconds()
			return 0, nil, &r
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			return 0, nil, &Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: describeErr(ctx, err)}
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return 0, nil, &Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("Trino yetki reddi (HTTP %d): kullanıcı adı ve parolayı denetleyin (parola girişi yalnız HTTPS ile çalışır)", resp.StatusCode)}
		}
		return resp.StatusCode, b, nil
	}
	code, body, r := do(http.MethodGet, c.URL+trinoInfoPath, "")
	if r != nil {
		return *r
	}
	var info trinoInfo
	if code != http.StatusOK || json.Unmarshal(body, &info) != nil || info.Coordinator == nil {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("Yanıt Trino /v1/info ucu gibi görünmüyor (HTTP %d)", code)}
	}
	var nodes []trinoNode
	if c.MinWorkers > 0 && *info.Coordinator && !info.Starting && (info.State == "" || strings.EqualFold(info.State, "ACTIVE")) {
		var rows [][]any
		code, body, r = do(http.MethodPost, c.URL+trinoStatementPath, trinoNodesSQL)
		for i := 0; ; i++ {
			if r != nil {
				return *r
			}
			var st trinoStmt
			if code != http.StatusOK || json.Unmarshal(body, &st) != nil {
				return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("Trino düğüm sorgusu yanıtı okunamadı (HTTP %d)", code)}
			}
			if st.Error != nil {
				return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "Trino düğüm sorgusu başarısız: " + st.Error.Message}
			}
			rows = append(rows, st.Data...)
			if st.NextURI == "" {
				break
			}
			if i >= 100 {
				return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "Trino düğüm sorgusu bitmedi"}
			}
			next, err := url.Parse(st.NextURI)
			if err != nil {
				return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "Trino düğüm sorgusu yanıtı okunamadı (HTTP 200)"}
			}
			// nextUri sunucunun bildirdiği adrestir; SSRF'e karşı yalnız yolu
			// alınır, istek her zaman yapılandırılan adrese gider.
			if !strings.HasPrefix(next.Path, trinoStatementPath+"/") {
				return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "Trino düğüm sorgusu yanıtı okunamadı (HTTP 200)"}
			}
			full := c.URL + next.EscapedPath()
			if next.RawQuery != "" {
				full += "?" + next.RawQuery
			}
			if i > 0 {
				select {
				case <-ctx.Done():
				case <-time.After(100 * time.Millisecond):
				}
			}
			code, body, r = do(http.MethodGet, full, "")
		}
		for _, row := range rows {
			if len(row) < 3 {
				continue
			}
			n := trinoNode{}
			n.ID, _ = row[0].(string)
			n.Coordinator, _ = row[1].(bool)
			n.State, _ = row[2].(string)
			nodes = append(nodes, n)
		}
	}
	return trinoVerdict(c, info, nodes, time.Since(start).Milliseconds())
}

// trinoVerdict koordinatör ve düğüm durumunu değerlendirir (saf).
func trinoVerdict(c TrinoConfig, info trinoInfo, nodes []trinoNode, ping int64) Result {
	ver := info.NodeVersion.Version
	if info.Coordinator != nil && !*info.Coordinator {
		return Result{Up: false, PingMs: ping, Message: "Adres bir Trino işçisi: koordinatörün adresini girin"}
	}
	if info.Starting {
		return Result{Up: false, PingMs: ping, Message: "Trino koordinatörü başlatılıyor"}
	}
	if info.State != "" && !strings.EqualFold(info.State, "ACTIVE") {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Trino koordinatör durumu %s", info.State)}
	}
	if c.MinWorkers > 0 {
		active := 0
		var inactive []string
		for _, n := range nodes {
			if n.Coordinator {
				continue
			}
			if strings.EqualFold(n.State, "active") {
				active++
			} else if len(inactive) < 5 {
				inactive = append(inactive, n.ID+" ("+n.State+")")
			}
		}
		if active < c.MinWorkers {
			msg := fmt.Sprintf("Trino sağlıksız: %d etkin işçi (en az %d)", active, c.MinWorkers)
			if len(inactive) > 0 {
				msg += ": " + strings.Join(inactive, ", ")
			}
			return Result{Up: false, PingMs: ping, Message: msg}
		}
		msg := fmt.Sprintf("Trino sağlıklı: %d etkin işçi", active)
		if len(inactive) > 0 {
			msg += ", etkin olmayan: " + strings.Join(inactive, ", ")
		}
		if ver != "" {
			msg += ", sürüm " + ver
		}
		return Result{Up: true, PingMs: ping, Message: msg}
	}
	msg := "Trino koordinatörü etkin"
	if ver != "" {
		msg += ", sürüm " + ver
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
