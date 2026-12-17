package check

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/kadirsungurlu/bekci/internal/netguard"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/miekg/dns"
)

type DNSConfig struct {
	Host       string `json:"host"`        // sorgulanacak ad
	Server     string `json:"server"`      // DNS sunucusu
	Port       int    `json:"port"`        // DNS sunucu portu
	RecordType string `json:"record_type"` // A, AAAA, CNAME, MX, NS, TXT, SOA, SRV, CAA, PTR
	Expected   string `json:"expected"`    // boş değilse cevaplardan biri bunu içermeli
	// DNSSEC: sorgu DO + AD ile gider; doğrulayan çözümleyici yanıtı AD
	// olarak işaretlemezse down (ÜRÜN-29). Doğrulamayı çözümleyici yapar.
	DNSSEC bool `json:"dnssec,omitempty"`
	// AllNS: alanın yetkili ad sunucularının hepsine doğrudan sorulur;
	// biri yanıt vermez ya da yanıt kümeleri farklıysa down (ÜRÜN-29).
	AllNS bool `json:"all_ns,omitempty"`
	// ChangeAlert: yanıt kümesi (sıralı değerler) önceki kontrolden farklıysa
	// bir kez content_change bildirimi; durum etkilenmez (ÜRÜN-42).
	ChangeAlert bool `json:"change_alert,omitempty"`
	// Resolvers: yayılım denetimi (ÜRÜN-99). Listedeki çözümleyicilerin
	// hepsine de sorulur; biri yanıt vermez ya da yanıtı ana sunucununkinden
	// farklıysa (Expected doluysa: beklenen değeri içermiyorsa) down.
	Resolvers []string `json:"resolvers,omitempty"`
}

// dnsMaxResolvers yayılım denetiminde en çok çözümleyici sayısı.
const dnsMaxResolvers = 10

// dnsNSPort yetkili ad sunucularının portu (testte değişir).
var dnsNSPort = 53

// dnsMaxNS en çok sorulacak yetkili sunucu sayısı.
const dnsMaxNS = 8

var dnsTypes = map[string]uint16{
	"A": dns.TypeA, "AAAA": dns.TypeAAAA, "CNAME": dns.TypeCNAME, "MX": dns.TypeMX,
	"NS": dns.TypeNS, "TXT": dns.TypeTXT, "SOA": dns.TypeSOA, "SRV": dns.TypeSRV,
	"CAA": dns.TypeCAA, "PTR": dns.TypePTR,
}

type dnsChecker struct{}

func init() { Register("dns", dnsChecker{}) }

