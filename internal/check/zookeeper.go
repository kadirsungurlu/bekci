package check

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// ZooKeeper izleyicisi (ÜRÜN-167): dört harfli komutlar (4lw).
//   - önce "mntr" (zk_server_state, zk_outstanding_requests, zk_synced_followers),
//     beyaz listede değilse "srvr" (Mode, Outstanding; 3.5+ varsayılan listede yalnız srvr var),
//   - yanıt gelmezse, protokole uymazsa ya da sunucu istek kabul etmiyorsa çalışmıyor,
//   - mode: "leader" / "follower" / "standalone" verilirse durum farklıysa çalışmıyor
//     ("follower" observer'ı da kabul eder),
//   - max_outstanding > 0: bekleyen istek sayısı bunu aşarsa,
//   - min_followers > 0: lider ise eşitlenmiş takipçi sayısı bunun altındaysa (yalnız mntr ile).
// Her komut ayrı bağlantıdır: ZooKeeper yanıttan sonra bağlantıyı kapatır.

type ZooKeeperConfig struct {
	Host           string `json:"host"`
	Port           int    `json:"port"`
	Mode           string `json:"mode,omitempty"`
	MaxOutstanding int    `json:"max_outstanding,omitempty"`
	MinFollowers   int    `json:"min_followers,omitempty"`
}

type zookeeperChecker struct{}

func init() { Register("zookeeper", zookeeperChecker{}) }

func (zookeeperChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ZooKeeperConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	if c.Port == 0 {
		c.Port = 2181
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	c.Mode = strings.ToLower(strings.TrimSpace(c.Mode))
	switch c.Mode {
	case "", "leader", "follower", "standalone":
	default:
		return nil, invalid("Beklenen rol leader, follower ya da standalone olmalı")
	}
	if c.MaxOutstanding < 0 || c.MaxOutstanding > 10000000 {
		return nil, invalid("Bekleyen istek sınırı 0-10000000 arasında olmalı")
	}
	if c.MinFollowers < 0 || c.MinFollowers > 100 {
		return nil, invalid("Takipçi sayısı 0-100 arasında olmalı")
	}
	return encode(c), nil
}

func (zookeeperChecker) Target(raw json.RawMessage) string {
	var c ZooKeeperConfig
	json.Unmarshal(raw, &c)
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// zkCmd tek komut gönderir, bağlantı kapanana kadar (en çok 64 KB) okur.
func zkCmd(ctx context.Context, addr, cmd string) (string, error) {
	conn, err := netguard.DialContext(ctx, "tcp", addr)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	if _, err := conn.Write([]byte(cmd)); err != nil {
		return "", err
	}
	b, err := io.ReadAll(io.LimitReader(conn, 64<<10))
	if err != nil && len(b) == 0 {
		return "", err
	}
	return string(b), nil
}

// zkStat ortak görünüm: mntr ya da srvr çıktısından.
type zkStat struct {
	version     string
	state       string // leader, follower, observer, standalone
	outstanding int64
	followers   int64 // -1: bilinmiyor
	src         string
}

func zkNotWhitelisted(s string) bool { return strings.Contains(s, "not in the whitelist") }
func zkNotServing(s string) bool     { return strings.Contains(s, "not currently serving") }

// parseZkMntr "zk_ad<TAB>değer" satırları.
func parseZkMntr(s string) (zkStat, bool) {
	st := zkStat{followers: -1, src: "mntr"}
	ok := false
	for _, line := range strings.Split(s, "\n") {
		k, v, found := strings.Cut(strings.TrimRight(line, "\r"), "\t")
		if !found {
			continue
		}
		v = strings.TrimSpace(v)
		switch k {
		case "zk_version":
			st.version, ok = v, true
		case "zk_server_state":
			st.state, ok = strings.ToLower(v), true
		case "zk_outstanding_requests":
			st.outstanding, _ = strconv.ParseInt(v, 10, 64)
		case "zk_synced_followers":
			st.followers, _ = strconv.ParseInt(v, 10, 64)
		}
	}
	return st, ok && st.state != ""
}

// parseZkSrvr "Ad: değer" satırları.
func parseZkSrvr(s string) (zkStat, bool) {
	st := zkStat{followers: -1, src: "srvr"}
	for _, line := range strings.Split(s, "\n") {
		k, v, found := strings.Cut(strings.TrimRight(line, "\r"), ":")
		if !found {
			continue
		}
		v = strings.TrimSpace(v)
		switch k {
		case "Zookeeper version":
			st.version = v
		case "Mode":
			st.state = strings.ToLower(v)
		case "Outstanding":
			st.outstanding, _ = strconv.ParseInt(v, 10, 64)
		}
	}
	return st, st.state != ""
}

func (zookeeperChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ZooKeeperConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	start := time.Now()
	out, err := zkCmd(ctx, addr, "mntr")
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if zkNotWhitelisted(out) {
		if out, err = zkCmd(ctx, addr, "srvr"); err != nil {
			return down(describeErr(ctx, err))
		}
	}
	ping := msSince(start)
	if zkNotServing(out) {
		return Result{Up: false, PingMs: ping, Message: "ZooKeeper istek kabul etmiyor (kümede çoğunluk yok)"}
	}
	if zkNotWhitelisted(out) {
		return Result{Up: false, PingMs: ping, Message: "mntr ve srvr komutları izinli değil (4lw.commands.whitelist)"}
	}
	st, ok := parseZkMntr(out)
	if !ok {
		st, ok = parseZkSrvr(out)
	}
	if !ok {
		return Result{Up: false, PingMs: ping, Message: "Yanıt ZooKeeper protokolüne uymuyor"}
	}
	return zkVerdict(c, st, ping)
}

func zkVerdict(c ZooKeeperConfig, st zkStat, ping int64) Result {
	ver := st.version
	if i := strings.IndexAny(ver, "-,"); i > 0 {
		ver = ver[:i]
	}
	if ver == "" {
		ver = "?"
	}
	if c.Mode != "" && st.state != c.Mode && !(c.Mode == "follower" && st.state == "observer") {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Rol %s, beklenen %s", st.state, c.Mode)}
	}
	if c.MaxOutstanding > 0 && st.outstanding > int64(c.MaxOutstanding) {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%d bekleyen istek, sınır %d", st.outstanding, c.MaxOutstanding)}
	}
	if c.MinFollowers > 0 && st.state == "leader" {
		if st.followers < 0 {
			return Result{Up: false, PingMs: ping, Message: "Takipçi sayısı için mntr komutu izinli olmalı (4lw.commands.whitelist)"}
		}
		if st.followers < int64(c.MinFollowers) {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Eşitlenmiş takipçi %d, en az %d gerekli", st.followers, c.MinFollowers)}
		}
	}
	if st.state == "leader" && st.followers >= 0 {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("ZooKeeper %s %s: %d takipçi, %d bekleyen istek", ver, st.state, st.followers, st.outstanding)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("ZooKeeper %s %s: %d bekleyen istek", ver, st.state, st.outstanding)}
}
