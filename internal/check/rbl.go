package check

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
	"github.com/miekg/dns"
)

// RBL (DNS kara liste) izleyicisi: hedef IP'nin (ya da alan adının A ve MX
// IP'lerinin) DNSBL bölgelerinde listelenip listelenmediğine bakar. Sorgu
// ters çevrilmiş IP + bölge adının A kaydıdır; 127.0.0.0/8 içinde yanıt
// "listede" demektir (127.255.255.0/24 Spamhaus'un hata yanıtlarıdır: açık
// çözücü, kota; listede sayılmaz, sorgulanamadı sayılır). Bazı çözücüler
// (ör. 8.8.8.8) engellenen listeye düz NXDOMAIN döner ve bu "temiz" gibi
// görünür; bu yüzden her listeye RFC 5782 test adresi 127.0.0.2 de sorulur,
// onu listelemeyen liste sorgulanamadı sayılır.

// RBLMinInterval RBL izleyicisinin en kısa kontrol aralığı (saniye); liste
// işletmecileri sık sorguyu engeller.
const RBLMinInterval = 3600

// DefaultRBLs varsayılan liste. Eklenmeyenler: SORBS (2024'te kapandı),
// ix.dnsbl.manitu.net ve db.wpbl.info (2026-12'de ad sunucuları yanıt vermiyor).
var DefaultRBLs = []string{
	"zen.spamhaus.org",
	"bl.spamcop.net",
	"b.barracudacentral.org",
	"dnsbl.dronebl.org",
	"psbl.surriel.com",
	"bl.mailspike.net",
	"dnsbl-1.uceprotect.net",
	"all.s5h.net",
	"bl.blocklist.de",
	"truncate.gbudb.net",
	"dnsbl.spfbl.net",
	"bl.0spam.org",
	"rbl.interserver.net",
	"spam.dnsbl.anonmails.de",
}

const (
	rblMaxLists = 50
	rblMaxIPs   = 10
	rblWorkers  = 16
	rblTestIP   = "127.0.0.2" // RFC 5782 5: her IPv4 listesi bunu listeler
	dnsTryWait  = 2 * time.Second
	dnsTries    = 3
)

type RBLConfig struct {
	Host   string `json:"host"`   // IP ya da alan adı
	Lists  string `json:"lists"`  // satır/virgül ayrımlı bölgeler; boşsa varsayılan liste
	Server string `json:"server"` // DNS çözücü; boşsa sistem çözücüsü
	Port   int    `json:"port"`
}

type rblChecker struct{}

func init() { Register("rbl", rblChecker{}) }

func parseRBLLists(s string) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == '\n' || r == ',' || r == ' ' || r == '\r' || r == '\t' || r == ';' }) {
		f = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(f), "."))
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	return out
}

