package check

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Sertifika şeffaflığı (CT) izleyicisi (ÜRÜN-38): alan adına verilmiş ve süresi
// dolmamış sertifikalar crt.sh'den (CT günlüklerinin herkese açık dizini) okunur.
//   - Yeni sertifika: en yeni kaydın kimliği değişince bir kez "içerik değişti"
//     bildirimi gider (ÜRÜN-26 altyapısı; durum etkilenmez). Süresi dolan
//     sertifika en yeni kimliği değiştirmez, bildirim üretmez.
//   - İzinli sağlayıcılar verilmişse listede olmayan bir sağlayıcının geçerli
//     sertifikası varsa çalışmıyor.
//
// KARAR (2026-12-16): tek dış kaynak crt.sh (ücretsiz, anahtarsız; kendi CT
// günlüğü okuyucumuz yok). crt.sh sık sık yavaş/kapalı olur: ulaşılamazsa
// izleyici çalışıyor kalır, iletide not düşülür, karşılaştırma yapılmaz.
// Panel dışarıya yalnız alan adını gönderir (gizlilik notu belgede).

// CTMinInterval en kısa kontrol aralığı (saniye); crt.sh hız sınırı.
const CTMinInterval = 3600

// ctBaseURL testlerde değiştirilir.
var ctBaseURL = "https://crt.sh/"

const ctMaxIssuers = 20

// ctTries / ctRetryWait crt.sh geçici hatalarında deneme sayısı ve arası (testte kısalır).
var (
	ctTries     = 4
	ctRetryWait = 3 * time.Second
)

type CTConfig struct {
	Domain            string `json:"domain"`
	IncludeSubdomains bool   `json:"include_subdomains"`
	AllowedIssuers    string `json:"allowed_issuers"` // satır/virgül ayrımlı; sağlayıcı adında geçen metin
	ChangeAlert       bool   `json:"change_alert"`    // yeni sertifika çıkınca bildir
}

type ctChecker struct{}

func init() { Register("ct", ctChecker{}) }

func ctIssuerList(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == '\n' || r == ',' || r == ';' || r == '\r' }) {
		f = strings.TrimSpace(f)
		k := strings.ToLower(f)
		if f == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, f)
	}
	return out
}

func (ctChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CTConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	d := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(c.Domain)), ".")
	d = strings.TrimPrefix(d, "*.")
	if d == "" || !strings.Contains(d, ".") || len(d) > 253 || strings.ContainsAny(d, " /:%_?&#*") {
		return nil, invalid("Geçerli bir alan adı girin (ör. ornek.com)")
	}
	c.Domain = d
	iss := ctIssuerList(c.AllowedIssuers)
	if len(iss) > ctMaxIssuers {
		return nil, invalid("En çok %d sağlayıcı girilebilir", ctMaxIssuers)
	}
	for _, s := range iss {
		if len(s) > 100 {
			return nil, invalid("Sağlayıcı adı en çok 100 karakter olabilir")
		}
	}
	c.AllowedIssuers = strings.Join(iss, "\n")
	return json.Marshal(c)
}

func (ctChecker) Target(raw json.RawMessage) string {
	var c CTConfig
	_ = json.Unmarshal(raw, &c)
	if c.IncludeSubdomains {
		return "CT: *." + c.Domain
	}
	return "CT: " + c.Domain
}

type ctEntry struct {
	ID         int64  `json:"id"`
	IssuerName string `json:"issuer_name"`
	CommonName string `json:"common_name"`
	NameValue  string `json:"name_value"`
	NotBefore  string `json:"not_before"`
	NotAfter   string `json:"not_after"`
}

// ctMatches sertifikanın adlarından biri izlenen alana düşüyor mu?
// (crt.sh tam metin araması ilgisiz alanları da döndürebilir.)
func ctMatches(e ctEntry, domain string, subs bool) bool {
	for _, n := range strings.Split(e.NameValue+"\n"+e.CommonName, "\n") {
		n = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(n)), ".")
		n = strings.TrimPrefix(n, "*.")
		if n == domain || (subs && strings.HasSuffix(n, "."+domain)) {
			return true
		}
	}
	return false
}

// ctIssuerShort sağlayıcı DN'inden okunur kısa ad: "O (CN)".
func ctIssuerShort(dn string) string {
	var o, cn string
	for _, p := range strings.Split(dn, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(p), "=")
		if !ok {
			continue
		}
		switch strings.ToUpper(strings.TrimSpace(k)) {
		case "O":
			o = strings.Trim(v, `"`)
		case "CN":
			cn = strings.Trim(v, `"`)
		}
	}
	switch {
	case o != "" && cn != "":
		return o + " (" + cn + ")"
	case o != "":
		return o
	case cn != "":
		return cn
	}
	return dn
}

