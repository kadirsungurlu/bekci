package check

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Beanstalkd izleyicisi (ÜRÜN-191): metin protokolü.
//   - tüp listesi boşsa "stats" (sunucunun tamamı), doluysa her tüp için
//     "stats-tube <ad>"; NOT_FOUND alan tüp çalışmıyor sayılır,
//   - ready_limit > 0: hazır bekleyen iş (current-jobs-ready) bu sayıya ulaşırsa,
//   - buried_limit > 0: gömülü iş (current-jobs-buried) bu sayıya ulaşırsa
//     (1: tek gömülü iş bile) çalışmıyor sayılır; tüplerde her tüp ayrı değerlendirilir.
// Beanstalkd kimlik doğrulamasız çalışır; bağlantı "quit" ile kapatılır.

type BeanstalkdConfig struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Tubes       string `json:"tubes,omitempty"`
	ReadyLimit  int64  `json:"ready_limit,omitempty"`
	BuriedLimit int64  `json:"buried_limit,omitempty"`
}

type beanstalkdChecker struct{}

func init() { Register("beanstalkd", beanstalkdChecker{}) }

// Beanstalkd tüp adı: en çok 200 bayt, harf, rakam ve -+/;.$_() (tire ile başlamaz).
var bsTubeRe = regexp.MustCompile(`^[A-Za-z0-9+/;.$_()][A-Za-z0-9\-+/;.$_()]{0,199}$`)

func bsTubes(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

func (beanstalkdChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c BeanstalkdConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	if c.Port == 0 {
		c.Port = 11300
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	tubes := bsTubes(c.Tubes)
	if len(tubes) > 20 {
		return nil, invalid("En çok 20 tüp adı girilebilir")
	}
	for _, t := range tubes {
		if !bsTubeRe.MatchString(t) {
			return nil, invalid("Geçersiz tüp adı: %s", t)
		}
	}
	c.Tubes = strings.Join(tubes, ",")
	if c.ReadyLimit < 0 || c.ReadyLimit > 1000000000 {
		return nil, invalid("Hazır iş sınırı 0-1000000000 arasında olmalı")
	}
	if c.BuriedLimit < 0 || c.BuriedLimit > 1000000000 {
		return nil, invalid("Gömülü iş sınırı 0-1000000000 arasında olmalı")
	}
	return encode(c), nil
}

func (beanstalkdChecker) Target(raw json.RawMessage) string {
	var c BeanstalkdConfig
	json.Unmarshal(raw, &c)
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

type bsStat struct {
	name    string // tüp adı; sunucu geneli için ""
	version string
	ready   int64
	buried  int64
	res     int64
	drain   bool // boşaltma kipi (SIGUSR1): put reddedilir
}

var errBsNotFound = fmt.Errorf("NOT_FOUND")

// bsCmd tek komut gönderir; "OK <n>" sonrası n baytlık YAML gövdesini döndürür.
func bsCmd(r *bufio.Reader, w io.Writer, cmd string) (string, error) {
	if _, err := io.WriteString(w, cmd+"\r\n"); err != nil {
		return "", err
	}
	line, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "NOT_FOUND" {
		return "", errBsNotFound
	}
	n, ok := strings.CutPrefix(line, "OK ")
	if !ok {
		return "", fmt.Errorf("bs-proto:%s", line)
	}
	size, err := strconv.Atoi(n)
	if err != nil || size < 0 || size > 256<<10 {
		return "", fmt.Errorf("bs-proto:%s", line)
	}
	body := make([]byte, size+2)
	if _, err := io.ReadFull(r, body); err != nil {
		return "", err
	}
	return string(body[:size]), nil
}

// parseBsStats "ad: değer" YAML satırları.
func parseBsStats(s, tube string) (bsStat, bool) {
	st := bsStat{name: tube}
	ok := false
	for _, line := range strings.Split(s, "\n") {
		k, v, found := strings.Cut(strings.TrimSpace(line), ":")
		if !found {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"`)
		n, _ := strconv.ParseInt(v, 10, 64)
		switch k {
		case "version":
			st.version = v
		case "current-jobs-ready":
			st.ready, ok = n, true
		case "current-jobs-buried":
			st.buried = n
		case "current-jobs-reserved":
			st.res = n
		case "draining":
			st.drain = v == "true"
		}
	}
	return st, ok
}

func (beanstalkdChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c BeanstalkdConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	start := time.Now()
	conn, err := netguard.DialContext(ctx, "tcp", addr)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	r := bufio.NewReader(conn)
	protoErr := func(err error) Result {
		if strings.HasPrefix(err.Error(), "bs-proto:") {
			return Result{Up: false, PingMs: msSince(start), Message: "Yanıt Beanstalkd protokolüne uymuyor"}
		}
		return down(describeErr(ctx, err))
	}
	body, err := bsCmd(r, conn, "stats")
	if err != nil {
		return protoErr(err)
	}
	ping := msSince(start)
	glob, ok := parseBsStats(body, "")
	if !ok {
		return Result{Up: false, PingMs: ping, Message: "Yanıt Beanstalkd protokolüne uymuyor"}
	}
	if glob.drain {
		return Result{Up: false, PingMs: ping, Message: "Beanstalkd boşaltma (draining) kipinde: yeni iş kabul etmiyor"}
	}
	stats := []bsStat{glob}
	if tubes := bsTubes(c.Tubes); len(tubes) > 0 {
		stats = stats[:0]
		for _, t := range tubes {
			body, err := bsCmd(r, conn, "stats-tube "+t)
			if err == errBsNotFound {
				return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Beanstalkd tüpü bulunamadı: %s", t)}
			}
			if err != nil {
				return protoErr(err)
			}
			st, ok := parseBsStats(body, t)
			if !ok {
				return Result{Up: false, PingMs: ping, Message: "Yanıt Beanstalkd protokolüne uymuyor"}
			}
			stats = append(stats, st)
		}
	}
	io.WriteString(conn, "quit\r\n")
	return bsVerdict(c, glob.version, stats, ping)
}

func bsVerdict(c BeanstalkdConfig, version string, stats []bsStat, ping int64) Result {
	if version == "" {
		version = "?"
	}
	var ready, buried, res int64
	for _, st := range stats {
		where := ""
		if st.name != "" {
			where = st.name + ": "
		}
		if c.BuriedLimit > 0 && st.buried >= c.BuriedLimit {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Beanstalkd %s%d gömülü iş (sınır %d)", where, st.buried, c.BuriedLimit)}
		}
		if c.ReadyLimit > 0 && st.ready >= c.ReadyLimit {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Beanstalkd %s%d hazır iş bekliyor (sınır %d)", where, st.ready, c.ReadyLimit)}
		}
		ready, buried, res = ready+st.ready, buried+st.buried, res+st.res
	}
	if len(stats) == 1 && stats[0].name == "" {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Beanstalkd %s: %d hazır, %d işlemde, %d gömülü iş", version, ready, res, buried)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Beanstalkd %s, %d tüp: %d hazır, %d işlemde, %d gömülü iş", version, len(stats), ready, res, buried)}
}
