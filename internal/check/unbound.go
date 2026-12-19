package check

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Unbound çözümleyici izleyicisi (ÜRÜN-241): remote-control (varsayılan 8953)
// TLS'siz kipte (unbound.conf: control-use-cert: no) "UBCT1 stats_noreset"
// gönderilir; yanıt satır başına "ad=değer", bağlantı sunucu tarafından kapanır.
//   - SERVFAIL oranı num.answer.rcode.SERVFAIL / total.num.queries; rcode sayaçları
//     yalnız extended-statistics: yes ile gelir. Oran iki denetim arasındaki farktan
//     hesaplanır; ilk denetimde ya da yeniden başlamada (time.up geriler) açılıştan
//     beri toplam kullanılır.
//   - istek listesi taşması total.requestlist.exceeded (düşürülen sorgu) iki denetim
//     arasında artarsa down (check_exceeded).
//   - isteğe bağlı max_recursion_ms: total.recursion.time.avg (saniye) sınırı.
// stats_noreset sayaçları sıfırlamaz; unbound-control/Munin gibi başka araçları bozmaz.

type UnboundConfig struct {
	Host           string  `json:"host"`
	Port           int     `json:"port"`
	MaxServfailPct float64 `json:"max_servfail_pct"`
	CheckExceeded  bool    `json:"check_exceeded"`
	MaxRecursionMs int     `json:"max_recursion_ms,omitempty"`
}

type unboundChecker struct{}

func init() { Register("unbound", unboundChecker{}) }

func (unboundChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c UnboundConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	if c.Port == 0 {
		c.Port = 8953
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	if c.MaxServfailPct < 0 || c.MaxServfailPct > 100 {
		return nil, invalid("SERVFAIL oranı sınırı 0-100 arasında olmalı")
	}
	if c.MaxRecursionMs < 0 || c.MaxRecursionMs > 600000 {
		return nil, invalid("Özyineleme süresi sınırı 0-600000 ms arasında olmalı")
	}
	return encode(c), nil
}

func (unboundChecker) Target(raw json.RawMessage) string {
	var c UnboundConfig
	json.Unmarshal(raw, &c)
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

type unboundCounters struct {
	Up                          float64 // time.up (sn)
	Queries, Servfail, Exceeded float64
	HasRcode                    bool
	RecursionAvg                float64 // sn
}

var unboundSeen sync.Map

// unboundParse "ad=değer" satırlarını okur (saf). İlk satır "error ..." ise ileti döner.
func unboundParse(lines []string) (unboundCounters, string, bool) {
	var c unboundCounters
	seen := false
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "error") {
			return c, strings.TrimSpace(strings.TrimPrefix(l, "error")), false
		}
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			continue
		}
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			continue
		}
		switch k {
		case "total.num.queries":
			c.Queries, seen = f, true
		case "num.answer.rcode.SERVFAIL":
			c.Servfail, c.HasRcode = f, true
		case "num.answer.rcode.NOERROR":
			c.HasRcode = true
		case "total.requestlist.exceeded":
			c.Exceeded = f
		case "total.recursion.time.avg":
			c.RecursionAvg = f
		case "time.up":
			c.Up = f
		}
	}
	return c, "", seen
}

func (unboundChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c UnboundConfig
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
	if _, err := io.WriteString(conn, "UBCT1 stats_noreset\n"); err != nil {
		return down(describeErr(ctx, err))
	}
	var lines []string
	sc := bufio.NewScanner(io.LimitReader(conn, 4<<20))
	sc.Buffer(make([]byte, 64<<10), 64<<10)
	for sc.Scan() && len(lines) < 20000 {
		lines = append(lines, sc.Text())
	}
	ping := msSince(start)
	snap, errMsg, ok := unboundParse(lines)
	if errMsg != "" {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Unbound komut hatası: %s", errMsg)}
	}
	if !ok {
		if len(lines) == 0 {
			if err := sc.Err(); err != nil && ctx.Err() != nil {
				return down(describeErr(ctx, err))
			}
			return Result{Up: false, PingMs: ping, Message: "Unbound yanıt vermedi: remote-control TLS'siz olmalı (control-use-cert: no) ve control-interface panelin adresine açık olmalı"}
		}
		return Result{Up: false, PingMs: ping, Message: "Yanıt Unbound remote-control istatistiği gibi görünmüyor"}
	}
	var prev *unboundCounters
	if p, had := unboundSeen.Swap(addr, snap); had {
		pc := p.(unboundCounters)
		prev = &pc
	}
	return unboundVerdict(c, snap, prev, ping)
}

// unboundVerdict sayaçları sınırlarla karşılaştırır (saf). prev önceki denetim;
// yoksa ya da sunucu yeniden başladıysa açılıştan beri toplam kullanılır.
func unboundVerdict(c UnboundConfig, s unboundCounters, prev *unboundCounters, ping int64) Result {
	q, sf, ex := s.Queries, s.Servfail, s.Exceeded
	window := false
	if prev != nil && s.Up >= prev.Up && q >= prev.Queries && sf >= prev.Servfail && ex >= prev.Exceeded {
		q, sf, ex = q-prev.Queries, sf-prev.Servfail, ex-prev.Exceeded
		window = true
	}
	if c.CheckExceeded && ex > 0 {
		if window {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Unbound: son denetimden beri %.0f sorgu istek listesi dolu olduğu için düşürüldü (num-queries-per-thread)", ex)}
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Unbound: açılıştan beri %.0f sorgu istek listesi dolu olduğu için düşürüldü (num-queries-per-thread)", ex)}
	}
	if c.MaxServfailPct > 0 && !s.HasRcode {
		return Result{Up: false, PingMs: ping, Message: "Unbound SERVFAIL sayacı yok: unbound.conf içinde extended-statistics: yes gerekli"}
	}
	pct := -1.0
	if s.HasRcode && q > 0 {
		pct = sf / q * 100
	}
	if c.MaxServfailPct > 0 && pct > c.MaxServfailPct {
		if window {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Unbound: son denetimden beri SERVFAIL %%%.2f (sınır %%%.2f, %.0f/%.0f sorgu)", pct, c.MaxServfailPct, sf, q)}
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Unbound: açılıştan beri SERVFAIL %%%.2f (sınır %%%.2f, %.0f/%.0f sorgu)", pct, c.MaxServfailPct, sf, q)}
	}
	recMs := s.RecursionAvg * 1000
	if c.MaxRecursionMs > 0 && recMs > float64(c.MaxRecursionMs) {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Unbound: ortalama özyineleme süresi %.0f ms (sınır %d ms)", recMs, c.MaxRecursionMs)}
	}
	msg := fmt.Sprintf("Unbound: %.0f sorgu", q)
	if window {
		msg = fmt.Sprintf("Unbound: son denetimden beri %.0f sorgu", q)
	}
	if pct >= 0 {
		msg += "; " + fmt.Sprintf("SERVFAIL %%%.2f", pct)
	}
	if recMs > 0 {
		msg += "; " + fmt.Sprintf("ortalama özyineleme %.0f ms", recMs)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