func ctNames(e ctEntry) string {
	var ns []string
	seen := map[string]bool{}
	for _, n := range strings.Split(e.NameValue, "\n") {
		n = strings.ToLower(strings.TrimSpace(n))
		if n != "" && !seen[n] {
			seen[n] = true
			ns = append(ns, n)
		}
	}
	if len(ns) == 0 {
		return e.CommonName
	}
	sort.Strings(ns)
	if len(ns) > 3 {
		return strings.Join(ns[:3], ", ") + fmt.Sprintf(" +%d", len(ns)-3)
	}
	return strings.Join(ns, ", ")
}

func ctDay(s string) string {
	if len(s) >= 10 {
		return s[:10]
	}
	return s
}

// ctDesc tek sertifikanın dilden bağımsız kısa tanımı.
func ctDesc(e ctEntry) string {
	return ctNames(e) + " [" + ctIssuerShort(e.IssuerName) + ", " + ctDay(e.NotBefore) + "]"
}

func ctFetch(ctx context.Context, domain string) ([]ctEntry, error) {
	q := url.Values{"q": {domain}, "output": {"json"}, "exclude": {"expired"}, "deduplicate": {"Y"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ctBaseURL+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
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
	resp, err := client.Do(req)
	if err != nil {
		var ue interface{ Unwrap() error }
		if errors.As(err, &ue) && ue.Unwrap() != nil {
			err = ue.Unwrap()
		}
		return nil, fmt.Errorf("crt.sh'ye bağlanılamadı: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("crt.sh HTTP %d döndü", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, fmt.Errorf("crt.sh yanıtı okunamadı: %v", err)
	}
	var out []ctEntry
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("crt.sh yanıtı JSON değil: %v", err)
	}
	return out, nil
}

func ctAllowed(issuer string, allow []string) bool {
	l := strings.ToLower(issuer)
	for _, a := range allow {
		if strings.Contains(l, strings.ToLower(a)) {
			return true
		}
	}
	return false
}

func (ctChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CTConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Geçersiz ayar: " + err.Error())
	}
	start := time.Now()
	// crt.sh yük altında sık sık 502/503 döner; kısa aralıkla birkaç kez denenir.
	var all []ctEntry
	var err error
	for try := 0; try < ctTries; try++ {
		if try > 0 {
			select {
			case <-ctx.Done():
			case <-time.After(ctRetryWait):
			}
			if ctx.Err() != nil {
				break
			}
		}
		start = time.Now()
		if all, err = ctFetch(ctx, c.Domain); err == nil {
			break
		}
	}
	ms := time.Since(start).Milliseconds()
	if ms < 1 {
		ms = 1
	}
	if err != nil {
		// CT kaynağının kesintisi alan adının sorunu değildir: çalışıyor kalır,
		// karşılaştırma yapılmaz (Content yok).
		return Result{Up: true, PingMs: -1, Message: fmt.Sprintf("CT kaynağı okunamadı, denetim atlandı: %v", err)}
	}
	now := time.Now().UTC().Format("2006-01-02T15:04:05")
	var certs []ctEntry
	for _, e := range all {
		if e.ID <= 0 || !ctMatches(e, c.Domain, c.IncludeSubdomains) {
			continue
		}
		if e.NotAfter != "" && e.NotAfter < now {
			continue
		}
		certs = append(certs, e)
	}
	sort.Slice(certs, func(i, j int) bool { return certs[i].ID > certs[j].ID })
	if len(certs) == 0 {
		return Result{Up: true, PingMs: ms, Message: "Geçerli sertifika yok"}
	}
	newest := certs[0]
	res := Result{Up: true, PingMs: ms, Message: fmt.Sprintf("%d geçerli sertifika; en yeni: %s", len(certs), ctDesc(newest))}
	if allow := ctIssuerList(c.AllowedIssuers); len(allow) > 0 {
		var bad []string
		for _, e := range certs {
			if !ctAllowed(e.IssuerName, allow) {
				bad = append(bad, ctDesc(e))
			}
		}
		if n := len(bad); n > 0 {
			extra := ""
			if len(bad) > 3 {
				extra = fmt.Sprintf(" +%d", len(bad)-3)
				bad = bad[:3]
			}
			res.Up = false
			res.Message = fmt.Sprintf("İzin verilmeyen sağlayıcıdan %d sertifika: %s", n, truncate(strings.Join(bad, "; "), 300)+extra)
			return res
		}
	}
	if c.ChangeAlert {
		mode := "ct:" + c.Domain
		if c.IncludeSubdomains {
			mode = "ct:*." + c.Domain
		}
		res.Content = &ContentSum{Hash: strconv.FormatInt(newest.ID, 10), Excerpt: contentExcerpt([]byte(ctDesc(newest))), Mode: mode}
	}
	return res
}
