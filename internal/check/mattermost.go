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

// Mattermost izleyicisi. GET /api/v4/system/ping?get_server_status=true
// (use_rest_semantics=true ile sağlıksızda HTTP 500 döner): status OK değilse
// down; database_status OK değilse down; filestore_status OK değilse down
// (ignore_filestore ile kapatılır). Sunucu ayrıntı vermezse (eski sürüm ya da
// yetki) yalnız status değerlendirilir ve iletide söylenir.
// Kimlik: isteğe bağlı kişisel erişim belirteci (Bearer).

type MattermostConfig struct {
	URL             string `json:"url"` // ör. https://chat.example.com
	Token           string `json:"token,omitempty"`
	IgnoreFilestore bool   `json:"ignore_filestore,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type mattermostChecker struct{}

func init() { Register("mattermost", mattermostChecker{}) }

func (mattermostChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c MattermostConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.Token = strings.TrimSpace(c.Token)
	if c.URL == "" {
		return nil, invalid("Mattermost adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Mattermost adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Mattermost adresinde sorgu ya da kimlik olmamalı")
	}
	return encode(c), nil
}

func (mattermostChecker) Target(raw json.RawMessage) string {
	var c MattermostConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type mattermostPing struct {
	Status          string `json:"status"`
	DatabaseStatus  string `json:"database_status"`
	FilestoreStatus string `json:"filestore_status"`
}

// mattermostVerdict ping yanıtından sonucu üretir (saf).
func mattermostVerdict(c MattermostConfig, p mattermostPing, ping int64) Result {
	var bad []string
	if p.DatabaseStatus != "" && !strings.EqualFold(p.DatabaseStatus, "OK") {
		bad = append(bad, fmt.Sprintf("veritabanı %s", p.DatabaseStatus))
	}
	if !c.IgnoreFilestore && p.FilestoreStatus != "" && !strings.EqualFold(p.FilestoreStatus, "OK") {
		bad = append(bad, fmt.Sprintf("dosya deposu %s", p.FilestoreStatus))
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Mattermost sağlıksız: " + strings.Join(bad, ", ")}
	}
	if !strings.EqualFold(p.Status, "OK") {
		st := p.Status
		if st == "" {
			st = "?"
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Mattermost durumu %s", st)}
	}
	if p.DatabaseStatus == "" {
		return Result{Up: true, PingMs: ping, Message: "Mattermost çalışıyor (veritabanı ve dosya deposu durumu bildirilmedi)"}
	}
	if c.IgnoreFilestore && p.FilestoreStatus != "" && !strings.EqualFold(p.FilestoreStatus, "OK") {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Mattermost çalışıyor (dosya deposu %s, yok sayıldı)", p.FilestoreStatus)}
	}
	return Result{Up: true, PingMs: ping, Message: "Mattermost çalışıyor: veritabanı ve dosya deposu OK"}
}

func (mattermostChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c MattermostConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/v4/system/ping?get_server_status=true&use_rest_semantics=true", nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := client.Do(req)
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}
	}
	switch code := resp.StatusCode; {
	case code == http.StatusNotFound:
		return Result{Up: false, PingMs: ping, Message: "Yanıt Mattermost gibi görünmüyor (HTTP 404): adres Mattermost kök adresi olmalı (varsayılan 8065)"}
	case code == http.StatusUnauthorized:
		return Result{Up: false, PingMs: ping, Message: "Mattermost belirteci reddedildi (HTTP 401)"}
	case code == http.StatusForbidden:
		return Result{Up: false, PingMs: ping, Message: "Mattermost erişimi reddetti (HTTP 403)"}
	case code >= 300 && code < 400:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Mattermost yönlendirdi (HTTP %d): adres yanlış olabilir", code)}
	case code != http.StatusOK && code != http.StatusInternalServerError:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Mattermost yanıtı HTTP %d", code)}
	}
	var p mattermostPing
	if err := json.Unmarshal(body, &p); err != nil || (p.Status == "" && p.DatabaseStatus == "") {
		if resp.StatusCode == http.StatusInternalServerError {
			return Result{Up: false, PingMs: ping, Message: "Mattermost yanıtı HTTP 500"}
		}
		return Result{Up: false, PingMs: ping, Message: "Mattermost yanıtı okunamadı"}
	}
	return mattermostVerdict(c, p, ping)
}
