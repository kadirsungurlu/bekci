package check

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Microsoft SNDS (Smart Network Data Services) izleyicisi: SNDS'nin
// "Automated Data Access" anahtarıyla iki CSV okunur:
//   - ipStatus.aspx: Outlook.com'un engellediği IP aralıkları
//     (ilk IP, son IP, Yes, neden);
//   - data.aspx: son günün IP başına trafiği; 7. sütun süzgeç sonucu
//     (GREEN/YELLOW/RED), 8. şikayet oranı, 11. tuzak isabeti.
// Engellenen IP ya da RED = çalışmıyor; YELLOW iletide (istenirse çalışmıyor).

// SNDSMinInterval en kısa kontrol aralığı (saniye); veriler günde bir yenilenir.
const SNDSMinInterval = 3600

// sndsBaseURL testlerde değiştirilir.
var sndsBaseURL = "https://sendersupport.olc.protection.outlook.com/snds/"

var sndsKeyRe = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)

const sndsMaxFilters = 64

type SNDSConfig struct {
	Key        string `json:"key"`         // otomatik erişim anahtarı (gizli)
	IPs        string `json:"ips"`         // isteğe bağlı: yalnız bu IP/CIDR'lar; boşsa anahtardaki hepsi
	YellowDown bool   `json:"yellow_down"` // YELLOW da çalışmıyor sayılsın
}

type sndsChecker struct{}

func init() { Register("snds", sndsChecker{}) }

func parseSNDSFilters(s string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	seen := map[netip.Prefix]bool{}
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == '\n' || r == ',' || r == ' ' || r == '\r' || r == '\t' || r == ';' }) {
		var p netip.Prefix
		var err error
		if strings.Contains(f, "/") {
			p, err = netip.ParsePrefix(f)
		} else {
			var a netip.Addr
			a, err = netip.ParseAddr(f)
			if err == nil {
				p = netip.PrefixFrom(a, a.BitLen())
			}
		}
		if err != nil || !p.Addr().Is4() {
			return nil, invalid("Geçersiz IPv4 adresi ya da aralığı: %s", f)
		}
		p = p.Masked()
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	if len(out) > sndsMaxFilters {
		return nil, invalid("En çok %d IP/aralık girilebilir", sndsMaxFilters)
	}
	return out, nil
}

func (sndsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c SNDSConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	c.Key = strings.TrimSpace(c.Key)
	if !sndsKeyRe.MatchString(c.Key) {
		return nil, invalid("SNDS erişim anahtarı geçersiz (SNDS > Automated Data Access sayfasındaki anahtar)")
	}
	f, err := parseSNDSFilters(c.IPs)
	if err != nil {
		return nil, err
	}
	parts := make([]string, len(f))
	for i, p := range f {
		if p.Bits() == 32 {
			parts[i] = p.Addr().String()
		} else {
			parts[i] = p.String()
		}
	}
	c.IPs = strings.Join(parts, "\n")
	return json.Marshal(c)
}

func (sndsChecker) Target(raw json.RawMessage) string {
	var c SNDSConfig
	_ = json.Unmarshal(raw, &c)
	if c.IPs == "" {
		return "Microsoft SNDS"
	}
	return "SNDS: " + truncate(strings.ReplaceAll(c.IPs, "\n", ", "), 80)
}

type sndsBlock struct {
	first, last netip.Addr
	reason      string
}

type sndsRow struct {
	ip                netip.Addr
	result, complaint string
	traps             string
}

func sndsFetch(ctx context.Context, client *http.Client, page, key string) ([][]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sndsBaseURL+page+"?key="+key, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		// Hata metninde anahtarlı adres olmasın.
		var ue interface{ Unwrap() error }
		if errors.As(err, &ue) && ue.Unwrap() != nil {
			err = ue.Unwrap()
		}
		return nil, fmt.Errorf("SNDS'ye bağlanılamadı: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("SNDS yanıtı okunamadı: %v", err)
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, fmt.Errorf("SNDS anahtarı reddetti (HTTP %d)", resp.StatusCode)
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("SNDS HTTP %d döndü", resp.StatusCode)
	}
	t := strings.TrimSpace(string(body))
	if strings.HasPrefix(t, "<") || strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[") {
		return nil, errors.New("SNDS yanıtı CSV değil (anahtar geçersiz ya da erişim kapatılmış olabilir)")
	}
	r := csv.NewReader(strings.NewReader(t))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	rows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("SNDS CSV ayrıştırılamadı: %v", err)
	}
	return rows, nil
}

