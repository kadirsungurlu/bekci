package api

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// GUV-O4c: iç adres (loopback, özel ağ) hedefli izleyicide yanıt içeriği
// denetimi (anahtar kelime, JSON yolu) yalnız yönetici. Editör bu alanlarla
// iç servislerin yanıt gövdesini (ör. yönetim uçları) dışarıdan
// bilinemeyecek biçimde sorgulayıp bir harf harf "kâhin" olarak
// kullanamasın. Denetim kayıt anında panelin çözücüsüyle yapılır; kontrol
// noktalarından çalışan izleyicide hedef o ağın iç adresi olabilir,
// bu ayrıca bilinemez (belge notu).

// contentFields içerik denetimi yapan alanlar ve hedef alanı (tür başına).
var contentFields = map[string]struct {
	target string
	fields []string
}{
	"http":      {"url", []string{"keyword", "json_path"}},
	"websocket": {"url", []string{"keyword"}},
	"mqtt":      {"broker_url", []string{"keyword", "json_path"}},
}

var errInternalContent = errors.New("İç ağ adresine giden izleyicide anahtar kelime ve JSON denetimini yalnız yönetici ekleyebilir")

// contentProbe tür için hedef ana makinesini ve hedef adresle içerik
// alanlarının birleşik değerini döner; içerik denetimi yoksa ok=false.
func contentProbe(typ string, cfg json.RawMessage) (host string, content string, ok bool) {
	spec, found := contentFields[typ]
	if !found {
		return "", "", false
	}
	var m map[string]any
	if json.Unmarshal(cfg, &m) != nil {
		return "", "", false
	}
	var parts []string
	for _, f := range spec.fields {
		if v, _ := m[f].(string); strings.TrimSpace(v) != "" {
			parts = append(parts, f+"="+v)
		}
	}
	if len(parts) == 0 {
		return "", "", false
	}
	raw, _ := m[spec.target].(string)
	if u, err := url.Parse(strings.TrimSpace(raw)); err == nil {
		host = u.Hostname()
	}
	return host, strings.TrimSpace(raw) + "\x00" + strings.Join(parts, "\x00"), true
}

// internalTarget host'un iç ağ adresine çözülüp çözülmediğini söyler.
// Çözülemeyen ad iç sayılır (editör için güvenli taraf).
func internalTarget(ctx context.Context, host string) bool {
	if host == "" || strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") {
		return true
	}
	if ip, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		return netguard.Internal(ip)
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return true
	}
	for _, ip := range ips {
		if netguard.Internal(ip) {
			return true
		}
	}
	return false
}

// checkInternalContent yönetici dışı kullanıcının iç hedefe içerik denetimi
// eklemesini ya da değiştirmesini engeller. old, güncellemede mevcut kayıttır:
// hedef ve içerik alanları aynı kaldıysa (yöneticinin kurduğu izleyicinin
// adını değiştirmek gibi) engellenmez.
func (s *Server) checkInternalContent(w http.ResponseWriter, r *http.Request, m store.Monitor, old *store.Monitor) bool {
	if userFrom(r).Role == store.RoleAdmin {
		return true
	}
	host, content, ok := contentProbe(m.Type, m.Config)
	if !ok {
		return true
	}
	if old != nil && old.Type == m.Type {
		if oh, oc, ook := contentProbe(old.Type, old.Config); ook && oh == host && oc == content {
			return true
		}
	}
	if !internalTarget(r.Context(), host) {
		return true
	}
	writeError(w, http.StatusForbidden, errInternalContent.Error())
	return false
}
