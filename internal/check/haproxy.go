package check

import (
	"context"
	"crypto/tls"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// HAProxy izleyicisi: istatistik sayfasının CSV çıktısı (<stats uri>;csv).
//   - süzgeçteki (boşsa tüm) arka uçların BACKEND satırı DOWN ise her zaman çalışmıyor,
//   - arka uç başına DOWN sunucu sayısı max_down'u aşarsa çalışmıyor,
//   - süzgeçte olup çıktıda bulunmayan arka uç çalışmıyor sayılır (yanlış ad ya da yapılandırma değişti).
// MAINT/DRAIN/NOLB ve denetimsiz sunucular sayılmaz; "UP 1/3" gibi geçiş durumları çalışıyor sayılır.

type HAProxyConfig struct {
	URL       string `json:"url"` // ör. http://lb.example.com:8404/stats
	Username  string `json:"username"`
	Password  string `json:"password"`
	Backends  string `json:"backends"` // virgülle ayrılmış arka uç adları; boş = tümü
	MaxDown   int    `json:"max_down"` // arka uç başına izin verilen DOWN sunucu sayısı
	IgnoreTLS bool   `json:"ignore_tls"`
}

type haproxyChecker struct{}

func init() { Register("haproxy", haproxyChecker{}) }

func (haproxyChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c HAProxyConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimSpace(c.URL)
	c.URL = strings.TrimSuffix(c.URL, ";csv")
	if c.URL == "" {
		return nil, invalid("İstatistik sayfası adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("İstatistik sayfası adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("İstatistik sayfası adresi sorgu, parça ya da kullanıcı bilgisi içermemeli")
	}
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" {
		c.Password = ""
	}
	var names []string
	seen := map[string]bool{}
	for _, n := range strings.Split(c.Backends, ",") {
		n = strings.TrimSpace(n)
		if n == "" || seen[n] {
			continue
		}
		if len(n) > 128 || strings.ContainsAny(n, " \t\r\n\"") {
			return nil, invalid("Arka uç adı geçersiz: %s", n)
		}
		seen[n] = true
		names = append(names, n)
	}
	if len(names) > 50 {
		return nil, invalid("En çok 50 arka uç seçilebilir")
	}
	c.Backends = strings.Join(names, ",")
	if c.MaxDown < 0 || c.MaxDown > 1000 {
		return nil, invalid("İzin verilen çalışmayan sunucu sayısı 0 ile 1000 arasında olmalı")
	}
	return encode(c), nil
}

func (haproxyChecker) Target(raw json.RawMessage) string {
	var c HAProxyConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// hapCSVURL CSV adresini kurar (saf). Yolsuz adreste (stats uri /) kök eğik çizgi eklenir:
// "http://lb:8404;csv" geçersiz bir bağlantı noktası olurdu. Sondaki eğik çizgi korunur,
// "stats uri /durum/" yalnız onunla eşleşir.
func hapCSVURL(base string) string {
	if u, err := url.Parse(base); err == nil && u.Path == "" {
		base += "/"
	}
	return base + ";csv"
}

type hapRow struct {
	px, sv, status string
}

// hapParse istatistik CSV çıktısını satırlara ayırır (saf).
func hapParse(body []byte) ([]hapRow, bool) {
	s := string(body)
	if !strings.HasPrefix(s, "# ") {
		return nil, false
	}
	r := csv.NewReader(strings.NewReader(s[2:]))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	head, err := r.Read()
	if err != nil {
		return nil, false
	}
	ipx, isv, ist := -1, -1, -1
	for i, h := range head {
		switch strings.TrimSpace(h) {
		case "pxname":
			ipx = i
		case "svname":
			isv = i
		case "status":
			ist = i
		}
	}
	if ipx < 0 || isv < 0 || ist < 0 {
		return nil, false
	}
	var rows []hapRow
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false
		}
		if len(rec) <= ist || len(rec) <= ipx || len(rec) <= isv {
			continue
		}
		rows = append(rows, hapRow{px: rec[ipx], sv: rec[isv], status: strings.TrimSpace(rec[ist])})
	}
	return rows, true
}

func (haproxyChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c HAProxyConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, hapCSVURL(c.URL), nil)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if c.Username != "" {
		req.SetBasicAuth(c.Username, c.Password)
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return Result{Up: false, PingMs: ping, Message: "Kimlik doğrulama başarısız (stats auth kullanıcı adı ya da parola)"}
	default:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Beklenmeyen HTTP yanıtı: %d", resp.StatusCode)}
	}
	rows, ok := hapParse(body)
	if !ok {
		return Result{Up: false, PingMs: ping, Message: "Yanıt HAProxy istatistik CSV çıktısı gibi görünmüyor"}
	}
	return hapVerdict(c, rows, ping)
}

type hapBackend struct {
	name       string
	beDown     bool
	servers    int
	downNames  []string
	hasBackend bool
}

// hapVerdict satırları yapılandırmaya göre değerlendirir (saf).
func hapVerdict(c HAProxyConfig, rows []hapRow, ping int64) Result {
	want := map[string]bool{}
	for _, n := range strings.Split(c.Backends, ",") {
		if n != "" {
			want[n] = true
		}
	}
	bes := map[string]*hapBackend{}
	var order []string
	for _, r := range rows {
		if r.sv == "FRONTEND" || (len(want) > 0 && !want[r.px]) {
			continue
		}
		b := bes[r.px]
		if b == nil {
			b = &hapBackend{name: r.px}
			bes[r.px] = b
			order = append(order, r.px)
		}
		st := strings.ToUpper(r.status)
		if r.sv == "BACKEND" {
			b.hasBackend = true
			b.beDown = strings.HasPrefix(st, "DOWN")
			continue
		}
		b.servers++
		if strings.HasPrefix(st, "DOWN") {
			b.downNames = append(b.downNames, r.sv)
		}
	}
	// Yalnız arka uçlar (BACKEND satırı olanlar); stats gibi sunucusuz ön uç/dinleyiciler süzgeç boşken atlanır.
	var list []*hapBackend
	for _, n := range order {
		b := bes[n]
		if !b.hasBackend || (len(want) == 0 && b.servers == 0) {
			continue
		}
		list = append(list, b)
	}
	var missing []string
	for n := range want {
		if b := bes[n]; b == nil || !b.hasBackend {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Arka uç bulunamadı: %s", strings.Join(missing, ", "))}
	}
	if len(list) == 0 {
		return Result{Up: false, PingMs: ping, Message: "İstatistik çıktısında arka uç yok"}
	}
	servers, downs := 0, 0
	for _, b := range list {
		servers += b.servers
		downs += len(b.downNames)
	}
	for _, b := range list {
		if b.beDown {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Arka uç %s çalışmıyor: %d sunucunun hiçbiri hizmet vermiyor", b.name, b.servers)}
		}
	}
	for _, b := range list {
		if len(b.downNames) > c.MaxDown {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Arka uç %s: %d/%d sunucu çalışmıyor (%s)", b.name, len(b.downNames), b.servers, hapNames(b.downNames))}
		}
	}
	if downs > 0 {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%d arka uç, %d sunucu; %d sunucu çalışmıyor (izin verilen sınırda)", len(list), servers, downs)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%d arka uç, %d sunucu; tümü çalışıyor", len(list), servers)}
}

func hapNames(n []string) string {
	if len(n) > 5 {
		return strings.Join(n[:5], ", ") + fmt.Sprintf(" +%d", len(n)-5)
	}
	return strings.Join(n, ", ")
}