func sndsWanted(f []netip.Prefix, first, last netip.Addr) bool {
	if len(f) == 0 {
		return true
	}
	for _, p := range f {
		// Aralık [first,last] ile önek kesişiyor mu?
		lo := p.Masked().Addr()
		hi := lo
		if p.Bits() < 32 {
			b := lo.As4()
			v := uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
			v |= (1 << (32 - p.Bits())) - 1
			hi = netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)})
		}
		if first.Compare(hi) <= 0 && last.Compare(lo) >= 0 {
			return true
		}
	}
	return false
}

func parseSNDSStatus(rows [][]string, f []netip.Prefix) []sndsBlock {
	var out []sndsBlock
	for _, r := range rows {
		if len(r) < 3 {
			continue
		}
		a, err1 := netip.ParseAddr(strings.TrimSpace(r[0]))
		b, err2 := netip.ParseAddr(strings.TrimSpace(r[1]))
		if err1 != nil || err2 != nil || !strings.EqualFold(strings.TrimSpace(r[2]), "yes") {
			continue // başlık satırı ya da engelsiz
		}
		if !sndsWanted(f, a, b) {
			continue
		}
		reason := ""
		if len(r) > 3 {
			reason = strings.TrimSpace(strings.Join(r[3:], ","))
		}
		out = append(out, sndsBlock{a, b, reason})
	}
	return out
}

func parseSNDSData(rows [][]string, f []netip.Prefix) []sndsRow {
	var out []sndsRow
	for _, r := range rows {
		if len(r) < 7 {
			continue
		}
		ip, err := netip.ParseAddr(strings.TrimSpace(r[0]))
		if err != nil || !sndsWanted(f, ip, ip) {
			continue
		}
		row := sndsRow{ip: ip, result: strings.ToUpper(strings.TrimSpace(r[6]))}
		if len(r) > 7 {
			row.complaint = strings.TrimSpace(r[7])
		}
		if len(r) > 10 {
			row.traps = strings.TrimSpace(r[10])
		}
		out = append(out, row)
	}
	return out
}

// String "IP [şikayet oranı / tuzak isabeti]" (dilden bağımsız).
func (r sndsRow) String() string {
	if r.complaint == "" && (r.traps == "" || r.traps == "0") {
		return r.ip.String()
	}
	c, t := r.complaint, r.traps
	if c == "" {
		c = "-"
	}
	if t == "" {
		t = "0"
	}
	return r.ip.String() + " [" + c + " / " + t + "]"
}

func (sndsChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c SNDSConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Geçersiz ayar: " + err.Error())
	}
	filters, err := parseSNDSFilters(c.IPs)
	if err != nil {
		return down(err.Error())
	}
	client := &http.Client{
		Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			DialContext:         netguard.DialContext,
			TLSHandshakeTimeout: 15 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	defer client.CloseIdleConnections()
	start := time.Now()
	st, err := sndsFetch(ctx, client, "ipStatus.aspx", c.Key)
	if err != nil {
		return down(err.Error())
	}
	data, err := sndsFetch(ctx, client, "data.aspx", c.Key)
	if err != nil {
		return down(err.Error())
	}
	ms := time.Since(start).Milliseconds()

	blocks := parseSNDSStatus(st, filters)
	rows := parseSNDSData(data, filters)
	var red, yellow []string
	green := 0
	for _, r := range rows {
		switch r.result {
		case "RED":
			red = append(red, r.String())
		case "YELLOW":
			yellow = append(yellow, r.String())
		case "GREEN":
			green++
		}
	}
	sort.Strings(red)
	sort.Strings(yellow)

	dash := func(v []string) string {
		if len(v) == 0 {
			return "-"
		}
		return truncate(strings.Join(v, "; "), 200)
	}
	if len(blocks) > 0 || len(red) > 0 || (c.YellowDown && len(yellow) > 0) {
		parts := make([]string, 0, len(blocks))
		for _, b := range blocks {
			s := b.first.String()
			if b.last != b.first {
				s += "-" + b.last.String()
			}
			if b.reason != "" {
				s += " (" + b.reason + ")"
			}
			parts = append(parts, s)
		}
		return Result{Up: false, PingMs: ms, Message: fmt.Sprintf("SNDS engel: %s; kırmızı: %s; sarı: %s", dash(parts), dash(red), dash(yellow))}
	}
	if len(rows) == 0 {
		return Result{Up: true, PingMs: ms, Message: "Engel yok; son günde trafik verisi yok"}
	}
	return Result{Up: true, PingMs: ms, Message: fmt.Sprintf("Engel yok; son gün %d IP: %d yeşil, sarı: %s", len(rows), green, dash(yellow))}
}
