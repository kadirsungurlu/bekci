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

// Apache Airflow izleyicisi: kimliksiz sağlık ucu okunur (Airflow 3
// /api/v2/monitor/health, 404 ise Airflow 2 /health). Bileşenler
// metadatabase, scheduler, triggerer, dag_processor; durumu "healthy"
// olmayan bileşen çalışmıyor sayılır. Durumu boş (null) bileşen kurulu
// değildir, atlanır; ama bileşen süzgecinde adı geçiyorsa çalışmıyor sayılır.
// İsteğe bağlı max_heartbeat_sec: son kalp atışı bundan eskiyse çalışmıyor
// (0 = yalnız Airflow'un kendi kararı, scheduler_health_check_threshold).

// Airflow 3 sağlık ucu (Airflow 2: /health).
const airflowHealthV3 = "/api/v2/monitor/health"

var airflowComponents = []string{"metadatabase", "scheduler", "triggerer", "dag_processor"}

type AirflowConfig struct {
	URL             string `json:"url"`                  // ör. https://airflow.example.com
	Components      string `json:"components,omitempty"` // virgülle ayrılmış bileşen adları
	MaxHeartbeatSec int    `json:"max_heartbeat_sec,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type airflowChecker struct{}

func init() { Register("airflow", airflowChecker{}) }

func (airflowChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c AirflowConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Tarayıcıdan kopyalanan pano adresi (/dags/<id>/runs, /home, /api/v2/...) köke iner.
	c.URL = panoAdresi(panoKoku(c.URL, "dags", "home", "assets", "browse", "admin", "connections", "variables", "api"), "/health")
	if c.URL == "" {
		return nil, invalid("Airflow adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Airflow adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Airflow adresinde sorgu ya da kimlik olmamalı")
	}
	list := caddyList(strings.ToLower(c.Components))
	for _, n := range list {
		ok := false
		for _, k := range airflowComponents {
			ok = ok || n == k
		}
		if !ok {
			return nil, invalid("Bilinmeyen Airflow bileşeni: %s", n)
		}
	}
	c.Components = strings.Join(list, ",")
	if c.MaxHeartbeatSec < 0 || c.MaxHeartbeatSec > 86400 {
		return nil, invalid("Kalp atışı sınırı 0-86400 saniye arasında olmalı")
	}
	return encode(c), nil
}

func (airflowChecker) Target(raw json.RawMessage) string {
	var c AirflowConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (airflowChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c AirflowConfig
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
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return resp.StatusCode, body, err
	}
	start := time.Now()
	code, body, err := get(airflowHealthV3)
	if err == nil && code == http.StatusNotFound {
		code, body, err = get("/health")
	}
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	var set map[string]json.RawMessage
	if code != http.StatusOK || json.Unmarshal(body, &set) != nil || set["metadatabase"] == nil {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Airflow sağlık ucu gibi görünmüyor (HTTP %d)", code)}
	}
	return airflowVerdict(c, set, time.Now(), ping)
}

// airflowVerdict bileşen durumlarını ve kalp atışı yaşını değerlendirir (saf).
func airflowVerdict(c AirflowConfig, set map[string]json.RawMessage, now time.Time, ping int64) Result {
	filter := caddyList(c.Components)
	inFilter := func(n string) bool {
		for _, f := range filter {
			if f == n {
				return true
			}
		}
		return false
	}
	var healthy, bad []string
	oldest, oldestName := -1, ""
	for _, name := range airflowComponents {
		if len(filter) > 0 && !inFilter(name) {
			continue
		}
		var comp map[string]any
		json.Unmarshal(set[name], &comp)
		status, _ := comp["status"].(string)
		if status == "" {
			if len(filter) > 0 {
				bad = append(bad, fmt.Sprintf("%s (kurulu değil)", name))
			}
			continue
		}
		if status != "healthy" {
			bad = append(bad, name+" ("+status+")")
			continue
		}
		age := -1
		if hb, _ := comp["latest_"+name+"_heartbeat"].(string); hb != "" {
			if t, err := time.Parse(time.RFC3339Nano, hb); err == nil {
				age = max(0, int(now.Sub(t)/time.Second))
			}
		}
		if c.MaxHeartbeatSec > 0 && name != "metadatabase" && (age < 0 || age > c.MaxHeartbeatSec) {
			if age < 0 {
				bad = append(bad, fmt.Sprintf("%s (kalp atışı yok)", name))
			} else {
				bad = append(bad, fmt.Sprintf("%s (son kalp atışı %d sn önce, sınır %d)", name, age, c.MaxHeartbeatSec))
			}
			continue
		}
		healthy = append(healthy, name)
		if age > oldest {
			oldest, oldestName = age, name
		}
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Airflow sağlıksız: " + strings.Join(bad, ", ")}
	}
	msg := "Airflow sağlıklı: " + strings.Join(healthy, ", ")
	if oldest >= 0 {
		msg = fmt.Sprintf("%s; en eski kalp atışı %s %d sn önce", msg, oldestName, oldest)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
