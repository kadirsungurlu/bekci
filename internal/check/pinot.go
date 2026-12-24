package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Apache Pinot izleyicisi. Controller adresinde (varsayılan 9000) GET /health
// 200 değilse down; broker ve server de /health verdiği için controller'a özel
// GET /cluster/info ile adresin controller olduğu (ve kimlik) doğrulanır.
// tables verilirse her tablo için GET /tables/{ad}/idealstate (olması gereken)
// ile /externalview (olan) karşılaştırılır: bir server düşünce parçaları
// externalview'den tümden silinir, tek başına bakılırsa eksik görünmez.
// ERROR kopyası olan ya da hiç ONLINE/CONSUMING kopyası olmayan parça sorunlu
// sayılır; toplam max_bad_segments'i (varsayılan 0) aşarsa down. Tablonun canlı
// broker'ı yoksa (GET /brokers/tables/{ad}?state=ONLINE boş) sorgulanamaz: down.
// Tablo yoksa down.

type PinotConfig struct {
	URL            string `json:"url"`              // ör. http://10.0.0.5:9000
	Tables         string `json:"tables,omitempty"` // virgülle ayrılmış
	MaxBadSegments int    `json:"max_bad_segments"`
	Username       string `json:"username,omitempty"`
	Password       string `json:"password,omitempty"`
	IgnoreTLS      bool   `json:"ignore_tls"`
}

type pinotChecker struct{}

func init() { Register("pinot", pinotChecker{}) }

var pinotTableRe = regexp.MustCompile(`^[A-Za-z0-9_.\-]{1,200}$`)

func (pinotChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c PinotConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.URL) == "" {
		return nil, invalid("Pinot controller adresi gerekli")
	}
	// Arayüz adresleri "#/..." ile biter; API yolları köke iner.
	c.URL = panoKoku(c.URL, "help", "health", "tables", "cluster", "instances", "query")
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Pinot controller adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	var tables []string
	seen := map[string]bool{}
	for _, t := range strings.Split(c.Tables, ",") {
		t = strings.TrimSpace(t)
		if t == "" || seen[t] {
			continue
		}
		if !pinotTableRe.MatchString(t) {
			return nil, invalid("Pinot tablo adı geçersiz")
		}
		seen[t] = true
		tables = append(tables, t)
	}
	if len(tables) > 30 {
		return nil, invalid("En çok 30 tablo girilebilir")
	}
	c.Tables = strings.Join(tables, ",")
	if c.MaxBadSegments < 0 || c.MaxBadSegments > 1000000 {
		return nil, invalid("En çok sorunlu parça 0-1000000 olmalı")
	}
	if c.Tables == "" {
		c.MaxBadSegments = 0
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Pinot kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	if len(c.Password) > 4096 {
		return nil, invalid("Pinot parolası çok uzun")
	}
	return encode(c), nil
}

