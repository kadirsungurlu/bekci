package check

import (
	"context"
	"encoding/json"
	"net"
	"net/netip"
	"regexp"
	"sort"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/incoming"
)

// TypeIncoming gelen uyarı monitörü (ÜRÜN-19, docs/GELEN-UYARI-TASARIM.md):
// Alertmanager/Grafana webhook'u /api/incoming'e gönderir; denetimi uygulama
// yapmaz, durum açık uyarılardan türetilir (D3). Ajan işi yoktur (D15).
const TypeIncoming = "incoming"

// Gelen uyarı sınırları.
const (
	IncomingAutoResolveMin = 30
	IncomingAutoResolveMax = 10080
	IncomingMaxAllowIPs    = 20
	IncomingMaxSeverities  = 20
	IncomingMaxRoutes      = 20
	IncomingMaxRouteMatch  = 20
	IncomingMaxRouteChans  = 20
)

// IncomingRoute gelen uyarı eşleme kuralı (D12): ilk eşleşen kural uygulanır.
// Match boşsa her uyarıya uyar. Değer "~" ile başlıyorsa düzenli ifade
// (tam eşleşme, Alertmanager match_re gibi).
type IncomingRoute struct {
	Match    map[string]string `json:"match,omitempty"`
	Severity string            `json:"severity,omitempty"` // ezilecek şiddet (boş = kaynaktaki)
	Channels []int64           `json:"channels,omitempty"` // monitörün kanallarının YERİNE
	Drop     bool              `json:"drop,omitempty"`     // uyarıyı yok say
}

// IncomingDefaultSeverities monitörü DOWN yapan varsayılan şiddetler.
var IncomingDefaultSeverities = []string{"critical", "error", "page"}

// IncomingConfig gelen uyarı monitörünün ayarı.
type IncomingConfig struct {
	// DownSeverities bu şiddetlerden açık uyarı varsa monitör DOWN.
	DownSeverities []string `json:"down_severities"`
	// AutoResolveMin bu kadar dakika yeniden firing gelmezse olay kapanır (0 = kapalı).
	AutoResolveMin int `json:"auto_resolve_min,omitempty"`
	// AllowIPs boş değilse yalnız bu adres/ağlardan gelen istek kabul edilir.
	AllowIPs []string `json:"allow_ips,omitempty"`
	// ServerLabel olayı sunucuya bağlamak için okunan etiket; nil = "instance", "" = kapalı.
	ServerLabel *string `json:"server_label"`
	// Routes eşleme kuralları (en çok 20, sırayla).
	Routes []IncomingRoute `json:"routes,omitempty"`
	// Genel JSON alan eşlemesi (ÜRÜN-97): bir yol doluysa gövde AM/Grafana
	// yerine bu yollarla çözülür (incoming.ParseMapped).
	MapAlerts      string   `json:"map_alerts,omitempty"`
	MapStatus      string   `json:"map_status,omitempty"`
	MapResolved    []string `json:"map_resolved,omitempty"`
	MapTitle       string   `json:"map_title,omitempty"`
	MapMessage     string   `json:"map_message,omitempty"`
	MapFingerprint string   `json:"map_fingerprint,omitempty"`
	MapSeverity    string   `json:"map_severity,omitempty"`
	MapURL         string   `json:"map_url,omitempty"`
}

// Mapping, yapılandırmadaki eşleme; Active() false ise AM/Grafana ayrıştırıcısı kullanılır.
func (c IncomingConfig) Mapping() incoming.Mapping {
	return incoming.Mapping{
		Alerts: c.MapAlerts, Status: c.MapStatus, Resolved: c.MapResolved,
		Title: c.MapTitle, Message: c.MapMessage, Fingerprint: c.MapFingerprint,
		Severity: c.MapSeverity, URL: c.MapURL,
	}
}

// ParseIncoming, gövdeyi eşleme varsa onunla, yoksa AM/Grafana olarak çözer.
func (c IncomingConfig) ParseIncoming(body []byte) (*incoming.Payload, error) {
	if m := c.Mapping(); m.Active() {
		return incoming.ParseMapped(body, m)
	}
	return incoming.Parse(body)
}

// routeRe "~desen" değerinin derlenmiş hâli (tam eşleşme).
func routeRe(v string) (*regexp.Regexp, error) {
	return regexp.Compile("^(?:" + v[1:] + ")$")
}

