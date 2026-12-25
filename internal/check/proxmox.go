package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Proxmox VE izleyicisi: tek istekle GET /api2/json/cluster/resources (API belirteci, PVEAuditor yeter).
//   - süzgeçteki (boşsa tüm) düğümler online olmalı,
//   - vmids listesindeki her VM/CT bulunmalı ve running olmalı,
//   - max_storage_pct > 0 ise depolamaların doluluğu (disk/maxdisk) sınırı aşmamalı ve
//     hepsi erişilebilir olmalı. Devre dışı depolama listede hiç yoktur; status "unknown"
//     yalnız pvestatd'nin ölçemediği (bağlı değil, sunucusu yanıtsız) depolamada görülür.
// Paylaşılan depolama her düğümde ayrı satırdır; doluluğu bir kez sayılır.
// Yetkisi olmayan belirteç 403 değil 200 alır, yanıtta yalnız düğümler bulunur: VM ya da
// depolama bekleniyorken hiç yoksa bu yetki eksikliği olarak bildirilir.

type ProxmoxConfig struct {
	URL           string `json:"url"`      // ör. https://pve.example.com:8006
	TokenID       string `json:"token_id"` // kullanici@realm!belirtec
	TokenSecret   string `json:"token_secret"`
	Nodes         string `json:"nodes"` // virgülle düğüm adları; boş = tümü
	VMIDs         string `json:"vmids"` // virgülle VM/CT numaraları; boş = bakılmaz
	MaxStoragePct int    `json:"max_storage_pct"`
	IgnoreTLS     bool   `json:"ignore_tls"`
}

type proxmoxChecker struct{}

func init() { Register("proxmox", proxmoxChecker{}) }

