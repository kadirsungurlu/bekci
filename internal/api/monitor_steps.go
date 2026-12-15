package api

import (
	"encoding/json"
	"net/url"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/notify"
)

// Çok adımlı HTTP denetimi (http_steps) gizli alanları iç içe durur (D11):
// secrets.* değerleri ve her adımın headers/body alanı. Üst düzey anahtarlarla
// çalışan monitorSecrets/MergeSecretsBound bunları göremez; bu dosya ayrı
// maskeler ve geri koyar.

const typeHTTPSteps = "http_steps"

// stepsBound maskeli kayıtta değişmemesi gereken üst düzey alanlar (TLS'i
// kapatıp sırrı açık ağda göndermeyi ya da yönlendirmeyle başka sunucuya
// taşımayı engeller).
var stepsBound = []string{"ignore_tls", "max_redirects", "ip_family"}

// maskSteps http_steps ayarındaki gizli değerleri notify.Mask ile değiştirir.
func maskSteps(cfg json.RawMessage) json.RawMessage {
	var m map[string]any
	if json.Unmarshal(cfg, &m) != nil {
		return cfg
	}
	if sec, ok := m["secrets"].(map[string]any); ok {
		for k, v := range sec {
			if s, ok := v.(string); ok && s != "" {
				sec[k] = notify.Mask
			}
		}
	}
	if steps, ok := m["steps"].([]any); ok {
		for _, st := range steps {
			if sm, ok := st.(map[string]any); ok {
				for _, k := range []string{"headers", "body"} {
					if s, ok := sm[k].(string); ok && s != "" {
						sm[k] = notify.Mask
					}
				}
			}
		}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return cfg
	}
	return b
}

// restoreSteps maskeli gelen gizli değerleri eski kayıttan geri koyar.
// Maske yoksa ayar olduğu gibi döner. Maske varsa adım sayısı, sırası (ad),
// her adımın yöntemi ve URL ana makinesi ile stepsBound alanları
// değişmemiş olmalı; aksi halde sır başka sunucuya gidebileceği için
// gizli alanlar yeniden girilmelidir (ErrSecretRebind / ErrSecretBound).
// Adım gövdesi/başlığı eski kayıtta AYNI ADLI adımdan alınır.
func restoreSteps(newCfg, oldCfg json.RawMessage) (json.RawMessage, error) {
	var nm, om map[string]any
	if json.Unmarshal(newCfg, &nm) != nil {
		return newCfg, nil
	}
	if json.Unmarshal(oldCfg, &om) != nil {
		om = map[string]any{}
	}
	nsec, _ := nm["secrets"].(map[string]any)
	osec, _ := om["secrets"].(map[string]any)
	nsteps, _ := nm["steps"].([]any)
	osteps, _ := om["steps"].([]any)

	masked := false
	for _, v := range nsec {
		if v == notify.Mask {
			masked = true
		}
	}
	for _, st := range nsteps {
		if sm, ok := st.(map[string]any); ok && (sm["headers"] == notify.Mask || sm["body"] == notify.Mask) {
			masked = true
		}
	}
	if !masked {
		return newCfg, nil
	}
	// Sırlar herhangi bir adımda kullanılabilir: tüm adımların hedefi korunur.
	if len(nsteps) != len(osteps) {
		return nil, notify.ErrSecretRebind
	}
	for i := range nsteps {
		ns, _ := nsteps[i].(map[string]any)
		os, _ := osteps[i].(map[string]any)
		if ns == nil || os == nil || str(ns["name"]) != str(os["name"]) ||
			stepHost(str(ns["url"])) != stepHost(str(os["url"])) {
			return nil, notify.ErrSecretRebind
		}
		if stepMethod(ns) != stepMethod(os) {
			return nil, notify.ErrSecretBound
		}
	}
	for _, k := range stepsBound {
		if !jsonEqual(stepsBoundVal(k, nm[k]), stepsBoundVal(k, om[k])) {
			return nil, notify.ErrSecretBound
		}
	}
	for k, v := range nsec {
		if v != notify.Mask {
			continue
		}
		old, ok := osec[k].(string)
		if !ok || old == "" {
			return nil, notify.ErrSecretRebind
		}
		nsec[k] = old
	}
	for i := range nsteps {
		ns := nsteps[i].(map[string]any)
		os := osteps[i].(map[string]any)
		for _, k := range []string{"headers", "body"} {
			if ns[k] != notify.Mask {
				continue
			}
			old, ok := os[k].(string)
			if !ok || old == "" {
				return nil, notify.ErrSecretRebind
			}
			ns[k] = old
		}
	}
	b, err := json.Marshal(nm)
	if err != nil {
		return nil, err
	}
	return b, nil
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

func stepMethod(m map[string]any) string {
	s := strings.ToUpper(strings.TrimSpace(str(m["method"])))
	if s == "" {
		return "GET"
	}
	return s
}

// stepHost URL'nin şema + ana makine (+ port) kısmı. Yer tutuculu ya da
// ayrıştırılamayan URL olduğu gibi karşılaştırılır.
func stepHost(raw string) string {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || strings.Contains(u.Host, "{{") {
		return raw
	}
	return strings.ToLower(u.Scheme + "://" + u.Host)
}

// stepsBoundVal eksik alanı varsayılanıyla karşılaştırır: kayıtta omitempty ile
// düşen ignore_tls/ip_family, formdan false/"" olarak gelir; fark sayılmamalı.
func stepsBoundVal(k string, v any) any {
	if v != nil {
		return v
	}
	switch k {
	case "ignore_tls":
		return false
	case "ip_family":
		return ""
	case "max_redirects":
		return float64(10)
	}
	return nil
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// stepsMinAgent http_steps türünü bilen ilk ajan sürümü (D10). Daha eski
// (sürümü okunabilen) ajana bu tür gönderilmez; geliştirme derlemeleri
// (okunamayan sürüm) yenidir sayılır.
var stepsMinAgent = semver{major: 1, minor: 11}

func agentKnowsType(version, typ string) bool {
	if typ != typeHTTPSteps {
		return true
	}
	v, ok := parseSemver(version)
	if !ok {
		return true
	}
	v.pre = nil
	return v.compare(stepsMinAgent) >= 0
}

// stepsMinInterval http_steps en küçük kontrol aralığı (D7; her turda N istek).
const stepsMinInterval = 60
