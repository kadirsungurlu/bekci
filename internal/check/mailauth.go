package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/miekg/dns"
	"golang.org/x/net/publicsuffix"
)

// E-posta alan adı denetimi (ÜRÜN-127): alan adının SPF, DMARC, isteğe
// bağlı DKIM seçicileri ve MX kayıtlarına bakar. Kayıtlar DNS'te okunur,
// posta gönderilmez. Sorun bulunursa çalışmıyor sayılır; ileti tüm
// bulguları "; " ile birleştirir.

// MailAuthMinInterval en kısa kontrol aralığı (saniye); DNS kayıtları seyrek
// değişir.
const MailAuthMinInterval = 3600

const (
	mailAuthMaxSelectors = 10
	spfMaxLookups        = 10 // RFC 7208 4.6.4
	spfMaxDepth          = 10
)

type MailAuthConfig struct {
	Host         string `json:"host"`          // alan adı
	Selectors    string `json:"selectors"`     // DKIM seçicileri (satır/virgül)
	DmarcNone    bool   `json:"dmarc_none"`    // p=none çalışmıyor sayılsın
	NoMX         bool   `json:"no_mx"`         // yalnız gönderim: MX aranmaz
	MtaSts       bool   `json:"mta_sts"`       // ÜRÜN-157: MTA-STS kaydı + politika dosyası
	StsEnforce   bool   `json:"sts_enforce"`   // mode testing/none çalışmıyor sayılsın
	TlsRpt       bool   `json:"tls_rpt"`       // ÜRÜN-157: _smtp._tls TLS-RPT kaydı
	Bimi         bool   `json:"bimi"`          // ÜRÜN-178: BIMI kaydı + logo
	BimiSelector string `json:"bimi_selector"` // boş = default
	BimiVMC      bool   `json:"bimi_vmc"`      // a= (VMC/CMC) zorunlu
	Server       string `json:"server"`        // DNS çözücü; boşsa sistem
	Port         int    `json:"port"`
}

type mailAuthChecker struct{}

func init() { Register("mailauth", mailAuthChecker{}) }

func (mailAuthChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c MailAuthConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(c.Host), "."))
	if c.Host == "" {
		return nil, invalid("Alan adı gerekli")
	}
	if _, ok := dns.IsDomainName(c.Host); !ok || !strings.Contains(c.Host, ".") || strings.ContainsAny(c.Host, "/:@ ") {
		return nil, invalid("Geçersiz alan adı: %s", c.Host)
	}
	sels := parseRBLLists(c.Selectors)
	if len(sels) > mailAuthMaxSelectors {
		return nil, invalid("En çok %d DKIM seçicisi girilebilir", mailAuthMaxSelectors)
	}
	for _, s := range sels {
		if _, ok := dns.IsDomainName(s + "._domainkey." + c.Host); !ok || strings.ContainsAny(s, "/:@ ") {
			return nil, invalid("Geçersiz DKIM seçicisi: %s", s)
		}
	}
	c.Selectors = strings.Join(sels, "\n")
	c.BimiSelector = strings.ToLower(strings.TrimSpace(c.BimiSelector))
	if c.BimiSelector == "default" {
		c.BimiSelector = ""
	}
	if c.BimiSelector != "" {
		if _, ok := dns.IsDomainName(c.BimiSelector + "._bimi." + c.Host); !ok || strings.ContainsAny(c.BimiSelector, "/:@ .") {
			return nil, invalid("Geçersiz BIMI seçicisi: %s", c.BimiSelector)
		}
	}
	c.Server = strings.TrimSpace(c.Server)
	if c.Port == 0 {
		c.Port = 53
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	return encode(c), nil
}

func (mailAuthChecker) Target(raw json.RawMessage) string {
	var c MailAuthConfig
	json.Unmarshal(raw, &c)
	return c.Host
}

// txt adın TXT kayıtlarını (parçaları birleştirilmiş) döner; NXDOMAIN boş.
func (q rblQuery) txt(ctx context.Context, name string) ([]string, error) {
	rrs, err := q.ask(ctx, name, dns.TypeTXT)
	var out []string
	for _, rr := range rrs {
		if t, ok := rr.(*dns.TXT); ok {
			out = append(out, strings.Join(t.Txt, ""))
		}
	}
	return out, err
}