func (rblChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c RBLConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSuffix(strings.TrimSpace(c.Host), ".")
	if c.Host == "" {
		return nil, invalid("IP adresi ya da alan adı gerekli")
	}
	if ip, err := netip.ParseAddr(c.Host); err == nil {
		c.Host = ip.Unmap().String()
	} else if _, ok := dns.IsDomainName(c.Host); !ok || strings.ContainsAny(c.Host, "/:@ ") {
		return nil, invalid("Geçersiz IP adresi ya da alan adı: %s", c.Host)
	}
	lists := parseRBLLists(c.Lists)
	if len(lists) > rblMaxLists {
		return nil, invalid("En çok %d liste girilebilir", rblMaxLists)
	}
	for _, l := range lists {
		if _, ok := dns.IsDomainName(l); !ok || !strings.Contains(l, ".") {
			return nil, invalid("Geçersiz liste adı: %s", l)
		}
	}
	c.Lists = strings.Join(lists, "\n")
	c.Server = strings.TrimSpace(c.Server)
	if c.Port == 0 {
		c.Port = 53
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	return encode(c), nil
}

func (rblChecker) Target(raw json.RawMessage) string {
	var c RBLConfig
	json.Unmarshal(raw, &c)
	n := len(parseRBLLists(c.Lists))
	if n == 0 {
		n = len(DefaultRBLs)
	}
	return fmt.Sprintf("%s (%d RBL)", c.Host, n)
}

// rblResolver çözücü adresi; boşsa /etc/resolv.conf, o da yoksa 1.1.1.1.
// (Açık çözücüler Spamhaus gibi listelerde hata yanıtı alır; bu durumda
// liste "sorgulanamadı" olarak raporlanır.)
var rblSystemResolver = func() string {
	if cc, err := dns.ClientConfigFromFile("/etc/resolv.conf"); err == nil && len(cc.Servers) > 0 {
		return net.JoinHostPort(cc.Servers[0], cc.Port)
	}
	return "1.1.1.1:53"
}

type rblQuery struct {
	addr    string
	timeout time.Duration
}

func dnsTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// ask tek bir A/AAAA/MX sorgusu yapar; NXDOMAIN boş yanıt ve nil hata döner.
func (q rblQuery) ask(ctx context.Context, name string, qtype uint16) ([]dns.RR, error) {
	msg := new(dns.Msg)
	msg.SetQuestion(dns.Fqdn(name), qtype)
	msg.RecursionDesired = true
	// UDP'de tek paket kaybı sonucu bozmasın: kısa bekleme ile yeniden denenir.
	wait := min(q.timeout, dnsTryWait)
	cl := &dns.Client{Net: "udp", Timeout: wait, Dialer: netguard.Dialer(net.Dialer{Timeout: wait})}
	var in *dns.Msg
	var err error
	for range dnsTries {
		in, _, err = cl.ExchangeContext(ctx, msg, q.addr)
		if err == nil || ctx.Err() != nil || !dnsTimeout(err) {
			break
		}
	}
	if err == nil && in.Truncated {
		tcp := &dns.Client{Net: "tcp", Timeout: q.timeout, Dialer: netguard.Dialer(net.Dialer{Timeout: q.timeout})}
		in, _, err = tcp.ExchangeContext(ctx, msg, q.addr)
	}
	if err != nil {
		return nil, err
	}
	switch in.Rcode {
	case dns.RcodeSuccess:
		return in.Answer, nil
	case dns.RcodeNameError:
		return nil, nil
	}
	return nil, fmt.Errorf("DNS yanıtı: %s", dns.RcodeToString[in.Rcode])
}

// rblTargets hedefin denetlenecek IP'leri: IP ise kendisi, alan adıysa A
// kayıtları + MX sunucularının A kayıtları (en çok rblMaxIPs). IPv6
// adresleri atlanır (DNSBL'lerin çoğu yalnız IPv4).
func (q rblQuery) targets(ctx context.Context, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		if !ip.Is4() {
			return nil, invalid("Yalnız IPv4 adresleri denetlenebilir")
		}
		return []netip.Addr{ip}, nil
	}
	seen := map[netip.Addr]bool{}
	var out []netip.Addr
	addA := func(name string) error {
		rrs, err := q.ask(ctx, name, dns.TypeA)
		for _, rr := range rrs {
			if a, ok := rr.(*dns.A); ok {
				if ip, ok := netip.AddrFromSlice(a.A.To4()); ok && !seen[ip] && len(out) < rblMaxIPs {
					seen[ip] = true
					out = append(out, ip)
				}
			}
		}
		return err
	}
	errA := addA(host)
	mx, errMX := q.ask(ctx, host, dns.TypeMX)
	for _, rr := range mx {
		if m, ok := rr.(*dns.MX); ok && m.Mx != "." {
			addA(strings.TrimSuffix(m.Mx, "."))
		}
	}
	if len(out) == 0 {
		if errA != nil {
			return nil, errA
		}
		if errMX != nil {
			return nil, errMX
		}
		return nil, fmt.Errorf("%s için A ya da MX kaydı bulunamadı", host)
	}
	return out, nil
}

func reverseIPv4(ip netip.Addr) string {
	b := ip.As4()
	return fmt.Sprintf("%d.%d.%d.%d", b[3], b[2], b[1], b[0])
}

