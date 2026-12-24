package check

import (
	"context"
	"crypto/tls"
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

// Celery izleyicisi: Flower'ın HTTP API'si (varsayılan 5555). Okunanlar:
// /api/workers?status=true (işçi adı -> canlı mı; Flower olay akışındaki
// kalp atışından gelir, işçiye istek gitmez) ve max_queue verilirse
// /api/queues/length (kuyruk başına bekleyen ileti). Flower 2'de API
// kimlik doğrulaması olmadan kapalıdır (FLOWER_UNAUTHENTICATED_API);
// --basic-auth ile kullanıcı adı ve parola girilir. Flower, kapanan
// işçiyi yeniden başlayana dek çevrimdışı tutar; ölçeklenip kalıcı olarak
// kaldırılan işçiler için workers süzgeci ya da max_offline kullanılır.

type CeleryConfig struct {
	URL        string `json:"url"`               // ör. http://10.0.0.5:5555 (url_prefix dahil)
	Workers    string `json:"workers,omitempty"` // virgülle: tam ad (celery@web1) ya da @ sonrası makine adı
	MaxOffline int    `json:"max_offline,omitempty"`
	MinOnline  int    `json:"min_online,omitempty"`
	Queues     string `json:"queues,omitempty"` // virgülle kuyruk adı; boşsa hepsi
	MaxQueue   int    `json:"max_queue,omitempty"`
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type celeryChecker struct{}

func init() { Register("celery", celeryChecker{}) }

func (celeryChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CeleryConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Flower adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Flower adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Flower adresinde sorgu ya da kimlik olmamalı")
	}
	for _, f := range []*string{&c.Workers, &c.Queues} {
		list := caddyList(*f)
		if len(list) > 50 {
			return nil, invalid("En çok 50 ad girilebilir")
		}
		for _, n := range list {
			if !flinkNameOK(n) {
				return nil, invalid("Geçersiz ad: %s", n)
			}
		}
		*f = strings.Join(list, ",")
	}
	if c.MaxOffline < 0 || c.MaxOffline > 10000 {
		return nil, invalid("Çevrimdışı işçi sınırı 0-10000 arasında olmalı")
	}
	if c.MinOnline < 0 || c.MinOnline > 10000 {
		return nil, invalid("İşçi sınırı 0-10000 arasında olmalı")
	}
	if c.MaxQueue < 0 || c.MaxQueue > 100000000 {
		return nil, invalid("Kuyruk sınırı 0-100000000 arasında olmalı")
	}
	if c.MaxQueue == 0 {
		c.Queues = ""
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	return encode(c), nil
}

func (celeryChecker) Target(raw json.RawMessage) string {
	var c CeleryConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type celeryQueue struct {
	Name     string `json:"name"`
	Messages *int64 `json:"messages"`
}

type celeryState struct {
	Workers map[string]bool
	Queues  []celeryQueue // nil: okunmadı
}

func (celeryChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CeleryConfig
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
	get := func(path string, out any) *Result {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return &r
		}
		req.Header.Set("Accept", "application/json")
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = time.Since(start).Milliseconds()
			return &r
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		ping := time.Since(start).Milliseconds()
		if err != nil {
			return &Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}
		}
		switch {
		case resp.StatusCode == http.StatusUnauthorized:
			if c.Username == "" {
				return &Result{Up: false, PingMs: ping, Message: "Flower API kimlik istiyor (HTTP 401): --basic-auth kullanıcı adı ve parolasını girin ya da Flower'da FLOWER_UNAUTHENTICATED_API=true ayarlayın"}
			}
			return &Result{Up: false, PingMs: ping, Message: "Flower kimlik reddi (HTTP 401): kullanıcı adı ve parolayı denetleyin"}
		case resp.StatusCode == http.StatusForbidden:
			return &Result{Up: false, PingMs: ping, Message: "Flower erişimi reddetti (HTTP 403)"}
		case resp.StatusCode >= 300 && resp.StatusCode < 400:
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Flower yönlendirdi (HTTP %d): OAuth girişi açık olabilir, API için --basic-auth kullanın", resp.StatusCode)}
		case resp.StatusCode == http.StatusNotFound:
			return &Result{Up: false, PingMs: ping, Message: "Flower API bulunamadı (HTTP 404): adres Flower'ın kök adresi olmalı (url_prefix dahil)"}
		}
		if resp.StatusCode != http.StatusOK || json.Unmarshal(body, out) != nil {
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Flower API'si gibi görünmüyor (HTTP %d)", resp.StatusCode)}
		}
		return nil
	}
	var s celeryState
	if r := get("/api/workers?status=true", &s.Workers); r != nil {
		return *r
	}
	if c.MaxQueue > 0 {
		var q struct {
			Active []celeryQueue `json:"active_queues"`
		}
		if r := get("/api/queues/length", &q); r != nil {
			return *r
		}
		// Flower kuyruk adlarını işçilerden açılışta ve yenilemede öğrenir; sonradan
		// başlayan işçinin kuyruğu yenilenene dek görünmez (gerçek Flower 2.0 ölçümü).
		if celeryQueueMissing(c.Queues, q.Active) {
			var ignore map[string]any
			if get("/api/workers?refresh=1", &ignore) == nil {
				q.Active = nil
				if r := get("/api/queues/length", &q); r != nil {
					return *r
				}
			}
		}
		s.Queues = q.Active
		if s.Queues == nil {
			s.Queues = []celeryQueue{}
		}
	}
	return celeryVerdict(c, s, time.Since(start).Milliseconds())
}

// celeryQueueMissing süzgeçteki bir kuyruk listede yoksa doğru döner.
func celeryQueueMissing(filter string, qs []celeryQueue) bool {
	for _, want := range caddyList(filter) {
		found := false
		for _, q := range qs {
			if q.Name == want {
				found = true
				break
			}
		}
		if !found {
			return true
		}
	}
	return false
}

// celeryWorkerMatch işçi adını süzgeç ögesiyle eşler: tam ad ya da @ sonrası.
func celeryWorkerMatch(name, want string) bool {
	if name == want {
		return true
	}
	if i := strings.IndexByte(name, '@'); i >= 0 && name[i+1:] == want {
		return true
	}
	return false
}

func celeryShort(list []string) string {
	sort.Strings(list)
	more := ""
	if len(list) > 5 {
		more = fmt.Sprintf(" +%d", len(list)-5)
		list = list[:5]
	}
	return strings.Join(list, ", ") + more
}

// celeryVerdict işçi ve kuyruk durumunu değerlendirir (saf).
func celeryVerdict(c CeleryConfig, s celeryState, ping int64) Result {
	var bad []string
	online, total := 0, 0
	var offline []string
	if filter := caddyList(c.Workers); len(filter) > 0 {
		for _, want := range filter {
			found, alive := false, false
			for name, a := range s.Workers {
				if celeryWorkerMatch(name, want) {
					found = true
					alive = alive || a
				}
			}
			if !found {
				bad = append(bad, fmt.Sprintf("işçi bulunamadı: %s", want))
				continue
			}
			total++
			if alive {
				online++
			} else {
				offline = append(offline, want)
			}
		}
	} else {
		for name, a := range s.Workers {
			total++
			if a {
				online++
			} else {
				offline = append(offline, name)
			}
		}
		if total == 0 {
			bad = append(bad, "Flower hiç işçi görmüyor (işçiler -E ile olay göndermeli)")
		}
	}
	if len(offline) > c.MaxOffline {
		if len(caddyList(c.Workers)) > 0 {
			bad = append(bad, fmt.Sprintf("%d çevrimdışı işçi (sınır %d): %s", len(offline), c.MaxOffline, celeryShort(offline)))
		} else {
			// Flower kapanan işçiyi (ör. yeniden kurulan kapsayıcının eski adı) listeden düşürmez.
			bad = append(bad, fmt.Sprintf("%d çevrimdışı işçi (sınır %d): %s; Flower kapanan işçiyi unutmaz, --purge_offline_workers ya da işçi süzgeci kullanın", len(offline), c.MaxOffline, celeryShort(offline)))
		}
	}
	if c.MinOnline > 0 && online < c.MinOnline {
		bad = append(bad, fmt.Sprintf("%d çevrimiçi işçi (en az %d)", online, c.MinOnline))
	}
	var longest int64 = -1
	longestName := ""
	if s.Queues != nil {
		check := func(q celeryQueue) {
			if q.Messages == nil {
				return
			}
			if *q.Messages > longest {
				longest, longestName = *q.Messages, q.Name
			}
			if *q.Messages > int64(c.MaxQueue) {
				bad = append(bad, fmt.Sprintf("kuyruk %s: %d bekleyen ileti (sınır %d)", q.Name, *q.Messages, c.MaxQueue))
			}
		}
		if filter := caddyList(c.Queues); len(filter) > 0 {
			for _, want := range filter {
				found := false
				for _, q := range s.Queues {
					if q.Name == want {
						found = true
						check(q)
					}
				}
				if !found {
					bad = append(bad, fmt.Sprintf("kuyruk bulunamadı: %s (yalnız işçilerin dinlediği kuyruklar görünür)", want))
				}
			}
		} else {
			for _, q := range s.Queues {
				check(q)
			}
		}
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Celery sağlıksız: " + strings.Join(bad, ", ")}
	}
	msg := fmt.Sprintf("Celery sağlıklı: %d/%d işçi çevrimiçi", online, total)
	if longest >= 0 {
		msg += fmt.Sprintf(", en uzun kuyruk %s %d", longestName, longest)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
