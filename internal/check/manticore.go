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

// Manticore Search izleyicisi. HTTP adresinde (varsayılan 9308)
// POST /sql?mode=raw ile SHOW STATUS çalıştırılır; yanıt okunamazsa ya da
// error doluysa down. Replikasyon kümesi varsa (cluster_<ad>_node_state)
// düğüm durumu synced/donor değilse, küme durumu primary değilse ya da
// küme boyutu min_size'ın altındaysa down. cluster verilirse yalnız o küme
// denetlenir ve yoksa down; boşsa bulunan tüm kümeler (hiç yoksa tek düğüm).

type ManticoreConfig struct {
	URL       string `json:"url"`               // ör. http://10.0.0.5:9308
	Cluster   string `json:"cluster,omitempty"` // isteğe bağlı küme adı
	MinSize   int    `json:"min_size"`          // 0 = kapalı
	IgnoreTLS bool   `json:"ignore_tls"`
}

type manticoreChecker struct{}

func init() { Register("manticore", manticoreChecker{}) }

var manticoreClusterRe = regexp.MustCompile(`^[A-Za-z0-9_]{1,100}$`)

func (manticoreChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ManticoreConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.URL) == "" {
		return nil, invalid("Manticore adresi gerekli")
	}
	c.URL = panoAdresi(c.URL, "/sql", "/search", "/cli", "/cli_json")
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Manticore adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Cluster = strings.TrimSpace(c.Cluster)
	if c.Cluster != "" && !manticoreClusterRe.MatchString(c.Cluster) {
		return nil, invalid("Manticore küme adı geçersiz")
	}
	if c.MinSize < 0 || c.MinSize > 1000 {
		return nil, invalid("En az küme boyutu 0-1000 olmalı")
	}
	return encode(c), nil
}

func (manticoreChecker) Target(raw json.RawMessage) string {
	var c ManticoreConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// manticoreRows ham /sql yanıtından SHOW STATUS satırlarını çıkarır.
// Yanıt dizi ([{...}]) ya da tek nesne olabilir. errMsg: sunucunun hata iletisi.
func manticoreRows(b []byte) (rows map[string]string, errMsg string, ok bool) {
	type part struct {
		Data  []map[string]any `json:"data"`
		Error string           `json:"error"`
	}
	var parts []part
	if json.Unmarshal(b, &parts) != nil {
		var p part
		if json.Unmarshal(b, &p) != nil {
			return nil, "", false
		}
		parts = []part{p}
	}
	rows = map[string]string{}
	for _, p := range parts {
		if p.Error != "" {
			return nil, p.Error, true
		}
		for _, d := range p.Data {
			k, _ := d["Counter"].(string)
			if k == "" {
				k, _ = d["Variable_name"].(string)
			}
			if k == "" {
				continue
			}
			rows[strings.ToLower(k)] = fmt.Sprint(d["Value"])
		}
	}
	if len(rows) == 0 {
		return nil, "", false
	}
	return rows, "", true
}

type manticoreCluster struct {
	Name, NodeState, Status string
	Size                    int
}

// manticoreClusters satırlardaki cluster_<ad>_node_state anahtarlarından kümeleri toplar (saf).
func manticoreClusters(rows map[string]string) []manticoreCluster {
	var out []manticoreCluster
	for k, v := range rows {
		if !strings.HasPrefix(k, "cluster_") || !strings.HasSuffix(k, "_node_state") {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(k, "cluster_"), "_node_state")
		if name == "" {
			continue
		}
		size, _ := strconv.Atoi(rows["cluster_"+name+"_size"])
		out = append(out, manticoreCluster{Name: name, NodeState: strings.ToLower(v), Status: strings.ToLower(rows["cluster_"+name+"_status"]), Size: size})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// manticoreClusterProblem kümede sorun varsa iletiyi döner (saf).
func manticoreClusterProblem(cl manticoreCluster, minSize int) string {
	switch {
	case cl.NodeState != "synced" && cl.NodeState != "donor":
		return fmt.Sprintf("Manticore kümesi %s: düğüm durumu %s", cl.Name, cl.NodeState)
	case cl.Status != "" && cl.Status != "primary":
		return fmt.Sprintf("Manticore kümesi %s: küme durumu %s", cl.Name, cl.Status)
	case minSize > 0 && cl.Size < minSize:
		return fmt.Sprintf("Manticore kümesi %s: %d düğüm, en az %d", cl.Name, cl.Size, minSize)
	}
	return ""
}

func (manticoreChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ManticoreConfig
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
	body := "query=" + url.QueryEscape("SHOW STATUS")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/sql?mode=raw", strings.NewReader(body))
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	code := resp.StatusCode
	switch {
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Manticore yönlendirdi (HTTP %d): adresi denetleyin", code))
	case code == http.StatusNotFound:
		return fail("Manticore /sql bulunamadı (HTTP 404): HTTP adresini (varsayılan 9308) denetleyin")
	}
	rows, errMsg, ok := manticoreRows(b)
	if errMsg != "" {
		return fail("Manticore hatası: " + truncate(errMsg, 200))
	}
	if code != http.StatusOK {
		return fail(fmt.Sprintf("Manticore yanıtı HTTP %d", code))
	}
	if !ok {
		return fail("Manticore yanıtı okunamadı")
	}
	uptime := "?"
	if s, err := strconv.ParseInt(rows["uptime"], 10, 64); err == nil && s >= 0 {
		uptime = (time.Duration(s) * time.Second).String()
	}
	clusters := manticoreClusters(rows)
	if c.Cluster != "" {
		var sel []manticoreCluster
		for _, cl := range clusters {
			if cl.Name == strings.ToLower(c.Cluster) {
				sel = append(sel, cl)
			}
		}
		if len(sel) == 0 {
			return fail("Manticore kümesi bulunamadı: " + c.Cluster)
		}
		clusters = sel
	} else if c.MinSize > 0 && len(clusters) == 0 {
		return fail("Manticore kümesi yok (tek düğüm), en az küme boyutu verilmiş")
	}
	for _, cl := range clusters {
		if p := manticoreClusterProblem(cl, c.MinSize); p != "" {
			return fail(p)
		}
	}
	if len(clusters) == 0 {
		return Result{Up: true, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("Manticore çalışıyor, açık kalma süresi %s", uptime)}
	}
	return Result{Up: true, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("Manticore çalışıyor: %d küme eşitlenmiş, açık kalma süresi %s", len(clusters), uptime)}
}