// rblVerdict yanıt kayıtlarını yorumlar: listed, hata (sorgulanamadı).
func rblVerdict(rrs []dns.RR) (listed bool, errCode string) {
	for _, rr := range rrs {
		a, ok := rr.(*dns.A)
		if !ok {
			continue
		}
		ip, ok := netip.AddrFromSlice(a.A.To4())
		if !ok || ip.As4()[0] != 127 {
			continue
		}
		b := ip.As4()
		if b[1] == 255 && b[2] == 255 {
			errCode = ip.String()
			continue
		}
		listed = true
	}
	if listed {
		errCode = ""
	}
	return
}

func (rblChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c RBLConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	lists := parseRBLLists(c.Lists)
	if len(lists) == 0 {
		lists = DefaultRBLs
	}
	addr := rblSystemResolver()
	if c.Server != "" {
		addr = net.JoinHostPort(c.Server, strconv.Itoa(c.Port))
	}
	timeout := 10 * time.Second
	if dl, ok := ctx.Deadline(); ok {
		timeout = min(timeout, time.Until(dl))
	}
	q := rblQuery{addr: addr, timeout: timeout}
	start := time.Now()
	ips, err := q.targets(ctx, c.Host)
	if err != nil {
		return down(describeErr(ctx, err))
	}

	var (
		mu     sync.Mutex
		listed = map[string][]string{} // ip -> listeler
		failed = map[string]bool{}
		wg     sync.WaitGroup
		slots  = make(chan struct{}, rblWorkers)
	)
	// lookup sorguyu yapar; yanıt vermeyen liste için stop döner.
	lookup := func(ip netip.Addr, list string) (hit, bad, stop bool) {
		rrs, err := q.ask(ctx, reverseIPv4(ip)+"."+list, dns.TypeA)
		hit, code := rblVerdict(rrs)
		return hit, err != nil || code != "", err != nil && dnsTimeout(err)
	}
	for _, l := range lists {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			anyBad, stop := false, false
			var hits []string
			for _, ip := range ips {
				var hit, bad bool
				if hit, bad, stop = lookup(ip, l); hit {
					hits = append(hits, ip.String())
				}
				anyBad = anyBad || bad
				if stop {
					break
				}
			}
			// Gerçek bir bulgu listenin çalıştığını zaten kanıtlar.
			if !anyBad && len(hits) == 0 {
				hit, _, _ := lookup(netip.MustParseAddr(rblTestIP), l)
				anyBad = !hit
			}
			mu.Lock()
			defer mu.Unlock()
			for _, ip := range hits {
				listed[ip] = append(listed[ip], l)
			}
			if anyBad {
				failed[l] = true
			}
		}()
	}
	wg.Wait()

	ms := max(time.Since(start).Milliseconds(), 1)
	ipStrs := make([]string, len(ips))
	for i, ip := range ips {
		ipStrs[i] = ip.String()
	}
	var failList []string
	for l := range failed {
		failList = append(failList, l)
	}
	sort.Strings(failList)
	if len(listed) > 0 {
		var parts []string
		for _, ip := range ipStrs {
			if ls := listed[ip]; len(ls) > 0 {
				sort.Strings(ls)
				parts = append(parts, ip+": "+strings.Join(ls, ", "))
			}
		}
		return Result{Up: false, PingMs: ms, Message: fmt.Sprintf("Kara listede: %s", truncate(strings.Join(parts, "; "), 400))}
	}
	if len(failList) == len(lists) {
		return down("Hiçbir liste sorgulanamadı (çözücü engelleniyor olabilir)")
	}
	if len(failList) > 0 {
		return Result{Up: true, PingMs: ms, Message: fmt.Sprintf("Listede değil (%d IP, %d liste); sorgulanamayan: %s", len(ips), len(lists)-len(failList), truncate(strings.Join(failList, ", "), 300))}
	}
	return Result{Up: true, PingMs: ms, Message: fmt.Sprintf("Listede değil (%d IP, %d liste)", len(ips), len(lists))}
}
