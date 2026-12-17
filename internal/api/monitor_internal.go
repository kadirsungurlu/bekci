package api

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// GUV-O4c: iç adres (loopback, özel ağ) hedefli izleyicide yanıt içeriği
// denetimi (anahtar kelime, JSON yolu, GraphQL, Prometheus seçici) yalnız yönetici. Editör bu alanlarla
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
	"http":      {"url", []string{"keyword", "json_path", "graphql_query", "prom_metric"}},
	"websocket": {"url", []string{"keyword"}},
	"mqtt":      {"broker_url", []string{"keyword", "json_path"}},
}

var errInternalContent = errors.New("İç ağ adresine giden izleyicide anahtar kelime ve JSON denetimini yalnız yönetici ekleyebilir")

// contentProbe tür için hedef ana makinelerini ve hedef adreslerle içerik
// alanlarının birleşik değerini döner; içerik denetimi yoksa ok=false.
func contentProbe(typ string, cfg json.RawMessage) (hosts []string, content string, ok bool) {
	if typ == "http_steps" {
		return stepsContentProbe(cfg)
	}
	spec, found := contentFields[typ]
	if !found {
		return nil, "", false
	}
	var m map[string]any
	if json.Unmarshal(cfg, &m) != nil {
		return nil, "", false
	}
	var parts []string
	for _, f := range spec.fields {
		if v, _ := m[f].(string); strings.TrimSpace(v) != "" {
			parts = append(parts, f+"="+v)
		}
	}
	if len(parts) == 0 {
		return nil, "", false
	}
	raw, _ := m[spec.target].(string)
	return []string{urlHost(raw)}, strings.TrimSpace(raw) + "\x00" + strings.Join(parts, "\x00"), true
}

// urlHost adresin ana makinesi; ayrıştırılamayan ya da yer tutuculu adres
// boş döner (internalTarget boşu iç sayar).
func urlHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.Contains(raw, "{{") {
		return ""
	}
	if u, err := url.Parse(raw); err == nil {
		return u.Hostname()
	}
	return ""
}

// stepsContentProbe (ÜRÜN-15g) http_steps için: herhangi bir adımda yanıt
// içeriğine bakan alan (anahtar kelime, JSON yolu, başlık doğrulaması,
// değişken çekme) varsa tüm adımların ana makineleri döner. Bir adımdan
// çekilen değer sonraki adımın adresine ya da gövdesine konup dışarı
// taşınabildiğinden iç adresli herhangi bir adım tüm izleyiciyi kapsar.
func stepsContentProbe(cfg json.RawMessage) (hosts []string, content string, ok bool) {
	var c struct {
		Steps []struct {
			URL           string          `json:"url"`
			Keyword       string          `json:"keyword"`
			KeywordInvert bool            `json:"keyword_invert"`
			KeywordCase   bool            `json:"keyword_case"`
			JSONPath      string          `json:"json_path"`
			JSONOp        string          `json:"json_op"`
			JSONExpected  string          `json:"json_expected"`
			HeaderAsserts json.RawMessage `json:"header_asserts"`
			Extract       json.RawMessage `json:"extract"`
		} `json:"steps"`
	}
	if json.Unmarshal(cfg, &c) != nil {
		return nil, "", false
	}
	has := false
	for _, st := range c.Steps {
		if strings.TrimSpace(st.Keyword) != "" || strings.TrimSpace(st.JSONPath) != "" ||
			nonEmptyList(st.HeaderAsserts) || nonEmptyList(st.Extract) {
			has = true
		}
		hosts = append(hosts, urlHost(st.URL))
	}
	if !has {
		return nil, "", false
	}
	b, _ := json.Marshal(c.Steps)
	return hosts, string(b), true
}

func nonEmptyList(raw json.RawMessage) bool {
	var l []json.RawMessage
	return json.Unmarshal(raw, &l) == nil && len(l) > 0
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
	hosts, content, ok := contentProbe(m.Type, m.Config)
	if !ok {
		return true
	}
	if old != nil && old.Type == m.Type {
		if oh, oc, ook := contentProbe(old.Type, old.Config); ook && slices.Equal(oh, hosts) && oc == content {
			return true
		}
	}
	internal := false
	for _, h := range hosts {
		if internalTarget(r.Context(), h) {
			internal = true
			break
		}
	}
	if !internal {
		return true
	}
	writeError(w, http.StatusForbidden, errInternalContent.Error())
	return false
}
