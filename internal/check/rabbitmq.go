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

// RabbitMQ izleyicisi: yönetim eklentisinin HTTP API'si üzerinden
//  1. /api/health/checks/alarms (küme genelinde bellek/disk alarmı yoksa 200),
//  2. /api/overview (sürüm, toplam mesaj),
//  3. isteğe bağlı kuyruk: /api/queues/{vhost}/{ad} mesaj sayısı üst sınırı ve
//     en az tüketici sayısı.
// En küçük yetki "monitoring" etiketli kullanıcıdır.

type RabbitMQConfig struct {
	URL          string `json:"url"` // ör. http://mq.example.com:15672
	Username     string `json:"username"`
	Password     string `json:"password"`
	VHost        string `json:"vhost"`         // kuyruğun sanal sunucusu, varsayılan "/"
	Queue        string `json:"queue"`         // boşsa kuyruk denetlenmez
	MaxMessages  int64  `json:"max_messages"`  // 0 = sınır yok
	MinConsumers int    `json:"min_consumers"` // 0 = denetlenmez
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type rabbitmqChecker struct{}

func init() { Register("rabbitmq", rabbitmqChecker{}) }

func (rabbitmqChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c RabbitMQConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Yönetim adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Yönetim adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Yönetim adresi sorgu, parça ya da kullanıcı bilgisi içermemeli")
	}
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" {
		return nil, invalid("Kullanıcı adı gerekli")
	}
	if c.VHost == "" {
		c.VHost = "/"
	}
	c.Queue = strings.TrimSpace(c.Queue)
	if c.MaxMessages < 0 || c.MinConsumers < 0 {
		return nil, invalid("Mesaj ve tüketici sınırları negatif olamaz")
	}
	if c.Queue == "" {
		c.MaxMessages, c.MinConsumers = 0, 0
	}
	if len(c.Queue) > 255 || len(c.VHost) > 255 {
		return nil, invalid("Kuyruk ve sanal sunucu adı en çok 255 karakter olabilir")
	}
	return encode(c), nil
}

func (rabbitmqChecker) Target(raw json.RawMessage) string {
	var c RabbitMQConfig
	json.Unmarshal(raw, &c)
	host := c.URL
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		host = u.Host
	}
	if c.Queue != "" {
		return host + " / " + c.Queue
	}
	return host
}

func (rabbitmqChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c RabbitMQConfig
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
	get := func(path string, v any) (int, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, err
		}
		req.SetBasicAuth(c.Username, c.Password)
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return 0, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err != nil {
			return resp.StatusCode, err
		}
		if v != nil && len(body) > 0 {
			if json.Unmarshal(body, v) != nil && resp.StatusCode < 300 {
				return resp.StatusCode, errRabbitJSON
			}
		}
		return resp.StatusCode, nil
	}

	start := time.Now()
	var alarm struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
		Alarms []struct {
			Resource string `json:"resource"`
			Node     string `json:"node"`
		} `json:"alarms"`
	}
	code, err := get("/api/health/checks/alarms", &alarm)
	ping := time.Since(start).Milliseconds()
	if err == nil && code == http.StatusUnauthorized && strings.Contains(strings.ToLower(alarm.Reason), "not management user") {
		// Parola doğru ama kullanıcının etiketi yok: RabbitMQ bunu da 401 ile bildirir.
		code = http.StatusForbidden
	}
	if r, bad := rabbitStatus(ctx, code, err); bad {
		return r
	}
	if code == http.StatusServiceUnavailable {
		var res []string
		for _, a := range alarm.Alarms {
			if a.Resource != "" {
				res = append(res, a.Resource+"@"+a.Node)
			}
		}
		if len(res) == 0 && alarm.Reason != "" {
			res = append(res, alarm.Reason)
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("RabbitMQ alarmı etkin: %s", strings.Join(res, ", "))}
	}
	if code != http.StatusOK {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Beklenmeyen HTTP yanıtı: %d", code)}
	}
	if alarm.Status != "ok" {
		return Result{Up: false, PingMs: ping, Message: "RabbitMQ beklenmeyen yanıt: alarm denetimi {\"status\":\"ok\"} döndürmedi"}
	}

	var ov struct {
		Version     string `json:"rabbitmq_version"`
		QueueTotals struct {
			Messages int64 `json:"messages"`
		} `json:"queue_totals"`
	}
	code, err = get("/api/overview", &ov)
	if r, bad := rabbitStatus(ctx, code, err); bad {
		return r
	}
	if code != http.StatusOK {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Beklenmeyen HTTP yanıtı: %d", code)}
	}
	ver := ov.Version
	if ver == "" {
		return Result{Up: false, PingMs: ping, Message: "RabbitMQ beklenmeyen yanıt: /api/overview sürüm (rabbitmq_version) vermedi"}
	}
	if c.Queue == "" {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("RabbitMQ %s, alarm yok, toplam %d mesaj", ver, ov.QueueTotals.Messages)}
	}

	var q struct {
		Name      string `json:"name"`
		Messages  int64  `json:"messages"`
		Consumers int    `json:"consumers"`
		State     string `json:"state"`
	}
	code, err = get("/api/queues/"+url.PathEscape(c.VHost)+"/"+url.PathEscape(c.Queue), &q)
	if r, bad := rabbitStatus(ctx, code, err); bad {
		return r
	}
	if code == http.StatusNotFound {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Kuyruk bulunamadı: %s", c.Queue)}
	}
	if code != http.StatusOK {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Beklenmeyen HTTP yanıtı: %d", code)}
	}
	if q.Name == "" {
		return Result{Up: false, PingMs: ping, Message: "RabbitMQ beklenmeyen yanıt: kuyruk bilgisi (name) yok"}
	}
	if q.State != "" && q.State != "running" {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Kuyruk durumu: %s", q.State)}
	}
	if c.MaxMessages > 0 && q.Messages > c.MaxMessages {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Kuyrukta %d mesaj, sınır %d (%d tüketici)", q.Messages, c.MaxMessages, q.Consumers)}
	}
	if c.MinConsumers > 0 && q.Consumers < c.MinConsumers {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Kuyrukta %d tüketici, en az %d gerekli (%d mesaj)", q.Consumers, c.MinConsumers, q.Messages)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Kuyrukta %d mesaj, %d tüketici", q.Messages, q.Consumers)}
}

var errRabbitJSON = fmt.Errorf("json")

// rabbitStatus ağ hatası ve kimlik/yetki yanıtlarını ortak iletiye çevirir.
func rabbitStatus(ctx context.Context, code int, err error) (Result, bool) {
	switch {
	case err == errRabbitJSON:
		return down("Yanıt RabbitMQ yönetim API'si gibi görünmüyor"), true
	case err != nil:
		return down(describeErr(ctx, err)), true
	case code == http.StatusUnauthorized:
		return down("Kimlik doğrulama başarısız (kullanıcı adı ya da parola)"), true
	case code == http.StatusForbidden:
		return down("Kullanıcının yetkisi yok (en az monitoring etiketi gerekli)"), true
	case code >= 300 && code < 400:
		return down(fmt.Sprintf("Beklenmeyen HTTP yanıtı: %d", code)), true
	}
	return Result{}, false
}
