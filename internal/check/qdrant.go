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

// Qdrant vektör veritabanı izleyicisi. GET /readyz 200 değilse down. Ardından
// /cluster okunur: dağıtık kip kapalıysa (status disabled) min_peers > 1 down,
// açıksa raft lideri yoksa, uzlaşma iş parçacığı "working" değilse ya da eş
// sayısı min_peers altındaysa down. Ölen eş "peers" listesinde kalır; ulaşılamadığı
// yalnız liderin message_send_failures alanından anlaşılır ve eş sayısından düşülür.
// collections süzgeci verilirse her
// koleksiyon için /collections/{ad}: status red, optimizer hatası ya da
// koleksiyon yoksa down (yellow/grey iyileştirme sürüyor demektir, sayılmaz).
// API anahtarı varsa "api-key" başlığıyla gönderilir.

type QdrantConfig struct {
	URL         string `json:"url"` // ör. http://10.0.0.5:6333
	APIKey      string `json:"api_key,omitempty"`
	Collections string `json:"collections,omitempty"` // virgülle ayrılmış
	MinPeers    int    `json:"min_peers"`             // 0 = denetlenmez
	IgnoreTLS   bool   `json:"ignore_tls"`
}

type qdrantChecker struct{}

func init() { Register("qdrant", qdrantChecker{}) }

func (qdrantChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c QdrantConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.URL) == "" {
		return nil, invalid("Qdrant adresi gerekli")
	}
	c.URL = panoAdresi(c.URL, "/dashboard")
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Qdrant adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	cols := bsTubes(c.Collections)
	if len(cols) > 20 {
		return nil, invalid("En çok 20 koleksiyon girilebilir")
	}
	for _, s := range cols {
		if len(s) > 255 || strings.ContainsAny(s, " \t\r\n/") {
			return nil, invalid("Qdrant koleksiyon adı geçersiz")
		}
	}
	c.Collections = strings.Join(cols, ",")
	if c.MinPeers < 0 || c.MinPeers > 1000 {
		return nil, invalid("En az eş sayısı 0-1000 olmalı")
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	if len(c.APIKey) > 4096 || strings.ContainsAny(c.APIKey, "\r\n") {
		return nil, invalid("Qdrant API anahtarı geçersiz")
	}
	return encode(c), nil
}

