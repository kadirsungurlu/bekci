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

// Kafka Connect izleyicisi: REST API'den (genelde :8083) GET / ile sürüm
// okunur, sonra GET /connectors?expand=status ile tüm bağlayıcıların
// durumu tek istekte alınır (2.3 öncesi dizi döner: bağlayıcı başına
// /connectors/<ad>/status). Bağlayıcı süzgeci verilirse yalnız onlar
// /connectors/<ad>/status ile okunur, bulunamayan bağlayıcı çalışmıyor
// sayılır. FAILED bağlayıcı ve görev sayısı max_failed sınırını aşarsa
// çalışmıyor. UNASSIGNED (hiçbir işçide çalışmayan) bağlayıcı ve görev de
// başarısız sayılır: Kafka dönüşünden sonra dakikalarca atanmamış kalan
// bağlayıcı izleyiciyi yeşil tutuyordu (SAĞLAM-39). PAUSED/STOPPED bilerek
// durdurulmuştur, sayılmaz, iletide gösterilir.
// Basic kimlik isteğe bağlı (parola sır). 3.9+ işçide GET /health de
// yoklanır: Kafka'ya ulaşamayan işçi bağlayıcıları RUNNING gösterse de down.

type KafkaConnectConfig struct {
	URL        string `json:"url"`                  // ör. http://connect.example.com:8083
	Connectors string `json:"connectors,omitempty"` // virgülle ayrılmış bağlayıcı adları
	MaxFailed  int    `json:"max_failed"`
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type kafkaConnectChecker struct{}

func init() { Register("kafka_connect", kafkaConnectChecker{}) }

const kcMaxConnectors = 500

func (kafkaConnectChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c KafkaConnectConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Kafka Connect adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Kafka Connect adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Kafka Connect adresinde sorgu ya da kimlik olmamalı")
	}
	list := caddyList(c.Connectors)
	if len(list) > 50 {
		return nil, invalid("En çok 50 bağlayıcı adı girilebilir")
	}
	for _, n := range list {
		if len(n) > 255 || strings.ContainsAny(n, "\t\r\n\"/?#") {
			return nil, invalid("Bağlayıcı adı geçersiz")
		}
	}
	c.Connectors = strings.Join(list, ",")
	if c.MaxFailed < 0 || c.MaxFailed > 10000 {
		return nil, invalid("Başarısız sınırı 0-10000 arasında olmalı")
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

func (kafkaConnectChecker) Target(raw json.RawMessage) string {
	var c KafkaConnectConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type kcState struct {
	State string `json:"state"`
	Trace string `json:"trace"`
}

type kcStatus struct {
	Name      string   `json:"name"`
	Connector *kcState `json:"connector"`
	Tasks     []struct {
		ID int `json:"id"`
		kcState
	} `json:"tasks"`
}

func (kafkaConnectChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c KafkaConnectConfig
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
	get := func(path string, limit int64) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, body, err
	}
	start := time.Now()
	code, body, err := get("/", 64<<10)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Kafka Connect yetki reddi (HTTP %d): kullanıcı adı ve parolayı denetleyin", code)}
	}
	var root struct {
		Version   *string `json:"version"`
		ClusterID string  `json:"kafka_cluster_id"`
	}
	if code != http.StatusOK || json.Unmarshal(body, &root) != nil || root.Version == nil {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Kafka Connect REST API'si gibi görünmüyor (HTTP %d)", code)}
	}
	// Kafka 3.9+ (KIP-1017) GET /health: aracı kümeye ulaşamayan işçi REST'te
	// bağlayıcıları RUNNING göstermeyi sürdürür (gerçek Kafka 4.1.1 ile
	// görüldü, SAĞLAM-39); sağlık ucu 500 "unhealthy" döner. 404 = eski sürüm.
	if code, body, err := get("/health", 64<<10); err != nil {
		if ctx.Err() != nil {
			return Result{Up: false, PingMs: ping, Message: "Kafka Connect sağlık ucu yanıt vermedi: işçi Kafka kümesine ulaşamıyor olabilir"}
		}
		return down(describeErr(ctx, err))
	} else if code != http.StatusOK && code != http.StatusNotFound {
		var h struct {
			Status  string `json:"status"`
			Message string `json:"message"`
		}
		json.Unmarshal(body, &h)
		if h.Message != "" {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Kafka Connect işçisi sağlıksız (HTTP %d): %s", code, kcTrace(h.Message))}
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Kafka Connect işçisi sağlıksız (HTTP %d)", code)}
	}
	statusOf := func(n string) (*kcStatus, Result, bool) {
		code, body, err := get("/connectors/"+url.PathEscape(n)+"/status", 4<<20)
		if err != nil {
			return nil, down(describeErr(ctx, err)), false
		}
		if code == http.StatusNotFound {
			return nil, Result{}, true
		}
		var s kcStatus
		if code != http.StatusOK || json.Unmarshal(body, &s) != nil || s.Connector == nil {
			return nil, Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Kafka Connect durum ucu gibi görünmüyor (%s, HTTP %d)", n, code)}, false
		}
		return &s, Result{}, true
	}
	names := caddyList(c.Connectors)
	all := map[string]*kcStatus{}
	if len(names) > 0 {
		for _, n := range names {
			s, r, ok := statusOf(n)
			if !ok {
				return r
			}
			all[n] = s
		}
	} else {
		code, body, err := get("/connectors?expand=status", 16<<20)
		if err != nil {
			return down(describeErr(ctx, err))
		}
		if code != http.StatusOK {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Kafka Connect bağlayıcı listesi okunamadı (HTTP %d)", code)}
		}
		var expanded map[string]struct {
			Status *kcStatus `json:"status"`
		}
		var plain []string
		switch {
		case json.Unmarshal(body, &expanded) == nil:
			for n, e := range expanded {
				if e.Status == nil || e.Status.Connector == nil {
					return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Kafka Connect durum ucu gibi görünmüyor (%s, HTTP %d)", n, code)}
				}
				names = append(names, n)
				all[n] = e.Status
			}
		case json.Unmarshal(body, &plain) == nil:
			// 2.3 öncesi: expand yok, bağlayıcı başına durum.
			if len(plain) > kcMaxConnectors {
				plain = plain[:kcMaxConnectors]
			}
			for _, n := range plain {
				s, r, ok := statusOf(n)
				if !ok {
					return r
				}
				if s != nil { // arada silinen bağlayıcı atlanır
					names = append(names, n)
					all[n] = s
				}
			}
		default:
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Kafka Connect bağlayıcı listesi okunamadı (HTTP %d)", code)}
		}
		sort.Strings(names)
	}
	return kcVerdict(c, *root.Version, names, all, ping)
}

// kcTrace Java yığın izinin ilk satırını kısaltır.
func kcTrace(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > 120 {
		s = string(r[:120]) + "..."
	}
	return s
}

// kcVerdict bağlayıcı/görev durumlarını sınırla karşılaştırır (saf).
// all[ad] nil ise bağlayıcı bulunamadı.
func kcVerdict(c KafkaConnectConfig, version string, names []string, all map[string]*kcStatus, ping int64) Result {
	var missing, failed, idle []string
	tasks, trace := 0, ""
	for _, n := range names {
		s := all[n]
		if s == nil {
			missing = append(missing, n)
			continue
		}
		st := strings.ToUpper(s.Connector.State)
		switch st {
		case "FAILED":
			failed = append(failed, n)
			if trace == "" {
				trace = kcTrace(s.Connector.Trace)
			}
		case "UNASSIGNED":
			failed = append(failed, n+" (unassigned)")
		case "PAUSED", "STOPPED":
			idle = append(idle, fmt.Sprintf("%s (%s)", n, strings.ToLower(st)))
		}
		for _, t := range s.Tasks {
			tasks++
			switch strings.ToUpper(t.State) {
			case "UNASSIGNED":
				failed = append(failed, fmt.Sprintf("%s/%d (unassigned)", n, t.ID))
			case "FAILED":
				failed = append(failed, fmt.Sprintf("%s/%d", n, t.ID))
				if trace == "" {
					trace = kcTrace(t.Trace)
				}
			}
		}
	}
	if len(missing) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Kafka Connect bağlayıcısı bulunamadı: " + caddyNames(missing)}
	}
	head := fmt.Sprintf("Kafka Connect %s: %d bağlayıcı, %d görev", version, len(names), tasks)
	if len(idle) > 0 {
		head = fmt.Sprintf("%s; çalışmayan: %s", head, caddyNames(idle))
	}
	n := len(failed)
	if n == 0 {
		return Result{Up: true, PingMs: ping, Message: head}
	}
	if n > c.MaxFailed {
		if trace != "" {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Kafka Connect: %d başarısız bağlayıcı/görev (sınır %d): %s; hata: %s", n, c.MaxFailed, caddyNames(failed), trace)}
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Kafka Connect: %d başarısız bağlayıcı/görev (sınır %d): %s", n, c.MaxFailed, caddyNames(failed))}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Kafka Connect: %d başarısız bağlayıcı/görev, sınır içinde: %s", n, caddyNames(failed))}
}
