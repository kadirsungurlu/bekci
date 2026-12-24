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

// Hadoop HDFS NameNode izleyicisi: NameNode web arayüzünün /jmx ucu
// (Hadoop 3 varsayılan port 9870, Hadoop 2'de 50070). Üç MBean okunur:
// NameNodeStatus (HA durumu), FSNamesystemState (güvenli kip, DataNode
// sayıları, kapasite) ve FSNamesystem (kayıp blok). Yedek NameNode
// (standby) yalnız allow_standby ile çalışıyor sayılır; güvenli kip
// (safeMode) her zaman çalışmıyor sayılır (yazma kapalıdır).

const hdfsJMXPath = "/jmx"

type HDFSConfig struct {
	URL          string `json:"url"` // ör. http://10.0.0.5:9870
	MinLive      int    `json:"min_live,omitempty"`
	MaxDead      int    `json:"max_dead,omitempty"`
	MaxMissing   int    `json:"max_missing,omitempty"`
	MaxUsedPct   int    `json:"max_used_pct,omitempty"`
	AllowStandby bool   `json:"allow_standby,omitempty"`
	Username     string `json:"username,omitempty"`
	Password     string `json:"password,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type hdfsChecker struct{}

func init() { Register("hdfs", hdfsChecker{}) }

func (hdfsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c HDFSConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Tarayıcıdan kopyalanan NameNode arayüzü adresi (dfshealth.html#tab-overview vb.) köke iner.
	c.URL = panoKoku(c.URL, "dfshealth.html", "explorer.html", "datanode.html", "index.html", "jmx", "logs", "conf", "stacks", "startupprogress")
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("HDFS NameNode adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("HDFS NameNode adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("HDFS NameNode adresinde sorgu ya da kimlik olmamalı")
	}
	if c.MinLive < 0 || c.MinLive > 100000 {
		return nil, invalid("DataNode sınırı 0-100000 arasında olmalı")
	}
	if c.MaxDead < 0 || c.MaxDead > 100000 {
		return nil, invalid("Ölü DataNode sınırı 0-100000 arasında olmalı")
	}
	if c.MaxMissing < 0 || c.MaxMissing > 1000000000 {
		return nil, invalid("Kayıp blok sınırı 0 ya da daha büyük olmalı")
	}
	if c.MaxUsedPct < 0 || c.MaxUsedPct > 100 {
		return nil, invalid("Doluluk sınırı 0-100 arasında olmalı")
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

func (hdfsChecker) Target(raw json.RawMessage) string {
	var c HDFSConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// hdfsState üç MBean'in gereken alanları (sayılar JSON'da tam sayıdır).
type hdfsState struct {
	HAState       string // NameNodeStatus.State: active, standby, initializing
	FSState       string // FSNamesystemState.FSState: Operational, safeMode
	Live, Dead    int64
	DecomDead     int64
	Stale         int64
	CapTotal      int64
	CapUsed       int64
	CapRemaining  int64
	HasRemaining  bool
	Missing       int64
	HasMissing    bool
	HasStatusBean bool
}

type hdfsBeans struct {
	Beans []map[string]any `json:"beans"`
}

func hdfsInt(m map[string]any, k string) (int64, bool) {
	v, ok := m[k].(float64)
	return int64(v), ok
}

func (hdfsChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c HDFSConfig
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
	get := func(bean string) (map[string]any, *Result) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+hdfsJMXPath+"?qry="+url.QueryEscape("Hadoop:service=NameNode,name="+bean), nil)
		if err != nil {
			r := down(err.Error())
			return nil, &r
		}
		req.Header.Set("Accept", "application/json")
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = time.Since(start).Milliseconds()
			return nil, &r
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		ping := time.Since(start).Milliseconds()
		if err != nil {
			return nil, &Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("HDFS yetki reddi (HTTP %d): kullanıcı adı ve parolayı denetleyin (Kerberos/SPNEGO desteklenmez)", resp.StatusCode)}
		}
		var b hdfsBeans
		if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &b) != nil || b.Beans == nil {
			return nil, &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt HDFS NameNode /jmx ucu gibi görünmüyor (HTTP %d)", resp.StatusCode)}
		}
		if len(b.Beans) == 0 {
			return nil, nil
		}
		return b.Beans[0], nil
	}
	var s hdfsState
	st, r := get("NameNodeStatus")
	if r != nil {
		return *r
	}
	if st != nil {
		s.HasStatusBean = true
		s.HAState, _ = st["State"].(string)
	}
	fs, r := get("FSNamesystemState")
	if r != nil {
		return *r
	}
	if fs == nil {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "Yanıtta FSNamesystemState yok: adres bir HDFS NameNode değil"}
	}
	s.FSState, _ = fs["FSState"].(string)
	s.Live, _ = hdfsInt(fs, "NumLiveDataNodes")
	s.Dead, _ = hdfsInt(fs, "NumDeadDataNodes")
	s.DecomDead, _ = hdfsInt(fs, "NumDecomDeadDataNodes")
	s.Stale, _ = hdfsInt(fs, "NumStaleDataNodes")
	s.CapTotal, _ = hdfsInt(fs, "CapacityTotal")
	s.CapUsed, _ = hdfsInt(fs, "CapacityUsed")
	s.CapRemaining, s.HasRemaining = hdfsInt(fs, "CapacityRemaining")
	if ns, r := get("FSNamesystem"); r != nil {
		return *r
	} else if ns != nil {
		s.Missing, s.HasMissing = hdfsInt(ns, "MissingBlocks")
	}
	return hdfsVerdict(c, s, time.Since(start).Milliseconds())
}

// hdfsVerdict NameNode durumunu değerlendirir (saf).
func hdfsVerdict(c HDFSConfig, s hdfsState, ping int64) Result {
	ha := strings.ToLower(s.HAState)
	if ha == "standby" || ha == "observer" {
		if c.AllowStandby {
			return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("HDFS NameNode yedekte (%s)", ha)}
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("HDFS NameNode yedekte (%s): HA kurulumunda yedek NameNode için 'Yedek NameNode kabul' seçeneğini açın", ha)}
	}
	if ha != "" && ha != "active" {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("HDFS NameNode durumu %s", ha)}
	}
	var bad []string
	if strings.EqualFold(s.FSState, "safeMode") {
		bad = append(bad, "güvenli kipte (yazma kapalı)")
	}
	// Hiç canlı DataNode yoksa HDFS veri saklayamaz: sınırlardan bağımsız düşer
	// (SAĞLAM-40f: max_dead/max_missing gevşekken "0 canlı DataNode" yeşildi).
	if s.Live == 0 {
		bad = append(bad, "hiç canlı DataNode yok")
	} else if c.MinLive > 0 && s.Live < int64(c.MinLive) {
		bad = append(bad, fmt.Sprintf("%d canlı DataNode (en az %d)", s.Live, c.MinLive))
	}
	dead := s.Dead - s.DecomDead
	if dead < 0 {
		dead = 0
	}
	if dead > int64(c.MaxDead) {
		bad = append(bad, fmt.Sprintf("%d ölü DataNode (sınır %d)", dead, c.MaxDead))
	}
	if s.HasMissing && s.Missing > int64(c.MaxMissing) {
		bad = append(bad, fmt.Sprintf("%d kayıp blok (sınır %d)", s.Missing, c.MaxMissing))
	}
	// Doluluk kalan alandan hesaplanır: aynı diskteki HDFS dışı veri (Non DFS Used)
	// da yazmayı durdurur; yalnız CapacityUsed disk dolarken %0 gösterirdi
	// (SAĞLAM-40f, gerçek kurulumda disk %85 doluyken "DFS doluluğu %0.0").
	pct, dfs := 0.0, 0.0
	if s.CapTotal > 0 {
		dfs = float64(s.CapUsed) * 100 / float64(s.CapTotal)
		pct = dfs
		if s.HasRemaining && s.CapRemaining <= s.CapTotal {
			pct = float64(s.CapTotal-s.CapRemaining) * 100 / float64(s.CapTotal)
		}
	}
	split := s.HasRemaining && s.CapTotal > 0
	if c.MaxUsedPct > 0 && pct > float64(c.MaxUsedPct) {
		if split {
			bad = append(bad, fmt.Sprintf("disk doluluğu %%%.1f (DFS %%%.1f, sınır %%%d)", pct, dfs, c.MaxUsedPct))
		} else {
			bad = append(bad, fmt.Sprintf("DFS doluluğu %%%.1f (sınır %%%d)", pct, c.MaxUsedPct))
		}
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "HDFS sağlıksız: " + strings.Join(bad, ", ")}
	}
	msg := fmt.Sprintf("HDFS sağlıklı: %d canlı DataNode, DFS doluluğu %%%.1f", s.Live, pct)
	if split {
		msg = fmt.Sprintf("HDFS sağlıklı: %d canlı DataNode, disk doluluğu %%%.1f (DFS %%%.1f)", s.Live, pct, dfs)
	}
	if dead > 0 {
		msg += fmt.Sprintf(", %d ölü DataNode", dead)
	}
	if s.Stale > 0 {
		msg += fmt.Sprintf(", %d bayat DataNode", s.Stale)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
