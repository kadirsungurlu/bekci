package check

import (
	"context"
	"encoding/json"
	"net/netip"
	"strings"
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
)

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
	return encode(c), nil
}

// Check çağrılmamalıdır: durum gelen isteklerle belirlenir (motor bu türü
// zamanlamaz). Yanlışlıkla çağrılırsa durumu değiştirmeyen bir sonuç döner.
func (incomingChecker) Check(context.Context, json.RawMessage) Result {
	return Result{Up: true, PingMs: -1, Message: "Gelen uyarı bekleniyor"}
}

func (incomingChecker) Target(json.RawMessage) string { return "Alertmanager/Grafana webhook" }
