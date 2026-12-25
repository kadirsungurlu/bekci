package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWX / Ansible Automation Platform (denetleyici) izleyicisi. Önce
// /api/v2/ping/ okunur (AAP 2.5 ağ geçidinde /api/controller/v2/ping/); uç
// kimlik istemez. Hiç örnek (instance) yoksa, kapasitesi 0 olan ya da kalp
// atışı awxStale'den eski örnek varsa down, adları iletide. Kapasitesi 0 olan
// örnek yöneticinin kapattığı (enabled=false) örnekse sayılmaz. Sonra son
// window_min dakikada bitmiş, durumu failed ya da error olan işler
// /jobs/?status__in=failed,error&finished__gt=... ile sayılır; sayı
// max_failed sınırını aşarsa down, ilk 5 iş adı iletide. jobs (virgülle,
// sonda * önek) süzgeci iş adına sunucuda uygulanır (or__name__iexact,
// or__name__istartswith). AWX göremediği işler için hata değil boş liste
// verir: hiç iş görmeyen, yönetici ya da denetçi olmayan kullanıcı down. Kimlik: token (Bearer, OAuth2 ya
// da kişisel erişim belirteci) ya da kullanıcı adı + parola (Basic).
// Yönlendirme izlenmez.

type AWXConfig struct {
	URL       string `json:"url"` // ör. https://awx.ornek.com
	Token     string `json:"token,omitempty"`
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	WindowMin int    `json:"window_min"`
	MaxFailed int    `json:"max_failed"`
	Jobs      string `json:"jobs,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type awxChecker struct{}

func init() { Register("awx", awxChecker{}) }

func (awxChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c AWXConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "api", "sso", "execution", "overview", "access")
	if c.URL == "" {
		return nil, invalid("AWX adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("AWX adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	c.Username = strings.TrimSpace(c.Username)
	if c.Token == "" && c.Username == "" {
		return nil, invalid("AWX belirteci ya da kullanıcı adı gerekli")
	}
	if strings.ContainsAny(c.Token, " \t\r\n") || len(c.Token) > 4096 {
		return nil, invalid("AWX belirteci boşluk içermemeli")
	}
	if strings.ContainsAny(c.Username, ": \t\r\n") || len(c.Username) > 256 {
		return nil, invalid("AWX kullanıcı adı boşluk ve iki nokta içermemeli")
	}
	if c.WindowMin == 0 {
		c.WindowMin = 60
	}
	if c.WindowMin < 5 || c.WindowMin > 10080 {
		return nil, invalid("AWX iş penceresi 5-10080 dakika olmalı")
	}
	if c.MaxFailed < 0 || c.MaxFailed > 10000 {
		return nil, invalid("AWX başarısız iş sınırı 0-10000 olmalı")
	}
	parts := argocdList(c.Jobs)
	for _, p := range parts {
		if len(p) > 512 || strings.Contains(strings.TrimSuffix(p, "*"), "*") {
			return nil, invalid("AWX iş adı geçersiz: %s", p)
		}
	}
	if len(parts) > 100 {
		return nil, invalid("AWX iş listesi en çok 100 ad")
	}
	c.Jobs = strings.Join(parts, ",")
	return encode(c), nil
}

func (awxChecker) Target(raw json.RawMessage) string {
	var c AWXConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type awxPing struct {
	Version   string `json:"version"`
	Instances []struct {
		Node     string `json:"node"`
		NodeType string `json:"node_type"`
		Capacity *int   `json:"capacity"`
		// AWX her örneği dakikada bir yoklar; hiç yoklanmamışsa null
		Heartbeat *time.Time `json:"heartbeat"`
	} `json:"instances"`
}

// awxStale'den eski kalp atışı, görev hizmetinin durduğunu gösterir. AWX
// kayıp örneğin kapasitesini 2-3 dakikada kendi sıfırlar, ama bunu başka bir
// örnek yapar: tek örnekli kurulumda ya da hepsi durunca kapasite eski kalır.
const awxStale = 5 * time.Minute

type awxJob struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// awxInstances örnekleri ayırır (saf): toplam, kapasitesi 0 olanlar ve kalp
// atışı bayatlar. Aktarma (hop) düğümlerinin kapasitesi hep 0'dır, sayılmaz.
// now AWX sunucusunun saatidir.
func awxInstances(p awxPing, now time.Time) (total int, zero, stale []string) {
	for _, in := range p.Instances {
		if strings.EqualFold(in.NodeType, "hop") {
			continue
		}
		total++
		if in.Capacity != nil && *in.Capacity <= 0 {
			zero = append(zero, in.Node)
		} else if in.Heartbeat != nil && now.Sub(*in.Heartbeat) > awxStale {
			stale = append(stale, in.Node)
		}
	}
	return total, zero, stale
}

// awxNames ilk 5 örnek adını iletiye uygun birleştirir.
func awxNames(l []string) string {
	var out []string
	for _, n := range l[:min(len(l), 5)] {
		out = append(out, truncate(n, 60))
	}
	return strings.Join(out, ", ")
}

// awxJobFilter iş adı süzgecini AWX sorgu değiştirgelerine çevirir (saf).
func awxJobFilter(q url.Values, jobs string) {
	if jobs == "" {
		return
	}
	for _, n := range strings.Split(jobs, ",") {
		if p, ok := strings.CutSuffix(n, "*"); ok {
			q.Add("or__name__istartswith", p)
		} else {
			q.Add("or__name__iexact", n)
		}
	}
}

// awxJobsVerdict başarısız işleri iletiye hazırlar (saf). count API'nin
// verdiği toplamdır, sayfa dışında kalan işleri de içerir.
func awxJobsVerdict(count int, jobs []awxJob) (int, []string) {
	var bad []string
	for _, j := range jobs[:min(len(jobs), 5)] {
		bad = append(bad, fmt.Sprintf("%s #%d", truncate(j.Name, 60), j.ID))
	}
	return max(count, len(jobs)), bad
}

func (awxChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c AWXConfig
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
	var srvNow time.Time // AWX sunucusunun saati (Date başlığı)
	get := func(path string, limit int64) (int, string, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, "", nil, err
		}
		req.Header.Set("Accept", "application/json")
		if c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		} else {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", nil, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, limit))
		if err != nil {
			return 0, "", nil, err
		}
		if srvNow, err = http.ParseTime(resp.Header.Get("Date")); err != nil {
			srvNow = time.Now()
		}
		return resp.StatusCode, resp.Header.Get("Content-Type"), body, nil
	}
	start := time.Now()
	prefix := "/api/v2"
	code, ctype, body, err := get(prefix+"/ping/", 1<<20)
	if err == nil && code == http.StatusNotFound {
		prefix = "/api/controller/v2"
		code, ctype, body, err = get(prefix+"/ping/", 1<<20)
	}
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	status := func(code int) (string, bool) {
		switch {
		case code == http.StatusUnauthorized:
			return "AWX kimliği reddetti (HTTP 401): belirteci ya da kullanıcı adı ve parolayı denetleyin", false
		case code == http.StatusForbidden:
			return "AWX erişimi reddetti (HTTP 403): kullanıcıya işleri görme izni verin", false
		case code == http.StatusNotFound:
			return "AWX API ucu bulunamadı (HTTP 404): adresi denetleyin", false
		case code >= 300 && code < 400:
			return fmt.Sprintf("AWX yönlendirdi (HTTP %d): adresi denetleyin", code), false
		case code == http.StatusBadGateway || code == http.StatusServiceUnavailable || code == http.StatusGatewayTimeout:
			return fmt.Sprintf("AWX web hizmeti yanıt vermiyor (HTTP %d): hizmet durmuş ya da henüz açılıyor", code), false
		case code == http.StatusInternalServerError:
			return "AWX iç hata verdi (HTTP 500): PostgreSQL bağlantısını ve AWX günlüğünü denetleyin", false
		case code != http.StatusOK:
			return fmt.Sprintf("AWX yanıtı HTTP %d", code), false
		}
		return "", true
	}
	if m, ok := status(code); !ok {
		return fail(m)
	}
	var p awxPing
	if !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, &p) != nil || (p.Version == "" && p.Instances == nil) {
		return fail("AWX yanıtı okunamadı: adres AWX / Ansible Automation Platform API'si değil olabilir")
	}
	total, zero, stale := awxInstances(p, srvNow)
	if total == 0 {
		return fail("AWX'te kayıtlı örnek (instance) yok: görev hizmeti hiç başlamamış, işler çalışmaz")
	}
	off := 0
	if len(zero) > 0 {
		// yöneticinin kapattığı örneğin de kapasitesi 0'dır; ping bunu ayırmaz
		all := len(zero)
		if ic, _, ib, err := get(prefix+"/instances/?enabled=false&page_size=200", 8<<20); err == nil && ic == http.StatusOK {
			var ir struct {
				Results []struct {
					Hostname string `json:"hostname"`
				} `json:"results"`
			}
			if json.Unmarshal(ib, &ir) == nil {
				zero = slices.DeleteFunc(zero, func(n string) bool {
					for _, i := range ir.Results {
						if i.Hostname == n {
							return true
						}
					}
					return false
				})
			}
		}
		off = all - len(zero)
	}
	if off == total {
		return fail(fmt.Sprintf("AWX: %d örneğin hepsi devre dışı, işler çalışmaz", total))
	}
	if len(zero) > 0 {
		return fail(fmt.Sprintf("AWX: %d/%d örneğin kapasitesi 0: %s", len(zero), total, awxNames(zero)))
	}
	if len(stale) > 0 {
		return fail(fmt.Sprintf("AWX: %d/%d örnek 5 dakikadan uzun süredir kalp atışı göndermedi (görev hizmeti durmuş olabilir): %s", len(stale), total, awxNames(stale)))
	}
	since := time.Now().UTC().Add(-time.Duration(c.WindowMin) * time.Minute).Format(time.RFC3339)
	q := url.Values{}
	q.Set("status__in", "failed,error")
	q.Set("finished__gt", since)
	q.Set("order_by", "-finished")
	q.Set("page_size", "5")
	awxJobFilter(q, c.Jobs)
	jc, jt, jb, err := get(prefix+"/jobs/?"+q.Encode(), 8<<20)
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	if m, ok := status(jc); !ok {
		return fail(m)
	}
	var jr struct {
		Count   *int     `json:"count"`
		Results []awxJob `json:"results"`
	}
	if !strings.Contains(strings.ToLower(jt), "json") || json.Unmarshal(jb, &jr) != nil || jr.Count == nil {
		return fail("AWX iş listesi okunamadı")
	}
	n, bad := awxJobsVerdict(*jr.Count, jr.Results)
	if n > c.MaxFailed {
		if n > len(bad) {
			return fail(fmt.Sprintf("AWX: son %d dk: %d iş başarısız: %s ve %d iş daha", c.WindowMin, n, strings.Join(bad, ", "), n-len(bad)))
		}
		return fail(fmt.Sprintf("AWX: son %d dk: %d iş başarısız: %s", c.WindowMin, n, strings.Join(bad, ", ")))
	}
	if n == 0 {
		// Göremediği işler için AWX boş liste verir; başarısız iş yok demek
		// için kullanıcının işleri görebildiği bilinmelidir.
		var me struct {
			Results []struct {
				Super   bool `json:"is_superuser"`
				Auditor bool `json:"is_system_auditor"`
			} `json:"results"`
		}
		mc, _, mb, err := get(prefix+"/me/", 1<<20)
		if err != nil {
			return fail(describeErr(ctx, err))
		}
		full := mc == http.StatusOK && json.Unmarshal(mb, &me) == nil && len(me.Results) > 0 && (me.Results[0].Super || me.Results[0].Auditor)
		if !full {
			ac, _, ab, err := get(prefix+"/jobs/?page_size=1", 8<<20)
			if err != nil {
				return fail(describeErr(ctx, err))
			}
			if m, ok := status(ac); !ok {
				return fail(m)
			}
			jr.Count = nil
			if json.Unmarshal(ab, &jr) != nil || jr.Count == nil {
				return fail("AWX iş listesi okunamadı")
			}
			if *jr.Count == 0 {
				return fail("AWX kullanıcısı hiçbir iş görmüyor: sistem denetçisi (System Auditor) yapın ya da iş şablonlarını görme izni verin")
			}
		}
	}
	msg := fmt.Sprintf("AWX çalışıyor: %d örnek", total)
	if off > 0 {
		msg += "; " + fmt.Sprintf("%d örnek devre dışı", off)
	}
	if n > 0 {
		msg += "; " + fmt.Sprintf("son %d dk: başarısız %d iş (sınır %d)", c.WindowMin, n, c.MaxFailed)
	}
	if v := strings.TrimSpace(p.Version); v != "" && len(v) <= 60 && !strings.ContainsAny(v, "<>{}\r\n\t") {
		msg += "; " + fmt.Sprintf("AWX sürümü %s", v)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
