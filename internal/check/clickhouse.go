package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// ClickHouse izleyicisi: HTTP arayüzüne (genelde 8123) bakar. GET /ping
// "Ok." değilse down. İsteğe bağlı replika denetimi system.replicas'tan tek
// sorgu okur: salt okunur ya da ZooKeeper/Keeper oturumu düşmüş replika varsa
// down; max_replica_delay_sec doluysa en geri tablonun absolute_delay'i
// sınırı aşınca down. Sorgu yalnız replika denetimi açıkken çalışır, böylece
// kimliksiz /ping yeterli olan kurulumlar kullanıcı istemez.

type ClickHouseConfig struct {
	URL          string `json:"url"` // ör. http://ch.example.com:8123
	Username     string `json:"username,omitempty"`
	Password     string `json:"password,omitempty"`
	ReplicaCheck bool   `json:"replica_check,omitempty"`
	MaxDelaySec  int    `json:"max_replica_delay_sec,omitempty"` // 0 = denetlenmez
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type clickhouseChecker struct{}

func init() { Register("clickhouse", clickhouseChecker{}) }

func (clickhouseChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ClickHouseConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("ClickHouse HTTP adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("ClickHouse HTTP adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
		return nil, invalid("ClickHouse HTTP adresi yalnız şema, ad ve bağlantı noktası olmalı")
	}
	c.URL = u.Scheme + "://" + u.Host
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 128 {
		return nil, invalid("Kullanıcı adı en çok 128 karakter olabilir")
	}
	if c.MaxDelaySec < 0 || c.MaxDelaySec > 86400 {
		return nil, invalid("Replika gecikme sınırı 0-86400 saniye arasında olmalı")
	}
	if c.MaxDelaySec > 0 {
		c.ReplicaCheck = true
	}
	return encode(c), nil
}

func (clickhouseChecker) Target(raw json.RawMessage) string {
	var c ClickHouseConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// chReplicas system.replicas özeti.
type chReplicas struct {
	Version  string
	Count    int
	Bad      int    // is_readonly ya da is_session_expired
	BadTable string // ilk sorunlu tablo
	MaxDelay int64
	MaxTable string // en geri tablo
}

const chReplicaSQL = "SELECT version(), count(), countIf(is_readonly OR is_session_expired), " +
	"anyIf(concat(database, '.', table), is_readonly OR is_session_expired), max(absolute_delay), " +
	"argMax(concat(database, '.', table), absolute_delay) FROM system.replicas FORMAT TSV"

func (clickhouseChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ClickHouseConfig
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
	do := func(method, path string, body io.Reader) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, method, c.URL+path, body)
		if err != nil {
			return 0, nil, err
		}
		if c.Username != "" {
			req.Header.Set("X-ClickHouse-User", c.Username)
			req.Header.Set("X-ClickHouse-Key", c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return resp.StatusCode, b, err
	}
	start := time.Now()
	code, body, err := do(http.MethodGet, "/ping", nil)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if code != http.StatusOK || strings.TrimSpace(string(body)) != "Ok." {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt ClickHouse /ping gibi görünmüyor (HTTP %d)", code)}
	}
	if !c.ReplicaCheck {
		return Result{Up: true, PingMs: ping, Message: "ClickHouse yanıt veriyor"}
	}
	code, body, err = do(http.MethodPost, "/", strings.NewReader(chReplicaSQL))
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if code != http.StatusOK {
		return Result{Up: false, PingMs: ping, Message: chQueryErr(code, body)}
	}
	r, ok := parseCHReplicas(body)
	if !ok {
		return Result{Up: false, PingMs: ping, Message: "ClickHouse replika sorgusu yanıtı okunamadı"}
	}
	return chVerdict(c, r, ping)
}

// chQueryErr ClickHouse hata gövdesinden ileti üretir ("Code: 516. DB::Exception: ...").
func chQueryErr(code int, body []byte) string {
	text := strings.TrimSpace(string(body))
	switch {
	case strings.HasPrefix(text, "Code: 516."), strings.HasPrefix(text, "Code: 192."), strings.HasPrefix(text, "Code: 194."):
		return "ClickHouse kimlik doğrulaması başarısız: kullanıcı adı ya da parola yanlış"
	case strings.HasPrefix(text, "Code: 497."):
		return "ClickHouse kullanıcısının system.replicas okuma izni yok (GRANT SELECT ON system.replicas)"
	}
	if text == "" {
		return fmt.Sprintf("ClickHouse sorgusu başarısız (HTTP %d)", code)
	}
	return fmt.Sprintf("ClickHouse sorgusu başarısız (HTTP %d): %s", code, truncate(text, 200))
}

func parseCHReplicas(body []byte) (chReplicas, bool) {
	f := strings.Split(strings.TrimRight(string(body), "\n"), "\t")
	if len(f) != 6 {
		return chReplicas{}, false
	}
	var r chReplicas
	var err1, err2, err3 error
	r.Version = f[0]
	r.Count, err1 = strconv.Atoi(f[1])
	r.Bad, err2 = strconv.Atoi(f[2])
	r.BadTable = f[3]
	r.MaxDelay, err3 = strconv.ParseInt(f[4], 10, 64)
	r.MaxTable = f[5]
	return r, err1 == nil && err2 == nil && err3 == nil
}

// chVerdict replika özetini yapılandırmaya göre değerlendirir (saf).
func chVerdict(c ClickHouseConfig, r chReplicas, ping int64) Result {
	if r.Count == 0 {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("ClickHouse %s: replikalı tablo yok", r.Version)}
	}
	if r.Bad > 0 {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("ClickHouse %s: %d replika salt okunur ya da Keeper oturumu düşmüş (ilk: %s)", r.Version, r.Bad, r.BadTable)}
	}
	if c.MaxDelaySec > 0 && r.MaxDelay > int64(c.MaxDelaySec) {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("ClickHouse %s: replika gecikmesi %d sn (%s, sınır %d sn)", r.Version, r.MaxDelay, r.MaxTable, c.MaxDelaySec)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("ClickHouse %s sağlıklı; %d replika, en çok %d sn gecikme", r.Version, r.Count, r.MaxDelay)}
}