func (qdrantChecker) Target(raw json.RawMessage) string {
	var c QdrantConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type qdrantCluster struct {
	Result struct {
		Status   string                     `json:"status"`
		Peers    map[string]json.RawMessage `json:"peers"`
		RaftInfo *struct {
			Leader *uint64 `json:"leader"`
			Role   string  `json:"role"`
		} `json:"raft_info"`
		Consensus *struct {
			Status string `json:"consensus_thread_status"`
			Err    string `json:"err"`
			Last   string `json:"last_update"`
		} `json:"consensus_thread_status"`
		SendFailures map[string]struct {
			At string `json:"latest_error_timestamp"`
		} `json:"message_send_failures"` // anahtar: eşin uri'si
	} `json:"result"`
}

// qdrantUnreachable düğümün şu an ileti gönderemediği eşleri sayar (saf). Lider ölü eşe
// saniyede birkaç kez denediğinden zaman damgası tazedir; son uzlaşma güncellemesinden bir
// dakikadan eski kayıt (ör. liderliği bırakmış düğümde kalan) sayılmaz. İki damga da aynı
// düğümün saatidir.
func qdrantUnreachable(cl qdrantCluster) int {
	var now time.Time
	if cl.Result.Consensus != nil {
		now, _ = time.Parse(time.RFC3339Nano, cl.Result.Consensus.Last)
	}
	n := 0
	for _, raw := range cl.Result.Peers {
		var p struct {
			URI string `json:"uri"`
		}
		if json.Unmarshal(raw, &p) != nil || p.URI == "" {
			continue
		}
		for uri, f := range cl.Result.SendFailures {
			if strings.TrimRight(uri, "/") != strings.TrimRight(p.URI, "/") {
				continue
			}
			at, err := time.Parse(time.RFC3339Nano, f.At)
			if err != nil || now.IsZero() || now.Sub(at) <= time.Minute {
				n++
			}
			break
		}
	}
	return n
}

// qdrantClusterVerdict /cluster yanıtını değerlendirir (saf).
func qdrantClusterVerdict(c QdrantConfig, cl qdrantCluster) (bool, string, int) {
	r := cl.Result
	switch r.Status {
	case "disabled":
		if c.MinPeers > 1 {
			return false, "Qdrant dağıtık kip kapalı (tek düğüm)", 1
		}
		return true, "", 1
	case "enabled":
	default:
		return false, "Qdrant küme durumu okunamadı", 0
	}
	if r.RaftInfo == nil || r.RaftInfo.Leader == nil || *r.RaftInfo.Leader == 0 {
		return false, "Qdrant raft lideri yok", len(r.Peers)
	}
	if r.Consensus != nil && r.Consensus.Status != "" && r.Consensus.Status != "working" {
		if r.Consensus.Err != "" {
			return false, fmt.Sprintf("Qdrant uzlaşma durumu %s: %s", r.Consensus.Status, truncate(r.Consensus.Err, 160)), len(r.Peers)
		}
		return false, fmt.Sprintf("Qdrant uzlaşma durumu %s", r.Consensus.Status), len(r.Peers)
	}
	if c.MinPeers > 0 && len(r.Peers) < c.MinPeers {
		return false, fmt.Sprintf("Qdrant eş sayısı %d, en az %d", len(r.Peers), c.MinPeers), len(r.Peers)
	}
	if dead := qdrantUnreachable(cl); c.MinPeers > 0 && len(r.Peers)-dead < c.MinPeers {
		return false, fmt.Sprintf("Qdrant ulaşılabilen eş sayısı %d, en az %d (%d eşe ulaşılamıyor)", len(r.Peers)-dead, c.MinPeers, dead), len(r.Peers)
	}
	return true, "", len(r.Peers)
}

type qdrantCollection struct {
	Result struct {
		Status    string          `json:"status"`
		Optimizer json.RawMessage `json:"optimizer_status"`
	} `json:"result"`
}

// qdrantCollectionProblem koleksiyon yanıtındaki sorunu döndürür (saf), yoksa "".
func qdrantCollectionProblem(name string, col qdrantCollection) string {
	var oe struct {
		Error string `json:"error"`
	}
	if len(col.Result.Optimizer) > 0 && json.Unmarshal(col.Result.Optimizer, &oe) == nil && oe.Error != "" {
		return fmt.Sprintf("koleksiyon %s iyileştirici hatası: %s", name, truncate(oe.Error, 120))
	}
	switch col.Result.Status {
	case "green", "yellow", "grey":
		return ""
	case "":
		return fmt.Sprintf("koleksiyon %s durumu okunamadı", name)
	}
	return fmt.Sprintf("koleksiyon %s durumu %s", name, col.Result.Status)
}

func (qdrantChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c QdrantConfig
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
	get := func(path string) (int, []byte, *Result) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return 0, nil, &r
		}
		if c.APIKey != "" {
			req.Header.Set("api-key", c.APIKey)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := fail(describeErr(ctx, err))
			return 0, nil, &r
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err != nil {
			r := fail(describeErr(ctx, err))
			return 0, nil, &r
		}
		code := resp.StatusCode
		switch {
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			r := fail(fmt.Sprintf("Qdrant erişimi reddetti (HTTP %d): API anahtarını denetleyin", code))
			return 0, nil, &r
		case code >= 300 && code < 400:
			r := fail(fmt.Sprintf("Qdrant yönlendirdi (HTTP %d): adresi denetleyin", code))
			return 0, nil, &r
		}
		return code, b, nil
	}
	code, body, r := get("/readyz")
	if r != nil {
		return *r
	}
	switch {
	case code == http.StatusServiceUnavailable:
		return fail("Qdrant hazır değil (HTTP 503)")
	case code == http.StatusNotFound:
		return fail("Qdrant /readyz bulunamadı (HTTP 404): REST portunu (varsayılan 6333) ve sürümü (1.5+) denetleyin")
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Qdrant yanıtı HTTP %d", code))
	}
	code, body, r = get("/cluster")
	if r != nil {
		return *r
	}
	if code != http.StatusOK {
		return fail(fmt.Sprintf("Qdrant /cluster yanıtı HTTP %d", code))
	}
	var cl qdrantCluster
	if json.Unmarshal(body, &cl) != nil {
		return fail("Qdrant küme durumu okunamadı")
	}
	ok, msg, peers := qdrantClusterVerdict(c, cl)
	if !ok {
		return fail(msg)
	}
	cols := bsTubes(c.Collections)
	var bad []string
	for _, name := range cols {
		code, body, r := get("/collections/" + url.PathEscape(name))
		if r != nil {
			return *r
		}
		if code == http.StatusNotFound {
			bad = append(bad, fmt.Sprintf("koleksiyon %s bulunamadı", name))
			continue
		}
		if code != http.StatusOK {
			bad = append(bad, fmt.Sprintf("koleksiyon %s yanıtı HTTP %d", name, code))
			continue
		}
		var col qdrantCollection
		if json.Unmarshal(body, &col) != nil {
			bad = append(bad, fmt.Sprintf("koleksiyon %s durumu okunamadı", name))
			continue
		}
		if p := qdrantCollectionProblem(name, col); p != "" {
			bad = append(bad, p)
		}
	}
	if len(bad) > 0 {
		if len(bad) > 5 {
			bad = append(bad[:5], fmt.Sprintf("+%d", len(bad)-5))
		}
		return fail("Qdrant: " + strings.Join(bad, "; "))
	}
	msg = "Qdrant hazır"
	if cl.Result.Status == "enabled" {
		msg = fmt.Sprintf("Qdrant hazır: %d eş, lider var", peers)
		if dead := qdrantUnreachable(cl); dead > 0 {
			msg += fmt.Sprintf(", %d eşe ulaşılamıyor", dead)
		}
	}
	if len(cols) > 0 {
		msg += fmt.Sprintf(", %d koleksiyon sağlıklı", len(cols))
	}
	return Result{Up: true, PingMs: time.Since(start).Milliseconds(), Message: msg}
}