// Matches kural etiketlere uyuyor mu. Olmayan etiket boş değer sayılır.
func (r IncomingRoute) Matches(labels map[string]string) bool {
	for k, want := range r.Match {
		got := labels[k]
		if strings.HasPrefix(want, "~") {
			re, err := routeRe(want)
			if err != nil || !re.MatchString(got) {
				return false
			}
			continue
		}
		if got != want {
			return false
		}
	}
	return true
}

// Route etiketlere uyan ilk kural; yoksa nil.
func (c IncomingConfig) Route(labels map[string]string) *IncomingRoute {
	for i := range c.Routes {
		if c.Routes[i].Matches(labels) {
			return &c.Routes[i]
		}
	}
	return nil
}

type incomingChecker struct{}

func init() { Register(TypeIncoming, incomingChecker{}) }

// IncomingConfigOf kaydedilmiş (normalize edilmiş) ayarı çözer.
func IncomingConfigOf(raw json.RawMessage) IncomingConfig {
	var c IncomingConfig
	json.Unmarshal(raw, &c)
	if len(c.DownSeverities) == 0 {
		c.DownSeverities = append([]string(nil), IncomingDefaultSeverities...)
	}
	if c.ServerLabel == nil {
		l := "instance"
		c.ServerLabel = &l
	}
	return c
}

// IsDown şiddet monitörü DOWN yapıyor mu.
func (c IncomingConfig) IsDown(severity string) bool {
	for _, s := range c.DownSeverities {
		if s == severity {
			return true
		}
	}
	return false
}

// Allowed istemci adresi allow_ips listesine uyuyor mu (liste boşsa hep).
func (c IncomingConfig) Allowed(ip string) bool {
	if len(c.AllowIPs) == 0 {
		return true
	}
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	a = a.Unmap()
	for _, s := range c.AllowIPs {
		if p, err := netip.ParsePrefix(s); err == nil && p.Contains(a) {
			return true
		}
	}
	return false
}

func (incomingChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c IncomingConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	sev := []string{}
	for _, s := range c.DownSeverities {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" || seen[s] {
			continue
		}
		if len(s) > 64 {
			return nil, invalid("Şiddet adı en çok 64 karakter olabilir")
		}
		seen[s] = true
		sev = append(sev, s)
	}
	if len(sev) > IncomingMaxSeverities {
		return nil, invalid("En çok %d şiddet seçilebilir", IncomingMaxSeverities)
	}
	if len(sev) == 0 {
		sev = append(sev, IncomingDefaultSeverities...)
	}
	c.DownSeverities = sev
	if c.AutoResolveMin != 0 && (c.AutoResolveMin < IncomingAutoResolveMin || c.AutoResolveMin > IncomingAutoResolveMax) {
		return nil, invalid("Otomatik kapanma 0 (kapalı) ya da %d-%d dakika olmalı", IncomingAutoResolveMin, IncomingAutoResolveMax)
	}
	ips := []string{}
	for _, s := range c.AllowIPs {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		p, err := netip.ParsePrefix(s)
		if err != nil {
			a, aerr := netip.ParseAddr(s)
			if aerr != nil {
				return nil, invalid("Geçersiz IP ya da ağ: %s", s)
			}
			a = a.Unmap()
			p = netip.PrefixFrom(a, a.BitLen())
		}
		ips = append(ips, p.Masked().String())
	}
	if len(ips) > IncomingMaxAllowIPs {
		return nil, invalid("En çok %d IP ya da ağ girilebilir", IncomingMaxAllowIPs)
	}
	c.AllowIPs = ips
	if c.ServerLabel == nil {
		l := "instance"
		c.ServerLabel = &l
	} else {
		l := strings.TrimSpace(*c.ServerLabel)
		if len(l) > 128 {
			return nil, invalid("Sunucu etiketi en çok 128 karakter olabilir")
		}
		c.ServerLabel = &l
	}
	routes, err := normalizeIncomingRoutes(c.Routes)
	if err != nil {
		return nil, err
	}
	c.Routes = routes
	for _, p := range []*string{&c.MapAlerts, &c.MapStatus, &c.MapTitle, &c.MapMessage, &c.MapFingerprint, &c.MapSeverity, &c.MapURL} {
		*p = strings.TrimSpace(*p)
		if !incoming.ValidPath(*p) {
			return nil, invalid("Geçersiz alan yolu: %s (nokta ayrımlı, boşluksuz, en çok %d karakter)", *p, incoming.MaxPathRunes)
		}
	}
	res := []string{}
	for _, v := range c.MapResolved {
		v = strings.ToLower(strings.TrimSpace(v))
		if v == "" {
			continue
		}
		if len(v) > 64 {
			return nil, invalid("Düzeldi değeri en çok 64 karakter olabilir")
		}
		res = append(res, v)
	}
	if len(res) > IncomingMaxSeverities {
		return nil, invalid("En çok %d düzeldi değeri girilebilir", IncomingMaxSeverities)
	}
	c.MapResolved = res
	if len(res) == 0 {
		c.MapResolved = nil
	}
	return encode(c), nil
}