func (dnsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c DNSConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSuffix(strings.TrimSpace(c.Host), ".")
	if c.Host == "" {
		return nil, invalid("Sorgulanacak alan adı gerekli")
	}
	c.Server = strings.TrimSpace(c.Server)
	if c.Server == "" {
		c.Server = "1.1.1.1"
	}
	if c.Port == 0 {
		c.Port = 53
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	c.RecordType = strings.ToUpper(strings.TrimSpace(c.RecordType))
	if c.RecordType == "" {
		c.RecordType = "A"
	}
	if _, ok := dnsTypes[c.RecordType]; !ok {
		return nil, invalid("Desteklenmeyen kayıt tipi: %s", c.RecordType)
	}
	c.Expected = strings.TrimSpace(c.Expected)
	rs, err := dnsNormResolvers(c.Resolvers)
	if err != nil {
		return nil, err
	}
	c.Resolvers = rs
	return encode(c), nil
}

func (dnsChecker) Target(raw json.RawMessage) string {
	var c DNSConfig
	json.Unmarshal(raw, &c)
	return fmt.Sprintf("%s (%s @ %s)", c.Host, c.RecordType, c.Server)
}

func (dnsChecker) Check(ctx context.Context, raw json.RawMessage) (res Result) {
	var c DNSConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	qtype := dnsTypes[c.RecordType]
	msg := new(dns.Msg)
	msg.SetQuestion(dns.Fqdn(c.Host), qtype)
	msg.RecursionDesired = true
	if c.DNSSEC {
		msg.SetEdns0(4096, true)
		msg.AuthenticatedData = true
	}
	addr := net.JoinHostPort(c.Server, strconv.Itoa(c.Port))
	// Tanı: sorgu ve yanıt; sunucu yanıt vermezse sunucuya tek paketlik ping.
	dg := newDiag("dns", raw, addr).network(c.Server, c.Port, false)
	dd := &DiagDNS{Server: addr, Type: c.RecordType, Query: c.Host, Transport: "udp"}
	dg.dns = dd
	defer dg.attach(ctx, &res)

	// Kütüphanenin varsayılan 2 saniyelik süresi yerine monitörün zaman aşımı.
	timeout := 30 * time.Second
	if dl, ok := ctx.Deadline(); ok {
		timeout = time.Until(dl)
	}
	start := time.Now()
	in, rtt, err := (&dns.Client{Net: "udp", Timeout: timeout, Dialer: netguard.Dialer(net.Dialer{Timeout: timeout})}).ExchangeContext(ctx, msg, addr)
	if err == nil && in.Truncated {
		dd.Transport = "tcp"
		in, rtt, err = (&dns.Client{Net: "tcp", Timeout: timeout, Dialer: netguard.Dialer(net.Dialer{Timeout: timeout})}).ExchangeContext(ctx, msg, addr)
	}
	dd.ElapsedMs = time.Since(start).Milliseconds()
	if err != nil {
		dg.fail(ctx, PhaseQuery, err)
		if dg.class == ClassTimeout {
			dd.Rcode = "timeout"
		}
		return down(describeErr(ctx, err))
	}
	dd.Rcode = dns.RcodeToString[in.Rcode]
	for _, rr := range in.Answer {
		if rr.Header().Rrtype == dns.TypeRRSIG {
			continue
		}
		if len(dd.Answers) < diagMaxAnswers {
			dd.Answers = append(dd.Answers, dns.TypeToString[rr.Header().Rrtype]+" "+rrValue(rr))
		}
	}
	if in.Rcode != dns.RcodeSuccess {
		dg.failClass(PhaseResponse, ClassRcode)
		return down("DNS yanıtı: " + dns.RcodeToString[in.Rcode])
	}

	if c.DNSSEC && !in.AuthenticatedData {
		dg.failClass(PhaseResponse, ClassMismatch)
		return down("DNSSEC doğrulanmadı: sunucu yanıtı doğrulanmış (AD) olarak işaretlemedi")
	}

	values := answerValues(in, qtype)
	if len(values) == 0 {
		dg.failClass(PhaseResponse, ClassNoRecord)
		return down(fmt.Sprintf("%s kaydı bulunamadı", c.RecordType))
	}
	joined := truncate(strings.Join(values, ", "), 200)
	if c.Expected != "" {
		found := false
		for _, v := range values {
			if strings.Contains(strings.ToLower(v), strings.ToLower(c.Expected)) {
				found = true
				break
			}
		}
		if !found {
			dg.failClass(PhaseResponse, ClassMismatch)
			return down(fmt.Sprintf("Beklenen değer yok (%s); gelen: %s", c.Expected, joined))
		}
	}
	if c.AllNS {
		if msg := dnsCompareNS(ctx, c, qtype, addr, timeout); msg != "" {
			dg.failClass(PhaseResponse, ClassMismatch)
			return down(msg)
		}
	}
	if len(c.Resolvers) > 0 {
		if msg := dnsCompareResolvers(ctx, c, qtype, values, timeout); msg != "" {
			dg.failClass(PhaseResponse, ClassMismatch)
			return down(msg)
		}
	}
	ms := rtt.Milliseconds()
	if ms < 1 {
		ms = 1
	}
	res = Result{Up: true, PingMs: ms, Message: joined}
	if c.ChangeAlert {
		res.Content = dnsContentSum(c, values)
	}
	return res
}

// dnsContentSum yanıt kümesinin sıra bağımsız özeti (ÜRÜN-42). Kip kayıt tipi
// ve ada bağlıdır: ikisinden biri değişince taban sessizce yenilenir.
func dnsContentSum(c DNSConfig, values []string) *ContentSum {
	vs := append([]string(nil), values...)
	sort.Strings(vs)
	set := []byte(strings.Join(vs, "\n"))
	h := sha256.Sum256(set)
	return &ContentSum{
		Hash:    hex.EncodeToString(h[:]),
		Excerpt: contentExcerpt([]byte(strings.Join(vs, ", "))),
		Mode:    "dns:" + c.RecordType + " " + strings.ToLower(c.Host),
	}
}

func answerValues(in *dns.Msg, qtype uint16) []string {
	var values []string
	for _, rr := range in.Answer {
		if rr.Header().Rrtype != qtype {
			continue // ör. A sorgusunda gelen CNAME zinciri
		}
		values = append(values, rrValue(rr))
	}
	return values
}

// dnsExchange tek sorgu; kesik yanıtta TCP ile yineler.
func dnsExchange(ctx context.Context, msg *dns.Msg, addr string, timeout time.Duration) (*dns.Msg, error) {
	d := netguard.Dialer(net.Dialer{Timeout: timeout})
	in, _, err := (&dns.Client{Net: "udp", Timeout: timeout, Dialer: d}).ExchangeContext(ctx, msg, addr)
	if err == nil && in.Truncated {
		in, _, err = (&dns.Client{Net: "tcp", Timeout: timeout, Dialer: d}).ExchangeContext(ctx, msg, addr)
	}
	return in, err
}

// dnsZoneNS adın bağlı olduğu bölgenin NS kayıtlarını çözümleyiciden bulur:
// adın kendisinden başlayıp etiket atarak ilk NS yanıtına kadar çıkar.
func dnsZoneNS(ctx context.Context, host, resolver string, timeout time.Duration) (string, []string, error) {
	name := dns.Fqdn(host)
	for {
		m := new(dns.Msg)
		m.SetQuestion(name, dns.TypeNS)
		m.RecursionDesired = true
		in, err := dnsExchange(ctx, m, resolver, timeout)
		if err != nil {
			return "", nil, err
		}
		var ns []string
		for _, rr := range in.Answer {
			if r, ok := rr.(*dns.NS); ok && strings.EqualFold(r.Hdr.Name, name) {
				ns = append(ns, r.Ns)
			}
		}
		if len(ns) > 0 {
			sort.Strings(ns)
			if len(ns) > dnsMaxNS {
				ns = ns[:dnsMaxNS]
			}
			return name, ns, nil
		}
		i := strings.IndexByte(name, '.')
		if i < 0 || i == len(name)-1 {
			return "", nil, fmt.Errorf("NS kaydı bulunamadı")
		}
		name = name[i+1:]
		if name == "." || name == "" {
			return "", nil, fmt.Errorf("NS kaydı bulunamadı")
		}
	}
}

// dnsNSAddr ad sunucusunun adresini çözümleyiciden bulur (önce A, yoksa AAAA).
func dnsNSAddr(ctx context.Context, ns, resolver string, timeout time.Duration) (string, error) {
	for _, qt := range []uint16{dns.TypeA, dns.TypeAAAA} {
		m := new(dns.Msg)
		m.SetQuestion(ns, qt)
		m.RecursionDesired = true
		in, err := dnsExchange(ctx, m, resolver, timeout)
		if err != nil {
			return "", err
		}
		for _, rr := range in.Answer {
			switch r := rr.(type) {
			case *dns.A:
				return r.A.String(), nil
			case *dns.AAAA:
				return r.AAAA.String(), nil
			}
		}
	}
	return "", fmt.Errorf("adres bulunamadı")
}

// dnsCompareNS yetkili sunucuların hepsine sorar; sorun yoksa "" döner.
func dnsCompareNS(ctx context.Context, c DNSConfig, qtype uint16, resolver string, timeout time.Duration) string {
	_, servers, err := dnsZoneNS(ctx, c.Host, resolver, timeout)
	if err != nil {
		return "Yetkili sunucular bulunamadı: " + describeErr(ctx, err)
	}
	type nsAns struct{ name, set string }
	var answers []nsAns
	for _, ns := range servers {
		nsName := strings.TrimSuffix(ns, ".")
		ip, err := dnsNSAddr(ctx, ns, resolver, timeout)
		if err != nil {
			return fmt.Sprintf("Yetkili sunucu %s: %s", nsName, describeErr(ctx, err))
		}
		m := new(dns.Msg)
		m.SetQuestion(dns.Fqdn(c.Host), qtype)
		m.RecursionDesired = false
		in, err := dnsExchange(ctx, m, net.JoinHostPort(ip, strconv.Itoa(dnsNSPort)), timeout)
		if err != nil {
			return fmt.Sprintf("Yetkili sunucu %s: %s", nsName, describeErr(ctx, err))
		}
		if in.Rcode != dns.RcodeSuccess {
			return fmt.Sprintf("Yetkili sunucu %s: %s", nsName, dns.RcodeToString[in.Rcode])
		}
		vals := answerValues(in, qtype)
		for i := range vals {
			vals[i] = strings.ToLower(vals[i])
		}
		sort.Strings(vals)
		answers = append(answers, nsAns{nsName, strings.Join(vals, ", ")})
	}
	for _, a := range answers[1:] {
		if a.set != answers[0].set {
			parts := make([]string, 0, len(answers))
			for _, b := range answers {
				set := b.set
				if set == "" {
					set = "-"
				}
				parts = append(parts, b.name+" = "+set)
			}
			return fmt.Sprintf("Yetkili sunucular farklı yanıt veriyor: %s", truncate(strings.Join(parts, " | "), 400))
		}
	}
	return ""
}

// dnsNormResolvers yayılım listesini temizler: boşluk, yineleme atılır;
// her öğe IP, ad ya da host:port olabilir.
func dnsNormResolvers(in []string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, r := range in {
		r = strings.TrimSpace(r)
		if r == "" || seen[strings.ToLower(r)] {
			continue
		}
		h, p := dnsResolverAddr(r)
		if h == "" || strings.ContainsAny(h, " /") {
			return nil, invalid("Geçersiz çözümleyici: %s", r)
		}
		if n, err := strconv.Atoi(p); err != nil || n < 1 || n > 65535 {
			return nil, invalid("Geçersiz çözümleyici: %s", r)
		}
		seen[strings.ToLower(r)] = true
		out = append(out, r)
	}
	if len(out) > dnsMaxResolvers {
		return nil, invalid("En çok %d çözümleyici eklenebilir", dnsMaxResolvers)
	}
	return out, nil
}

// dnsResolverAddr "1.1.1.1", "dns.example" ya da "host:port" (IPv6 için
// "[::1]:53") biçimini host ve porta ayırır.
func dnsResolverAddr(r string) (string, string) {
	if h, p, err := net.SplitHostPort(r); err == nil {
		return h, p
	}
	return strings.Trim(r, "[]"), "53"
}

// dnsSetOf yanıt değerlerinin sıra ve harf bağımsız gösterimi.
func dnsSetOf(values []string) string {
	vs := make([]string, len(values))
	for i, v := range values {
		vs[i] = strings.ToLower(v)
	}
	sort.Strings(vs)
	return strings.Join(vs, ", ")
}

// dnsCompareResolvers yayılım denetimi (ÜRÜN-99): çözümleyicilere paralel
// sorar; sorun yoksa "" döner. Expected doluysa her yanıtın beklenen değeri
// içermesi, değilse ana sunucunun yanıt kümesiyle aynı olması aranır.
func dnsCompareResolvers(ctx context.Context, c DNSConfig, qtype uint16, mainValues []string, timeout time.Duration) string {
	type ans struct {
		vals []string
		err  string
	}
	out := make([]ans, len(c.Resolvers))
	var wg sync.WaitGroup
	for i, r := range c.Resolvers {
		wg.Add(1)
		go func(i int, r string) {
			defer wg.Done()
			h, p := dnsResolverAddr(r)
			m := new(dns.Msg)
			m.SetQuestion(dns.Fqdn(c.Host), qtype)
			m.RecursionDesired = true
			in, err := dnsExchange(ctx, m, net.JoinHostPort(h, p), timeout)
			switch {
			case err != nil:
				out[i].err = describeErr(ctx, err)
			case in.Rcode != dns.RcodeSuccess:
				out[i].err = dns.RcodeToString[in.Rcode]
			default:
				out[i].vals = answerValues(in, qtype)
			}
		}(i, r)
	}
	wg.Wait()
	for i, a := range out {
		if a.err != "" {
			return fmt.Sprintf("Çözümleyici %s: %s", c.Resolvers[i], a.err)
		}
	}
	mainSet := dnsSetOf(mainValues)
	var bad []string
	for i, a := range out {
		set := dnsSetOf(a.vals)
		ok := set == mainSet
		if c.Expected != "" {
			ok = strings.Contains(set, strings.ToLower(c.Expected))
		}
		if !ok {
			if set == "" {
				set = "-"
			}
			bad = append(bad, c.Resolvers[i]+" = "+set)
		}
	}
	if len(bad) == 0 {
		return ""
	}
	return fmt.Sprintf("Yayılım tamamlanmadı (%d/%d çözümleyici farklı): %s", len(bad), len(c.Resolvers),
		truncate(c.Server+" = "+mainSet+" | "+strings.Join(bad, " | "), 400))
}

func rrValue(rr dns.RR) string {
	switch r := rr.(type) {
	case *dns.A:
		return r.A.String()
	case *dns.AAAA:
		return r.AAAA.String()
	case *dns.CNAME:
		return strings.TrimSuffix(r.Target, ".")
	case *dns.MX:
		return fmt.Sprintf("%d %s", r.Preference, strings.TrimSuffix(r.Mx, "."))
	case *dns.NS:
		return strings.TrimSuffix(r.Ns, ".")
	case *dns.TXT:
		return strings.Join(r.Txt, "")
	case *dns.PTR:
		return strings.TrimSuffix(r.Ptr, ".")
	case *dns.SRV:
		return fmt.Sprintf("%d %d %d %s", r.Priority, r.Weight, r.Port, strings.TrimSuffix(r.Target, "."))
	case *dns.CAA:
		return fmt.Sprintf("%d %s %q", r.Flag, r.Tag, r.Value)
	case *dns.SOA:
		return fmt.Sprintf("%s %s %d", strings.TrimSuffix(r.Ns, "."), strings.TrimSuffix(r.Mbox, "."), r.Serial)
	}
	// Başlık kısmını at, sadece veri kalsın.
	parts := strings.SplitN(rr.String(), "\t", 5)
	return parts[len(parts)-1]
}

// DNSConfigOf kayıtlı ayarı çözer (alan adı bitiş sorgusu için).
func DNSConfigOf(raw json.RawMessage) DNSConfig {
	var c DNSConfig
	json.Unmarshal(raw, &c)
	return c
}