func (pinotChecker) Target(raw json.RawMessage) string {
	var c PinotConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// pinotView: tür (OFFLINE/REALTIME) -> parça -> sunucu -> durum.
type pinotView map[string]map[string]map[string]string

// pinotViewVerdict olması gereken görünümdeki (ideal) parçaları gerçek görünümle
// (ext) karşılaştırır (saf). Bilerek kapatılmış parça (ideal'de ONLINE/CONSUMING
// kopyası yok) sayılmaz. missing: sorgulanabilen ama kopyası eksik parça.
// found: tablonun en az bir türü var.
func pinotViewVerdict(ideal, ext pinotView) (bad, missing, total int, found bool) {
	live := func(st string) bool { return strings.EqualFold(st, "ONLINE") || strings.EqualFold(st, "CONSUMING") }
	for typ, segs := range ideal {
		if segs == nil {
			continue
		}
		found = true
		for name, want := range segs {
			wanted := 0
			for _, st := range want {
				if live(st) {
					wanted++
				}
			}
			if wanted == 0 {
				continue
			}
			total++
			good, errState := 0, false
			for _, st := range ext[typ][name] {
				if live(st) {
					good++
				} else if strings.EqualFold(st, "ERROR") {
					errState = true
				}
			}
			switch {
			case errState || good == 0:
				bad++
			case good < wanted:
				missing++
			}
		}
	}
	return
}

func (pinotChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c PinotConfig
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
	start := time.Now()
	fail := func(msg string) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: msg}
	}
	// get: gövde + durum kodu; ağ hatasında Result döner.
	get := func(path string) ([]byte, int, *Result) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return nil, 0, &r
		}
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := fail(describeErr(ctx, err))
			return nil, 0, &r
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		if err != nil {
			r := fail(describeErr(ctx, err))
			return nil, 0, &r
		}
		code := resp.StatusCode
		switch {
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			r := fail(fmt.Sprintf("Pinot erişimi reddetti (HTTP %d): kullanıcı adı ve parolayı denetleyin", code))
			return nil, code, &r
		case code >= 300 && code < 400:
			r := fail(fmt.Sprintf("Pinot yönlendirdi (HTTP %d): controller adresini denetleyin", code))
			return nil, code, &r
		}
		return b, code, nil
	}
	b, code, r := get("/health")
	if r != nil {
		return *r
	}
	switch {
	case code == http.StatusNotFound:
		return fail("Pinot API bulunamadı (HTTP 404): controller adresini (varsayılan 9000) denetleyin")
	case code != http.StatusOK:
		if s := strings.TrimSpace(string(b)); s != "" && len(s) < 300 {
			return fail(fmt.Sprintf("Pinot controller sağlıklı değil (HTTP %d): %s", code, s))
		}
		return fail(fmt.Sprintf("Pinot controller sağlıklı değil (HTTP %d)", code))
	}
	if htmlPage(b) {
		return fail(htmlPageMsg("Pinot controller"))
	}
	b, code, r = get("/cluster/info")
	// Yetkisi tabloyla sınırlı kullanıcı küme bilgisini okuyamaz (403); tablo
	// uçları zaten yalnız controller'da olduğundan denetim onlarla sürer.
	if r != nil && (code != http.StatusForbidden || c.Tables == "") {
		return *r
	}
	if r == nil {
		if code == http.StatusNotFound {
			return fail("Bu adres Pinot controller değil (broker ya da server olabilir): controller adresini (varsayılan 9000) girin")
		}
		if code != http.StatusOK {
			return fail(fmt.Sprintf("Pinot yanıtı HTTP %d", code))
		}
		var info struct {
			ClusterName string `json:"clusterName"`
		}
		if json.Unmarshal(b, &info) != nil || info.ClusterName == "" {
			return fail("Pinot yanıtı okunamadı")
		}
	}
	tables := strings.Split(c.Tables, ",")
	if c.Tables == "" {
		return Result{Up: true, PingMs: time.Since(start).Milliseconds(), Message: "Pinot controller sağlıklı"}
	}
	var badTables []string
	sumBad, sumMissing, sumTotal := 0, 0, 0
	for _, t := range tables {
		esc := url.PathEscape(t)
		b, code, r := get("/tables/" + esc + "/idealstate")
		if r != nil {
			return *r
		}
		if code == http.StatusNotFound {
			return fail("Pinot tablosu bulunamadı: " + t)
		}
		if code != http.StatusOK {
			return fail(fmt.Sprintf("Pinot yanıtı HTTP %d", code))
		}
		var ideal, ext pinotView
		if json.Unmarshal(b, &ideal) != nil {
			return fail("Pinot yanıtı okunamadı")
		}
		// Hiç parça yüklenmemiş tabloda externalview 404 döner.
		b, code, r = get("/tables/" + esc + "/externalview")
		if r != nil {
			return *r
		}
		if code != http.StatusOK && code != http.StatusNotFound {
			return fail(fmt.Sprintf("Pinot yanıtı HTTP %d", code))
		}
		if code == http.StatusOK && json.Unmarshal(b, &ext) != nil {
			return fail("Pinot yanıtı okunamadı")
		}
		bad, missing, total, found := pinotViewVerdict(ideal, ext)
		if !found {
			return fail("Pinot tablosu bulunamadı: " + t)
		}
		// Uç okunamazsa (eski sürüm, yetki) yalnız parçalara bakılır.
		b, code, r = get("/brokers/tables/" + esc + "?state=ONLINE")
		if r != nil && code == 0 {
			return *r
		}
		if r == nil && code == http.StatusOK {
			var brokers []json.RawMessage
			if json.Unmarshal(b, &brokers) == nil && brokers != nil && len(brokers) == 0 {
				return fail("Pinot tablosu sorgulanamaz, çalışan broker yok: " + t)
			}
		}
		sumMissing += missing
		sumBad += bad
		sumTotal += total
		if bad > 0 {
			badTables = append(badTables, fmt.Sprintf("%s %d", truncate(t, 60), bad))
		}
	}
	if sumBad > c.MaxBadSegments {
		sort.Strings(badTables)
		if len(badTables) > 3 {
			badTables = append(badTables[:3:3], fmt.Sprintf("+%d", len(badTables)-3))
		}
		return fail(fmt.Sprintf("Pinot: sorunlu parça %d/%d, en çok %d (%s)", sumBad, sumTotal, c.MaxBadSegments, strings.Join(badTables, ", ")))
	}
	msg := fmt.Sprintf("Pinot sağlıklı: %d tablo, %d/%d parça çevrim içi", len(tables), sumTotal-sumBad, sumTotal)
	if sumMissing > 0 {
		msg = fmt.Sprintf("Pinot sağlıklı: %d tablo, %d/%d parça çevrim içi, %d parçada eksik kopya", len(tables), sumTotal-sumBad, sumTotal, sumMissing)
	}
	return Result{Up: true, PingMs: time.Since(start).Milliseconds(), Message: msg}
}