var (
	pveTokenRe = regexp.MustCompile(`^[^\s!@]+@[A-Za-z0-9._-]+![A-Za-z][A-Za-z0-9._-]*$`)
	pveNodeRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,62}$`)
)

func (proxmoxChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ProxmoxConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL, _, _ = strings.Cut(strings.TrimSpace(c.URL), "#") // yapıştırılan sayfa adresi (/#v1:0:=node%2Fpve...)
	c.URL = strings.TrimRight(c.URL, "/")
	c.URL = strings.TrimSuffix(c.URL, "/api2/json")
	if c.URL == "" {
		return nil, invalid("Proxmox adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Proxmox adresi http:// ya da https:// ile başlamalı")
	}
	if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Proxmox adresi yalnız şema, ad ve bağlantı noktası içermeli (ör. https://pve:8006)")
	}
	c.URL = u.Scheme + "://" + u.Host
	c.TokenID = strings.TrimSpace(c.TokenID)
	c.TokenSecret = strings.TrimSpace(c.TokenSecret)
	if !pveTokenRe.MatchString(c.TokenID) {
		return nil, invalid("API belirteci kimliği kullanici@realm!belirtec biçiminde olmalı")
	}
	if c.TokenSecret == "" || len(c.TokenSecret) > 128 || strings.ContainsAny(c.TokenSecret, " \t\r\n") {
		return nil, invalid("API belirteci sırrı gerekli")
	}
	var nodes []string
	seen := map[string]bool{}
	for _, n := range strings.Split(c.Nodes, ",") {
		n = strings.TrimSpace(n)
		if n == "" || seen[n] {
			continue
		}
		if !pveNodeRe.MatchString(n) {
			return nil, invalid("Düğüm adı geçersiz: %s", n)
		}
		seen[n] = true
		nodes = append(nodes, n)
	}
	if len(nodes) > 50 {
		return nil, invalid("En çok 50 düğüm seçilebilir")
	}
	c.Nodes = strings.Join(nodes, ",")
	var ids []string
	seenID := map[int]bool{}
	for _, s := range strings.Split(c.VMIDs, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		id, err := strconv.Atoi(s)
		if err != nil || id < 100 || id > 999999999 {
			return nil, invalid("VM/CT numarası geçersiz: %s", s)
		}
		if seenID[id] {
			continue
		}
		seenID[id] = true
		ids = append(ids, strconv.Itoa(id))
	}
	if len(ids) > 200 {
		return nil, invalid("En çok 200 VM/CT seçilebilir")
	}
	c.VMIDs = strings.Join(ids, ",")
	if c.MaxStoragePct < 0 || c.MaxStoragePct > 100 {
		return nil, invalid("Depolama doluluk sınırı 0 ile 100 arasında olmalı")
	}
	return encode(c), nil
}

func (proxmoxChecker) Target(raw json.RawMessage) string {
	var c ProxmoxConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type pveRes struct {
	Type    string  `json:"type"`
	Node    string  `json:"node"`
	Status  string  `json:"status"`
	VMID    int     `json:"vmid"`
	Name    string  `json:"name"`
	Storage string  `json:"storage"`
	Shared  int     `json:"shared"`
	Disk    float64 `json:"disk"`
	MaxDisk float64 `json:"maxdisk"`
}

func (proxmoxChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ProxmoxConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api2/json/cluster/resources", nil)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	req.Header.Set("Authorization", "PVEAPIToken="+c.TokenID+"="+c.TokenSecret)
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return Result{Up: false, PingMs: ping, Message: "Kimlik doğrulama başarısız (API belirteci kimliği ya da sırrı)"}
	case http.StatusForbidden:
		return Result{Up: false, PingMs: ping, Message: "Yetki yok: belirtece PVEAuditor rolü verin (ayrıcalık ayrımı açıksa hem kullanıcıya hem belirtece)"}
	default:
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Proxmox yönlendirdi (HTTP %d): adresi https:// ile yazın (ör. https://pve:8006)", resp.StatusCode)}
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Beklenmeyen HTTP yanıtı: %d", resp.StatusCode)}
	}
	var out struct {
		Data []pveRes `json:"data"`
	}
	if json.Unmarshal(body, &out) != nil || out.Data == nil {
		return Result{Up: false, PingMs: ping, Message: "Yanıt Proxmox VE API yanıtı gibi görünmüyor"}
	}
	return pveVerdict(c, out.Data, ping)
}

func pveList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// pveVerdict kaynak listesini yapılandırmaya göre değerlendirir (saf).
func pveVerdict(c ProxmoxConfig, res []pveRes, ping int64) Result {
	fail := func(f string, a ...any) Result {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf(f, a...)}
	}
	want := map[string]bool{}
	for _, n := range pveList(c.Nodes) {
		want[n] = true
	}
	nodeStatus := map[string]string{}
	vms := map[int]pveRes{}
	for _, r := range res {
		switch r.Type {
		case "node":
			nodeStatus[r.Node] = r.Status
		case "qemu", "lxc":
			vms[r.VMID] = r
		}
	}
	if len(nodeStatus) == 0 {
		return fail("Yanıtta düğüm yok")
	}
	var missing, offline, unknown []string
	checked := 0
	for n := range want {
		if _, ok := nodeStatus[n]; !ok {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return fail("Düğüm bulunamadı: %s", strings.Join(missing, ", "))
	}
	for n, st := range nodeStatus {
		if len(want) > 0 && !want[n] {
			continue
		}
		checked++
		switch st {
		case "online":
		case "unknown":
			unknown = append(unknown, n)
		default:
			offline = append(offline, n)
		}
	}
	if len(offline) > 0 {
		sort.Strings(offline)
		return fail("Düğüm çevrimiçi değil: %s", hapNames(offline))
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return fail("Düğümün durumu bilinmiyor: %s (düğümde pvestatd çalışmıyor olabilir)", hapNames(unknown))
	}
	var notFound, stopped []string
	ids := pveList(c.VMIDs)
	for _, s := range ids {
		id, _ := strconv.Atoi(s)
		v, ok := vms[id]
		if !ok {
			notFound = append(notFound, s)
			continue
		}
		if v.Status != "running" {
			label := s
			if v.Name != "" {
				label = s + " " + v.Name
			}
			st := v.Status
			if st == "" {
				st = "unknown"
			}
			stopped = append(stopped, label+" ("+st+")")
		}
	}
	if len(notFound) > 0 && len(vms) == 0 {
		return fail("Belirteç hiçbir VM/CT görmüyor (aranan: %s): PVEAuditor rolü verin (ayrıcalık ayrımı açıksa hem kullanıcıya hem belirtece)", hapNames(notFound))
	}
	if len(notFound) > 0 {
		return fail("VM/CT bulunamadı: %s", hapNames(notFound))
	}
	if len(stopped) > 0 {
		return fail("Çalışmayan VM/CT: %s", hapNames(stopped))
	}
	worst, worstPct := "", -1.0
	if c.MaxStoragePct > 0 {
		seenShared := map[string]bool{}
		var over, lost []string
		storages := 0
		for _, r := range res {
			if r.Type != "storage" || (len(want) > 0 && !want[r.Node]) {
				continue
			}
			storages++
			name := r.Storage + "@" + r.Node
			if r.Status != "available" {
				lost = append(lost, name)
				continue
			}
			if r.MaxDisk <= 0 {
				continue
			}
			if r.Shared == 1 {
				if seenShared[r.Storage] {
					continue
				}
				seenShared[r.Storage] = true
				name = r.Storage
			}
			pct := r.Disk * 100 / r.MaxDisk
			if pct > worstPct {
				worst, worstPct = name, pct
			}
			if pct > float64(c.MaxStoragePct) {
				over = append(over, fmt.Sprintf("%s %%%.0f", name, pct))
			}
		}
		if storages == 0 {
			return fail("Belirteç hiçbir depolama görmüyor: PVEAuditor rolü verin (ayrıcalık ayrımı açıksa hem kullanıcıya hem belirtece)")
		}
		if len(lost) > 0 {
			sort.Strings(lost)
			return fail("Depolamaya erişilemiyor: %s", hapNames(lost))
		}
		if len(over) > 0 {
			sort.Strings(over)
			return fail("Depolama doluluk sınırı (%%%d) aşıldı: %s", c.MaxStoragePct, hapNames(over))
		}
	}
	var msg string
	switch {
	case len(ids) > 0 && worst != "":
		msg = fmt.Sprintf("%d düğüm çevrimiçi, %d VM/CT çalışıyor; en dolu depolama %s %%%.0f", checked, len(ids), worst, worstPct)
	case len(ids) > 0:
		msg = fmt.Sprintf("%d düğüm çevrimiçi, %d VM/CT çalışıyor", checked, len(ids))
	case worst != "":
		msg = fmt.Sprintf("%d düğüm çevrimiçi; en dolu depolama %s %%%.0f", checked, worst, worstPct)
	default:
		msg = fmt.Sprintf("%d düğüm çevrimiçi", checked)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
