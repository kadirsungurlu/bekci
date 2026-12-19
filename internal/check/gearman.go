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

// Gearman izleyicisi (ÜRÜN-263): gearmand yönetim (admin) metin protokolü.
//   - "version" (OK <sürüm>) ve "status" (işlev\ttoplam\tçalışan\tişçi, "." ile biter),
//   - işlev listesi boşsa tüm işlevler; işçisi olmayan işlevde bekleyen iş varsa
//     (min_workers > 0) çalışmıyor sayılır,
//   - işlev listesi doluysa her işlev aranır; yoksa, işçi sayısı min_workers
//     altındaysa ya da bekleyen iş (toplam - çalışan) queue_limit'e ulaşırsa
//     çalışmıyor sayılır; listesizde queue_limit tüm işlevlerin toplamına uygulanır.
// Gearman yönetim protokolü kimlik doğrulamasızdır; bağlantı kapatılarak bitirilir.

type GearmanConfig struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Functions  string `json:"functions,omitempty"`
	QueueLimit int64  `json:"queue_limit,omitempty"`
	MinWorkers int64  `json:"min_workers,omitempty"`
}

type gearmanChecker struct{}

func init() { Register("gearman", gearmanChecker{}) }

// İşlev adı: boşluk, sekme ve virgül içermeyen yazdırılabilir karakterler, en çok 200.
var gmFuncRe = regexp.MustCompile(`^[!-+\--~]{1,200}$`)

func gmFunctions(s string) []string { return bsTubes(s) }

func (gearmanChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c GearmanConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	if c.Port == 0 {
		c.Port = 4730
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	fns := gmFunctions(c.Functions)
	if len(fns) > 50 {
		return nil, invalid("En çok 50 işlev adı girilebilir")
	}
	for _, f := range fns {
		if !gmFuncRe.MatchString(f) {
			return nil, invalid("Geçersiz işlev adı: %s", f)
		}
	}
	c.Functions = strings.Join(fns, ",")
	if c.QueueLimit < 0 || c.QueueLimit > 1000000000 {
		return nil, invalid("Bekleyen iş sınırı 0-1000000000 arasında olmalı")
	}
	if c.MinWorkers < 0 || c.MinWorkers > 100000 {
		return nil, invalid("En az işçi 0-100000 arasında olmalı")
	}
	return encode(c), nil
}

func (gearmanChecker) Target(raw json.RawMessage) string {
	var c GearmanConfig
	json.Unmarshal(raw, &c)
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

type gmFunc struct {
	name           string
	total, running int64
	workers        int64
}

func (f gmFunc) queued() int64 {
	if q := f.total - f.running; q > 0 {
		return q
	}
	return 0
}

var errGmProto = fmt.Errorf("gm-proto")

// gmStatus "status" yanıtını okur; satırlar sekmeyle ayrılmış 4 alan, son satır ".".
func gmStatus(r *bufio.Reader) ([]gmFunc, error) {
	var out []gmFunc
	for i := 0; ; i++ {
		if i > 10000 {
			return nil, errGmProto
		}
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "." {
			return out, nil
		}
		p := strings.Split(line, "\t")
		if len(p) != 4 {
			return nil, errGmProto
		}
		var n [3]int64
		for j := range n {
			v, err := strconv.ParseInt(strings.TrimSpace(p[j+1]), 10, 64)
			if err != nil || v < 0 {
				return nil, errGmProto
			}
			n[j] = v
		}
		out = append(out, gmFunc{name: p[0], total: n[0], running: n[1], workers: n[2]})
	}
}

func (gearmanChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c GearmanConfig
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
	bad := func(err error) Result {
		if err == errGmProto {
			return Result{Up: false, PingMs: msSince(start), Message: "Yanıt Gearman yönetim protokolüne uymuyor"}
		}
		return down(describeErr(ctx, err))
	}
	if _, err := io.WriteString(conn, "version\n"); err != nil {
		return bad(err)
	}
	line, err := r.ReadString('\n')
	if err != nil {
		return bad(err)
	}
	ping := msSince(start)
	line = strings.TrimRight(line, "\r\n")
	version, ok := strings.CutPrefix(line, "OK ")
	if !ok {
		return bad(errGmProto)
	}
	if _, err := io.WriteString(conn, "status\n"); err != nil {
		return bad(err)
	}
	fns, err := gmStatus(r)
	if err != nil {
		return bad(err)
	}
	return gmVerdict(c, strings.TrimSpace(version), fns, ping)
}

func gmVerdict(c GearmanConfig, version string, all []gmFunc, ping int64) Result {
	if version == "" {
		version = "?"
	}
	fail := func(f string, a ...any) Result {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf(f, a...)}
	}
	var queued, running, workers int64
	if names := gmFunctions(c.Functions); len(names) > 0 {
		by := map[string]gmFunc{}
		for _, f := range all {
			by[f.name] = f
		}
		for _, n := range names {
			f, ok := by[n]
			if !ok {
				return fail("Gearman işlevi bulunamadı: %s (hiç işçi kaydolmamış)", n)
			}
			if c.MinWorkers > 0 && f.workers < c.MinWorkers {
				return fail("Gearman %s: %d işçi (en az %d), %d iş bekliyor", n, f.workers, c.MinWorkers, f.queued())
			}
			if c.QueueLimit > 0 && f.queued() >= c.QueueLimit {
				return fail("Gearman %s: %d iş bekliyor (sınır %d)", n, f.queued(), c.QueueLimit)
			}
			queued, running, workers = queued+f.queued(), running+f.running, workers+f.workers
		}
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Gearman %s, %d işlev: %d bekleyen, %d çalışan iş, %d işçi", version, len(names), queued, running, workers)}
	}
	for _, f := range all {
		if c.MinWorkers > 0 && f.workers == 0 && f.queued() > 0 {
			return fail("Gearman %s: işçi yok, %d iş bekliyor", f.name, f.queued())
		}
		queued, running, workers = queued+f.queued(), running+f.running, workers+f.workers
	}
	if c.QueueLimit > 0 && queued >= c.QueueLimit {
		return fail("Gearman %d iş bekliyor (sınır %d)", queued, c.QueueLimit)
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Gearman %s: %d işlev, %d bekleyen, %d çalışan iş, %d işçi", version, len(all), queued, running, workers)}
}