// withPrefix önekle (büyük/küçük harf duyarsız) başlayan kayıtlar.
func withPrefix(recs []string, prefix string) []string {
	var out []string
	for _, r := range recs {
		r = strings.TrimSpace(r)
		if len(r) >= len(prefix) && strings.EqualFold(r[:len(prefix)], prefix) &&
			(len(r) == len(prefix) || r[len(prefix)] == ' ' || r[len(prefix)] == ';') {
			out = append(out, r)
		}
	}
	return out
}

// spfWalk SPF ağacını dolaşır, DNS arama sayısını döner (include, a, mx,
// ptr, exists, redirect). Kök kaydın "all" niteleyicisi ayrıca döner.
type spfWalker struct {
	q       rblQuery
	lookups int
	seen    map[string]bool
}

func (w *spfWalker) walk(ctx context.Context, domain string, depth int) error {
	if depth > spfMaxDepth {
		return fmt.Errorf("SPF iç içe include sınırı aşıldı")
	}
	if w.seen[domain] {
		return fmt.Errorf("SPF include döngüsü: %s", domain)
	}
	w.seen[domain] = true
	defer delete(w.seen, domain)
	recs, err := w.q.txt(ctx, domain)
	if err != nil {
		return fmt.Errorf("SPF okunamadı (%s): %s", domain, err.Error())
	}
	spf := withPrefix(recs, "v=spf1")
	switch {
	case len(spf) == 0:
		return fmt.Errorf("SPF include alan adında SPF kaydı yok: %s", domain)
	case len(spf) > 1:
		return fmt.Errorf("Birden çok SPF kaydı: %s", domain)
	}
	hasAll := spfAll(spf[0]) != ""
	for _, term := range strings.Fields(spf[0])[1:] {
		mech := strings.ToLower(strings.TrimLeft(term, "+-~?"))
		name, arg := mech, ""
		if i := strings.IndexAny(mech, ":=/"); i >= 0 {
			name, arg = mech[:i], mech[i+1:]
			if mech[i] == '/' {
				arg = ""
			}
		}
		switch name {
		case "a", "mx", "ptr", "exists":
			w.lookups++
		case "include", "redirect":
			if name == "redirect" && hasAll {
				continue // RFC 7208 6.1: all varken redirect yok sayılır
			}
			w.lookups++
			if arg == "" || strings.Contains(arg, "%") {
				continue // makro: çözülemez, yalnız sayılır
			}
			if err := w.walk(ctx, arg, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

// spfAll kayıttaki all mekanizmasının niteleyicisi ("" = yok).
func spfAll(rec string) string {
	for _, term := range strings.Fields(rec)[1:] {
		t := strings.ToLower(term)
		if strings.TrimLeft(t, "+-~?") == "all" {
			if t == "all" {
				return "+"
			}
			return t[:1]
		}
	}
	return ""
}

// dmarcTags v=DMARC1; p=reject; ... kaydını ayrıştırır.
func dmarcTags(rec string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(rec, ";") {
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		out[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
	}
	return out
}

func (mailAuthChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c MailAuthConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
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
	var bad, ok []string

	// SPF
	recs, err := q.txt(ctx, c.Host)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	spf := withPrefix(recs, "v=spf1")
	switch {
	case len(spf) == 0:
		bad = append(bad, "SPF kaydı yok")
	case len(spf) > 1:
		bad = append(bad, fmt.Sprintf("Birden çok SPF kaydı (%d)", len(spf)))
	default:
		w := &spfWalker{q: q, seen: map[string]bool{}}
		if err := w.walk(ctx, c.Host, 0); err != nil {
			bad = append(bad, err.Error())
		} else if w.lookups > spfMaxLookups {
			bad = append(bad, fmt.Sprintf("SPF 10 DNS arama sınırını aşıyor (%d)", w.lookups))
		}
		if spfAll(spf[0]) == "+" {
			bad = append(bad, "SPF +all herkese izin veriyor")
		}
		ok = append(ok, fmt.Sprintf("SPF geçerli (%d arama)", w.lookups))
	}

	// DMARC
	drecs, err := q.txt(ctx, "_dmarc."+c.Host)
	dmarc := withPrefix(drecs, "v=DMARC1")
	// Alt alan adında kayıt yoksa kuruluş alan adınınki geçerlidir (RFC 7489 6.6.3).
	dmarcOrg := ""
	if err == nil && len(dmarc) == 0 {
		if org, perr := publicsuffix.EffectiveTLDPlusOne(c.Host); perr == nil && org != c.Host {
			drecs, err = q.txt(ctx, "_dmarc."+org)
			dmarc, dmarcOrg = withPrefix(drecs, "v=DMARC1"), org
		}
	}
	dmarcP := ""
	switch {
	case err != nil:
		bad = append(bad, "DMARC okunamadı: "+describeErr(ctx, err))
	case len(dmarc) == 0:
		bad = append(bad, "DMARC kaydı yok")
	case len(dmarc) > 1:
		bad = append(bad, fmt.Sprintf("Birden çok DMARC kaydı (%d)", len(dmarc)))
	default:
		tags := dmarcTags(dmarc[0])
		p := strings.ToLower(tags["p"])
		from := ""
		if dmarcOrg != "" {
			if sp := strings.ToLower(tags["sp"]); sp != "" {
				p = sp
			}
			from = " (" + dmarcOrg + ")"
		}
		dmarcP = p
		switch p {
		case "reject", "quarantine":
			ok = append(ok, fmt.Sprintf("DMARC p=%s%s", p, from))
		case "none":
			if c.DmarcNone {
				bad = append(bad, "DMARC p=none (koruma yok)")
			} else {
				ok = append(ok, "DMARC p=none"+from)
			}
		default:
			bad = append(bad, "DMARC p= etiketi geçersiz")
		}
	}

	// DKIM
	sels := parseRBLLists(c.Selectors)
	for _, s := range sels {
		krecs, err := q.txt(ctx, s+"._domainkey."+c.Host)
		if err != nil {
			bad = append(bad, fmt.Sprintf("DKIM okunamadı: %s", s))
			continue
		}
		found, revoked := false, false
		for _, r := range krecs {
			tags := dmarcTags(r)
			pv, has := tags["p"]
			if !has {
				continue
			}
			found = true
			if strings.TrimSpace(pv) == "" {
				revoked = true
			}
		}
		switch {
		case !found:
			bad = append(bad, fmt.Sprintf("DKIM kaydı yok: %s", s))
		case revoked:
			bad = append(bad, fmt.Sprintf("DKIM anahtarı iptal edilmiş: %s", s))
		}
	}
	if n := len(sels); n > 0 {
		ok = append(ok, fmt.Sprintf("DKIM %d seçici", n))
	}

	// MX
	var mxHosts []string
	if !c.NoMX {
		mx, err := q.ask(ctx, c.Host, dns.TypeMX)
		n := 0
		for _, rr := range mx {
			if m, isMX := rr.(*dns.MX); isMX && m.Mx != "." {
				n++
				mxHosts = append(mxHosts, strings.ToLower(strings.TrimSuffix(m.Mx, ".")))
			}
		}
		switch {
		case err != nil:
			bad = append(bad, "MX okunamadı: "+describeErr(ctx, err))
		case n == 0:
			bad = append(bad, "MX kaydı yok")
		default:
			ok = append(ok, fmt.Sprintf("MX %d", n))
		}
	}

	if c.MtaSts {
		bad, ok = mtaStsCheck(ctx, q, c, mxHosts, bad, ok)
	}
	if c.TlsRpt {
		bad, ok = tlsRptCheck(ctx, q, c.Host, bad, ok)
	}
	if c.Bimi {
		bad, ok = bimiCheck(ctx, q, c, dmarcP, bad, ok)
	}

	ms := max(time.Since(start).Milliseconds(), 1)
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ms, Message: truncate(strings.Join(bad, "; "), 500)}
	}
	return Result{Up: true, PingMs: ms, Message: strings.Join(ok, "; ")}
}
