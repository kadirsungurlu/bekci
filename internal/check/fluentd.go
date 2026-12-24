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

// Fluentd izleyicisi. monitor_agent girdisinin HTTP ucu (varsayılan 24220)
// GET /api/plugins.json okunur. Yalnız çıkış eklentileri (output_plugin true)
// değerlendirilir: şu an yeniden deneme durumundaysa (retry nesnesi dolu) ve
// adım sayısı max_retry'ı aşarsa, buffer_queue_length max_queue'yu (0 =
// kapalı) aşarsa, boş arabellek oranı buffer_available_buffer_space_ratios
// min_free_pct'nin (0 = kapalı) altına düşerse down. plugins süzgeci @id ya da
// @type ile eşleşir; bulunamayan down. İsteğe bağlı Basic kimlik (ters vekil).
// monitor_agent retry nesnesini yalnız include_retry true iken verir (varsayılan
// false, Fluentd 1.20). Yokken sayaçlara bakılır: tüm gönderimler geri alınmışsa
// (rollback_count == write_count) ve kuyruk doluysa down; aksi halde iletiye ipucu
// yazılır. forward çıkışında sağlıklı hedef kalmamışsa her durumda down.

type FluentdConfig struct {
	URL        string `json:"url"`               // ör. http://10.0.0.5:24220
	Plugins    string `json:"plugins,omitempty"` // virgülle ayrılmış @id ya da @type
	MaxRetry   int    `json:"max_retry,omitempty"`
	MaxQueue   int    `json:"max_queue,omitempty"`
	MinFreePct int    `json:"min_free_pct,omitempty"`
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type fluentdChecker struct{}

func init() { Register("fluentd", fluentdChecker{}) }

func (fluentdChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c FluentdConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoAdresi(c.URL, "/api/plugins.json", "/api/plugins", "/api/config.json", "/api/config")
	if c.URL == "" {
		return nil, invalid("Fluentd monitor_agent adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Fluentd adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Fluentd adresinde sorgu ya da kimlik olmamalı")
	}
	if c.MaxRetry < 0 || c.MaxRetry > 100000 || c.MaxQueue < 0 || c.MaxQueue > 1000000 || c.MinFreePct < 0 || c.MinFreePct > 100 {
		return nil, invalid("Fluentd sınırları geçersiz")
	}
	plugins := bsTubes(c.Plugins)
	if len(plugins) > 50 {
		return nil, invalid("En çok 50 eklenti girilebilir")
	}
	for _, p := range plugins {
		if len(p) > 200 {
			return nil, invalid("Eklenti adı çok uzun")
		}
	}
	c.Plugins = strings.Join(plugins, ",")
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	return encode(c), nil
}

func (fluentdChecker) Target(raw json.RawMessage) string {
	var c FluentdConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type fluentdPlugin struct {
	ID         string   `json:"plugin_id"`
	Type       string   `json:"type"`
	Output     bool     `json:"output_plugin"`
	RetryCount *int64   `json:"retry_count"`
	Writes     *int64   `json:"write_count"`
	Rollbacks  *int64   `json:"rollback_count"`
	Healthy    *int64   `json:"healthy_nodes_count"`
	Registered *int64   `json:"registered_nodes_count"`
	QueueLen   *int64   `json:"buffer_queue_length"`
	FreeRatio  *float64 `json:"buffer_available_buffer_space_ratios"`
	Retry      *struct {
		Steps *int64 `json:"steps"`
	} `json:"retry"`
	Config map[string]any `json:"config"`
}

// name eklentinin görünen adı: @id varsa o, yoksa tür.
func (p fluentdPlugin) name() string {
	if id, _ := p.Config["@id"].(string); id != "" {
		return id
	}
	if p.ID != "" && !strings.HasPrefix(p.ID, "object:") {
		return p.ID
	}
	return p.Type
}

func (p fluentdPlugin) matches(f string) bool {
	if id, _ := p.Config["@id"].(string); id == f {
		return true
	}
	return p.ID == f || p.Type == f
}

// fluentdVerdict eklenti listesini değerlendirir (saf).
func fluentdVerdict(c FluentdConfig, plugins []fluentdPlugin) (bool, string) {
	var outs []fluentdPlugin
	var bad []string
	if f := bsTubes(c.Plugins); len(f) > 0 {
		var missing []string
		for _, name := range f {
			found := false
			for _, p := range plugins {
				if p.matches(name) {
					found = true
					if p.Output {
						outs = append(outs, p)
					}
				}
			}
			if !found {
				missing = append(missing, name)
			}
		}
		if len(missing) > 0 {
			bad = append(bad, "bulunamayan eklenti: "+strings.Join(missing, ", "))
		}
	} else {
		for _, p := range plugins {
			if p.Output {
				outs = append(outs, p)
			}
		}
	}
	var queued int64
	var retries int64
	noRetry := false // arabellekli çıkışta retry nesnesi yok
	seen := map[string]bool{}
	for _, p := range outs {
		key := p.ID + "|" + p.Type
		if seen[key] {
			continue
		}
		seen[key] = true
		n := p.name()
		if p.Retry != nil && p.Retry.Steps != nil && *p.Retry.Steps+1 > int64(c.MaxRetry) {
			bad = append(bad, fmt.Sprintf("%s yeniden deniyor (%d başarısız gönderim, en çok %d)", n, *p.Retry.Steps+1, c.MaxRetry))
		}
		if p.Registered != nil && p.Healthy != nil && *p.Registered > 0 && *p.Healthy == 0 {
			bad = append(bad, fmt.Sprintf("%s sağlıklı hedefi yok (0/%d)", n, *p.Registered))
		}
		if p.Retry == nil && p.QueueLen != nil {
			noRetry = true
			if p.Writes != nil && p.Rollbacks != nil && *p.QueueLen > 0 && *p.Rollbacks == *p.Writes && *p.Rollbacks > int64(c.MaxRetry) {
				bad = append(bad, fmt.Sprintf("%s hiç gönderim yapamadı (%d başarısız gönderim, en çok %d)", n, *p.Rollbacks, c.MaxRetry))
			}
		}
		if p.QueueLen != nil {
			queued += *p.QueueLen
			if c.MaxQueue > 0 && *p.QueueLen > int64(c.MaxQueue) {
				bad = append(bad, fmt.Sprintf("%s arabellek kuyruğu %d (en çok %d)", n, *p.QueueLen, c.MaxQueue))
			}
		}
		if p.FreeRatio != nil && c.MinFreePct > 0 && *p.FreeRatio < float64(c.MinFreePct) {
			bad = append(bad, fmt.Sprintf("%s boş arabellek %%%.0f (en az %%%d)", n, *p.FreeRatio, c.MinFreePct))
		}
		if p.RetryCount != nil {
			retries += *p.RetryCount
		}
	}
	if len(bad) > 0 {
		if len(bad) > 5 {
			bad = append(bad[:5], fmt.Sprintf("+%d", len(bad)-5))
		}
		return false, "Fluentd: " + strings.Join(bad, "; ")
	}
	if noRetry {
		return true, fmt.Sprintf("Fluentd: %d çıkış eklentisi, kuyrukta %d parça, toplam yeniden deneme %d (süren yeniden deneme görünmüyor: monitor_agent'a include_retry true ekleyin)", len(seen), queued, retries)
	}
	return true, fmt.Sprintf("Fluentd: %d çıkış eklentisi, kuyrukta %d parça, toplam yeniden deneme %d", len(seen), queued, retries)
}

func (fluentdChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c FluentdConfig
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
	fail := func(msg string) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: msg}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/plugins.json", nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	if c.Username != "" {
		req.SetBasicAuth(c.Username, c.Password)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	switch code := resp.StatusCode; {
	case code == http.StatusNotFound:
		return fail("Yanıt Fluentd monitor_agent gibi görünmüyor (HTTP 404): <source> @type monitor_agent ekleyin (varsayılan 24220)")
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fail(fmt.Sprintf("Fluentd erişimi reddetti (HTTP %d): kimlik bilgilerini denetleyin", code))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Fluentd yanıtı HTTP %d", code))
	}
	var out struct {
		Plugins *[]fluentdPlugin `json:"plugins"`
	}
	if json.Unmarshal(body, &out) != nil || out.Plugins == nil {
		return fail("Fluentd yanıtı okunamadı")
	}
	up, msg := fluentdVerdict(c, *out.Plugins)
	return Result{Up: up, PingMs: time.Since(start).Milliseconds(), Message: msg}
}
