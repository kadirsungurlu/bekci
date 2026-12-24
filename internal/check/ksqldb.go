package check

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// ksqlDB izleyicisi. GET /healthcheck (varsayılan 8088): isHealthy false ya da
// HTTP 503 ise down, sağlıksız alt bileşenler (metastore, kafka, commandRunner)
// iletide. check_queries açıksa POST /ksql "SHOW QUERIES;" ile kalıcı sorgular
// okunur; ERROR ya da UNRESPONSIVE durumdaki sorgu sayısı max_failed_queries
// (0) sınırını aşarsa down. İsteğe bağlı Basic kimlik.

type KsqlDBConfig struct {
	URL              string `json:"url"` // ör. http://10.0.0.5:8088
	CheckQueries     bool   `json:"check_queries,omitempty"`
	MaxFailedQueries int    `json:"max_failed_queries"`
	Username         string `json:"username,omitempty"`
	Password         string `json:"password,omitempty"`
	IgnoreTLS        bool   `json:"ignore_tls"`
}

type ksqldbChecker struct{}

func init() { Register("ksqldb", ksqldbChecker{}) }

func (ksqldbChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c KsqlDBConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("ksqlDB adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("ksqlDB adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if c.MaxFailedQueries < 0 || c.MaxFailedQueries > 100000 {
		return nil, invalid("En çok hatalı sorgu 0-100000 arasında olmalı")
	}
	if !c.CheckQueries {
		c.MaxFailedQueries = 0
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("ksqlDB kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	if len(c.Password) > 4096 {
		return nil, invalid("ksqlDB parolası çok uzun")
	}
	return encode(c), nil
}

func (ksqldbChecker) Target(raw json.RawMessage) string {
	var c KsqlDBConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type ksqlHealth struct {
	IsHealthy *bool `json:"isHealthy"`
	Details   map[string]struct {
		IsHealthy *bool `json:"isHealthy"`
	} `json:"details"`
}

type ksqlQuery struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

// ksqlHealthVerdict sağlık yanıtını değerlendirir (saf); ok false ise sonuç döner.
func ksqlHealthVerdict(h ksqlHealth, status int, ping int64) (Result, bool) {
	var bad []string
	for name, d := range h.Details {
		if d.IsHealthy != nil && !*d.IsHealthy {
			bad = append(bad, name)
		}
	}
	sort.Strings(bad)
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "ksqlDB sağlıksız: " + strings.Join(bad, ", ")}, false
	}
	if (h.IsHealthy != nil && !*h.IsHealthy) || status == http.StatusServiceUnavailable {
		return Result{Up: false, PingMs: ping, Message: "ksqlDB sağlıksız bildirdi"}, false
	}
	return Result{}, true
}

// ksqlQueriesVerdict kalıcı sorguları değerlendirir (saf).
func ksqlQueriesVerdict(c KsqlDBConfig, qs []ksqlQuery, ping int64) Result {
	var failed []string
	for _, q := range qs {
		switch strings.ToUpper(q.State) {
		case "ERROR", "UNRESPONSIVE":
			failed = append(failed, q.ID+": "+strings.ToUpper(q.State))
		}
	}
	if len(failed) > c.MaxFailedQueries {
		show := failed
		if len(show) > 3 {
			show = append(show[:3:3], "…")
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("ksqlDB hatalı sorgu %d > %d: ", len(failed), c.MaxFailedQueries) + truncate(strings.Join(show, "; "), 400)}
	}
	if len(failed) > 0 {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("ksqlDB sağlıklı: %d sorgu, %d hatalı (sınır içinde)", len(qs), len(failed))}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("ksqlDB sağlıklı: %d sorgu çalışıyor", len(qs))}
}

func (ksqldbChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c KsqlDBConfig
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
	do := func(method, path string, body []byte) (int, []byte, error) {
		var rd io.Reader
		if body != nil {
			rd = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.URL+path, rd)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/vnd.ksql.v1+json, application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/vnd.ksql.v1+json")
		}
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return resp.StatusCode, b, err
	}
	fail := func(err error) Result {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	code, body, err := do(http.MethodGet, "/healthcheck", nil)
	if err != nil {
		// Kafka kapalıyken /healthcheck aracıyı yoklarken 10 sn'den uzun
		// takılır (ksqlDB 0.29 ile görüldü, SAĞLAM-39).
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "ksqlDB sağlık ucu zaman aşımına uğradı: sunucu Kafka kümesine ulaşamıyor olabilir"}
		}
		return fail(err)
	}
	ping := time.Since(start).Milliseconds()
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("ksqlDB kimlik reddedildi (HTTP %d)", code)}
	case code == http.StatusNotFound:
		return Result{Up: false, PingMs: ping, Message: "ksqlDB sağlık ucu bulunamadı (HTTP 404): adres ksqlDB sunucusu olmalı"}
	case code >= 300 && code < 400:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("ksqlDB yönlendirdi (HTTP %d): adresi denetleyin", code)}
	case code != http.StatusOK && code != http.StatusServiceUnavailable:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("ksqlDB yanıtı HTTP %d", code)}
	}
	var h ksqlHealth
	if err := json.Unmarshal(body, &h); err != nil || h.IsHealthy == nil {
		if code == http.StatusServiceUnavailable {
			return Result{Up: false, PingMs: ping, Message: "ksqlDB sağlıksız bildirdi"}
		}
		return Result{Up: false, PingMs: ping, Message: "ksqlDB yanıtı okunamadı"}
	}
	if r, ok := ksqlHealthVerdict(h, code, ping); !ok {
		return r
	}
	if !c.CheckQueries {
		return Result{Up: true, PingMs: ping, Message: "ksqlDB sağlıklı"}
	}
	code, body, err = do(http.MethodPost, "/ksql", []byte(`{"ksql":"SHOW QUERIES;","streamsProperties":{}}`))
	if err != nil {
		return fail(err)
	}
	ping = time.Since(start).Milliseconds()
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("ksqlDB sorgu listesi yetkisi yok (HTTP %d)", code)}
	}
	if code != http.StatusOK {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("ksqlDB sorgu listesi HTTP %d", code)}
	}
	var out []struct {
		Queries *[]ksqlQuery `json:"queries"`
	}
	if err := json.Unmarshal(body, &out); err != nil || len(out) == 0 || out[0].Queries == nil {
		return Result{Up: false, PingMs: ping, Message: "ksqlDB sorgu listesi okunamadı"}
	}
	return ksqlQueriesVerdict(c, *out[0].Queries, ping)
}