func normalizeIncomingRoutes(in []IncomingRoute) ([]IncomingRoute, error) {
	if len(in) > IncomingMaxRoutes {
		return nil, invalid("En çok %d eşleme kuralı girilebilir", IncomingMaxRoutes)
	}
	out := make([]IncomingRoute, 0, len(in))
	for i, r := range in {
		n := i + 1
		m := map[string]string{}
		keys := make([]string, 0, len(r.Match))
		for k := range r.Match {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := strings.TrimSpace(r.Match[k])
			k = strings.TrimSpace(k)
			if k == "" {
				return nil, invalid("Kural %d: etiket adı boş olamaz", n)
			}
			if len(k) > 128 || len(v) > 512 {
				return nil, invalid("Kural %d: etiket adı en çok 128, değer en çok 512 karakter olabilir", n)
			}
			if strings.HasPrefix(v, "~") {
				if _, err := routeRe(v); err != nil {
					return nil, invalid("Kural %d: geçersiz düzenli ifade (%s)", n, k)
				}
			}
			m[k] = v
		}
		if len(m) > IncomingMaxRouteMatch {
			return nil, invalid("Kural %d: en çok %d etiket koşulu olabilir", n, IncomingMaxRouteMatch)
		}
		if len(m) == 0 {
			m = nil
		}
		sev := strings.ToLower(strings.TrimSpace(r.Severity))
		if len(sev) > 64 {
			return nil, invalid("Kural %d: şiddet adı en çok 64 karakter olabilir", n)
		}
		var chans []int64
		seen := map[int64]bool{}
		for _, id := range r.Channels {
			if id <= 0 {
				return nil, invalid("Kural %d: geçersiz kanal", n)
			}
			if !seen[id] {
				seen[id] = true
				chans = append(chans, id)
			}
		}
		if len(chans) > IncomingMaxRouteChans {
			return nil, invalid("Kural %d: en çok %d kanal seçilebilir", n, IncomingMaxRouteChans)
		}
		if r.Drop {
			sev, chans = "", nil // yok sayılan uyarıda diğer alanların anlamı yok
		} else if sev == "" && len(chans) == 0 {
			return nil, invalid("Kural %d: şiddet, kanal ya da yok say seçilmeli", n)
		}
		out = append(out, IncomingRoute{Match: m, Severity: sev, Channels: chans, Drop: r.Drop})
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// Check çağrılmamalıdır: durum gelen isteklerle belirlenir (motor bu türü
// zamanlamaz). Yanlışlıkla çağrılırsa durumu değiştirmeyen bir sonuç döner.
func (incomingChecker) Check(context.Context, json.RawMessage) Result {
	return Result{Up: true, PingMs: -1, Message: "Gelen uyarı bekleniyor"}
}

func (incomingChecker) Target(json.RawMessage) string { return "Alertmanager/Grafana webhook" }

// ServerHost D12 server_label: etiketin ana makine kısmı (şema, yol ve port
// atılır, küçük harf, sondaki nokta atılır). Etiket kapalı ya da boşsa "".
func (c IncomingConfig) ServerHost(labels map[string]string) string {
	if c.ServerLabel == nil || *c.ServerLabel == "" {
		return ""
	}
	return IncomingHostPart(labels[*c.ServerLabel])
}

// IncomingHostPart "https://web1:9100/metrics", "web1:9100", "[::1]:80"
// gibi değerlerin ana makine kısmı.
func IncomingHostPart(v string) string {
	v = strings.TrimSpace(v)
	if i := strings.Index(v, "://"); i >= 0 {
		v = v[i+3:]
	}
	if i := strings.IndexAny(v, "/?#"); i >= 0 {
		v = v[:i]
	}
	if i := strings.LastIndex(v, "@"); i >= 0 {
		v = v[i+1:]
	}
	if h, _, err := net.SplitHostPort(v); err == nil {
		v = h
	}
	v = strings.Trim(v, "[]")
	return strings.TrimSuffix(strings.ToLower(v), ".")
}
