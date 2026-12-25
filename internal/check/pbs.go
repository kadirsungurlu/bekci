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
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Proxmox Backup Server izleyicisi (varsayılan 8007). Kimlik: API belirteci,
// Authorization: PBSAPIToken=<kullanici@realm!ad>:<sır>; Audit rolü yeter
// (görevlerin hepsini görmek için /system/tasks üzerinde Sys.Audit).
//   - GET /api2/json/status/datastore-usage: süzgeçteki (boşsa tüm) datastore'ların
//     doluluğu used/total; max_used_pct > 0 ise aşan down; error alanı dolu datastore down.
//   - failed_hours > 0 ise GET /api2/json/nodes/localhost/tasks?errors=1&since=<unix>:
//     durumu OK olmayan, bitmiş görevler (yedek, doğrulama, çöp toplama, budama, eşitleme).
//     "WARNINGS: n" uyarıdır, iletiye yazılır; diğerleri başarısız sayılır ve down.
//     Görevin datastore'u worker_id'nin ':' öncesidir, "syncjob"da üçüncü parçadır
//     (uzak:uzak-depo:yerel-depo:ad-alanı:iş); süzgeç görevlere de uygulanır.
//     API since'i başlangıca göre süzer: uzun süren görev kaçmasın diye 48 saat
//     geriden istenir, pencere bitiş zamanına göre uygulanır.
//     Sys.Audit yoksa liste sessizce eksik gelir; bu yüzden önce
//     GET /api2/json/access/permissions?path=/system/tasks denetlenir, yoksa down.

type PBSConfig struct {
	URL         string `json:"url"`      // ör. https://pbs.example.com:8007
	TokenID     string `json:"token_id"` // kullanici@realm!belirtec
	TokenSecret string `json:"token_secret"`
	Datastores  string `json:"datastores"` // virgülle; boş = tümü
	MaxUsedPct  int    `json:"max_used_pct"`
	FailedHours int    `json:"failed_hours"`
	IgnoreTLS   bool   `json:"ignore_tls"`
}

type pbsChecker struct{}

func init() { Register("pbs", pbsChecker{}) }

var pbsStoreRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,63}$`)

func (pbsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c PBSConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL, _, _ = strings.Cut(strings.TrimSpace(c.URL), "#") // yapıştırılan sayfa adresi (/#DataStore-x)
	c.URL = strings.TrimRight(c.URL, "/")
	c.URL = strings.TrimSuffix(c.URL, "/api2/json")
	if c.URL == "" {
		return nil, invalid("Proxmox Backup Server adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Proxmox Backup Server adresi yalnız şema, ad ve bağlantı noktası içermeli (ör. https://pbs:8007)")
	}
	c.URL = u.Scheme + "://" + u.Host
	c.TokenID = strings.TrimSpace(c.TokenID)
	c.TokenSecret = strings.TrimSpace(c.TokenSecret)
	if !pveTokenRe.MatchString(c.TokenID) {
		return nil, invalid("API belirteci kimliği kullanici@realm!belirtec biçiminde olmalı")
	}
	if c.TokenSecret == "" || len(c.TokenSecret) > 128 || strings.ContainsAny(c.TokenSecret, " \t\r\n") {
		return nil, invalid("API belirteci sırrı gerekli")
	}
	var stores []string
	seen := map[string]bool{}
	for _, s := range strings.Split(c.Datastores, ",") {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		if !pbsStoreRe.MatchString(s) {
			return nil, invalid("Datastore adı geçersiz: %s", s)
		}
		seen[s] = true
		stores = append(stores, s)
	}
	if len(stores) > 50 {
		return nil, invalid("En çok 50 datastore seçilebilir")
	}
	c.Datastores = strings.Join(stores, ",")
	if c.MaxUsedPct < 0 || c.MaxUsedPct > 100 {
		return nil, invalid("Datastore doluluk sınırı 0 ile 100 arasında olmalı")
	}
	if c.FailedHours < 0 || c.FailedHours > 720 {
		return nil, invalid("Başarısız görev penceresi 0 ile 720 saat arasında olmalı")
	}
	return encode(c), nil
}

func (pbsChecker) Target(raw json.RawMessage) string {
	var c PBSConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (pbsChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c PBSConfig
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
	get := func(path string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api2/json"+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Authorization", "PBSAPIToken="+c.TokenID+":"+c.TokenSecret)
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return resp.StatusCode, body, nil
	}
	start := time.Now()
	code, body, err := get("/status/datastore-usage")
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	httpFail := func(code int) Result {
		switch {
		case code == http.StatusUnauthorized:
			return fail("Proxmox Backup Server belirteci reddetti (HTTP 401): belirteç kimliğini ve sırrını denetleyin")
		case code == http.StatusForbidden:
			return fail("Proxmox Backup Server yetki vermedi (HTTP 403): belirtece Audit rolü verin")
		case code == http.StatusNotFound:
			return fail("Proxmox Backup Server API ucu bulunamadı (HTTP 404): adres Proxmox Backup Server değil olabilir")
		case code >= 300 && code < 400:
			return fail(fmt.Sprintf("Proxmox Backup Server yönlendirdi (HTTP %d): adresi (https://...:8007) denetleyin", code))
		}
		return fail(fmt.Sprintf("Proxmox Backup Server yanıtı HTTP %d", code))
	}
	if code == http.StatusBadRequest {
		// tek bir datastore'un dizini yoksa uç bütünüyle 400 döner, neden gövdede
		if e := pbsClip(string(body), 100); e != "" {
			return fail(fmt.Sprintf("Proxmox Backup Server datastore durumunu veremedi (HTTP 400): %s", e))
		}
	}
	if code != http.StatusOK {
		return httpFail(code)
	}
	var du struct {
		Data []struct {
			Store string   `json:"store"`
			Total *float64 `json:"total"`
			Used  *float64 `json:"used"`
			Error string   `json:"error"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &du) != nil || du.Data == nil {
		return fail("Proxmox Backup Server yanıtı okunamadı: adres Proxmox Backup Server değil olabilir")
	}
	want := map[string]bool{}
	for _, s := range strings.Split(c.Datastores, ",") {
		if s != "" {
			want[s] = true
		}
	}
	found := map[string]bool{}
	var problems, notes []string
	worst, worstStore := -1.0, ""
	count := 0
	for _, d := range du.Data {
		if len(want) > 0 && !want[d.Store] {
			continue
		}
		found[d.Store] = true
		count++
		if e := pbsClip(d.Error, 100); e != "" {
			problems = append(problems, fmt.Sprintf("Datastore %s hatası: %s", d.Store, e))
			continue
		}
		if d.Total == nil || d.Used == nil || *d.Total <= 0 {
			continue
		}
		pct := *d.Used / *d.Total * 100
		if pct > worst {
			worst, worstStore = pct, d.Store
		}
		if c.MaxUsedPct > 0 && pct > float64(c.MaxUsedPct) {
			problems = append(problems, fmt.Sprintf("Datastore %s %%%.0f dolu, sınır %%%d", d.Store, pct, c.MaxUsedPct))
		}
	}
	for s := range want {
		if !found[s] {
			problems = append(problems, fmt.Sprintf("Datastore bulunamadı: %s", s))
		}
	}
	if len(want) == 0 && count == 0 {
		return fail("Proxmox Backup Server datastore listesi boş: belirtecin Datastore.Audit yetkisini denetleyin")
	}
	notes = append(notes, fmt.Sprintf("Datastore %d", count))
	if worstStore != "" {
		notes = append(notes, fmt.Sprintf("en dolu %s %%%.0f", worstStore, worst))
	}
	if c.FailedHours > 0 {
		code, body, err := get("/access/permissions?path=/system/tasks")
		if err != nil {
			return fail(describeErr(ctx, err))
		}
		var perm struct {
			Data map[string]map[string]any `json:"data"`
		}
		if code == http.StatusOK && json.Unmarshal(body, &perm) == nil && perm.Data != nil {
			if _, ok := perm.Data["/system/tasks"]["Sys.Audit"]; !ok {
				return fail("Proxmox Backup Server görevleri görünmüyor: belirtece /system/tasks üzerinde Audit rolü verin ya da görev penceresini 0 yapın")
			}
		}
		since := time.Now().Add(-time.Duration(c.FailedHours) * time.Hour).Unix()
		code, body, err = get("/nodes/localhost/tasks?errors=1&limit=500&since=" + strconv.FormatInt(since-48*3600, 10))
		if err != nil {
			return fail(describeErr(ctx, err))
		}
		if code != http.StatusOK {
			return httpFail(code)
		}
		var tl struct {
			Data []struct {
				Type    string `json:"worker_type"`
				ID      string `json:"worker_id"`
				Start   int64  `json:"starttime"`
				EndTime *int64 `json:"endtime"`
				Status  string `json:"status"`
			} `json:"data"`
		}
		if json.Unmarshal(body, &tl) != nil || tl.Data == nil {
			return fail("Proxmox Backup Server görev listesi okunamadı")
		}
		failed, warned := 0, 0
		var first []string
		for _, t := range tl.Data {
			st := strings.TrimSpace(t.Status)
			end := t.Start
			if t.EndTime != nil {
				end = *t.EndTime
			}
			if end < since || st == "" || st == "OK" {
				continue
			}
			if len(want) > 0 && !want[pbsTaskStore(t.Type, t.ID)] {
				continue
			}
			if strings.HasPrefix(st, "WARNINGS") {
				warned++
				continue
			}
			failed++
			if len(first) < 5 {
				first = append(first, fmt.Sprintf("%s %s: %s", t.Type, t.ID, pbsClip(st, 80)))
			}
		}
		if failed > 0 {
			problems = append(problems, fmt.Sprintf("son %d saatte %d başarısız görev (%s)", c.FailedHours, failed, strings.Join(first, ", ")))
		}
		if warned > 0 {
			notes = append(notes, fmt.Sprintf("%d görev uyarılı", warned))
		}
	}
	info := strings.Join(notes, "; ")
	if len(problems) > 0 {
		return fail(fmt.Sprintf("Proxmox Backup Server sorunlu: %s; %s", strings.Join(problems, "; "), info))
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Proxmox Backup Server çalışıyor: %s", info)}
}

// pbsTaskStore görevin yerel datastore'u.
func pbsTaskStore(typ, id string) string {
	parts := strings.Split(id, ":")
	if typ == "syncjob" && len(parts) >= 3 {
		return parts[2]
	}
	return parts[0]
}

// pbsClip boşlukları tek satıra indirir, sondaki ':' ayracını atar, n karakterde keser.
func pbsClip(s string, n int) string {
	s = strings.TrimRight(strings.Join(strings.Fields(s), " "), ": ")
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
