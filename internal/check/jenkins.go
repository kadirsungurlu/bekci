package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Jenkins izleyicisi: GET /computer/api/json ile düğümler (yerleşik düğüm
// dahil) okunur; çevrimdışı düğüm sayısı max_offline sınırını aşarsa
// çalışmıyor. Elle geçici çevrimdışı alınan düğümler (temporarilyOffline)
// count_temp_offline açık değilse sayılmaz. Düğüm süzgeci verilirse yalnız
// onlar sayılır, bulunamayan düğüm çalışmıyor sayılır. İsteğe bağlı
// GET /queue/api/json ile kuyruk: bekleyen iş sayısı max_queue sınırını,
// en eski işin bekleme süresi max_wait_min sınırını aşarsa çalışmıyor
// (0 = kapalı). Kimlik kullanıcı adı + API belirteci (Basic, belirteç sır).

type JenkinsConfig struct {
	URL              string `json:"url"`             // ör. https://ci.example.com ya da https://x/jenkins
	Nodes            string `json:"nodes,omitempty"` // virgülle ayrılmış düğüm adları
	MaxOffline       int    `json:"max_offline"`
	CountTempOffline bool   `json:"count_temp_offline,omitempty"`
	MaxQueue         int    `json:"max_queue,omitempty"`
	MaxWaitMin       int    `json:"max_wait_min,omitempty"`
	Username         string `json:"username,omitempty"`
	Token            string `json:"token,omitempty"`
	IgnoreTLS        bool   `json:"ignore_tls"`
}

type jenkinsChecker struct{}

func init() { Register("jenkins", jenkinsChecker{}) }

func (jenkinsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c JenkinsConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Jenkins adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Jenkins adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Jenkins adresinde sorgu ya da kimlik olmamalı")
	}
	list := caddyList(c.Nodes)
	if len(list) > 50 {
		return nil, invalid("En çok 50 düğüm adı girilebilir")
	}
	for _, n := range list {
		if len(n) > 255 || strings.ContainsAny(n, "\t\r\n\"") {
			return nil, invalid("Düğüm adı geçersiz")
		}
	}
	c.Nodes = strings.Join(list, ",")
	if c.MaxOffline < 0 || c.MaxOffline > 10000 {
		return nil, invalid("Çevrimdışı düğüm sınırı 0-10000 arasında olmalı")
	}
	if c.MaxQueue < 0 || c.MaxQueue > 100000 {
		return nil, invalid("Kuyruk sınırı 0-100000 arasında olmalı")
	}
	if c.MaxWaitMin < 0 || c.MaxWaitMin > 10080 {
		return nil, invalid("Bekleme sınırı 0-10080 dakika arasında olmalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Token = ""
	}
	return encode(c), nil
}

func (jenkinsChecker) Target(raw json.RawMessage) string {
	var c JenkinsConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type jenkinsComputer struct {
	DisplayName        string `json:"displayName"`
	Offline            bool   `json:"offline"`
	TemporarilyOffline bool   `json:"temporarilyOffline"`
	OfflineCauseReason string `json:"offlineCauseReason"`
}

type jenkinsQueueItem struct {
	InQueueSince int64 `json:"inQueueSince"` // ms
	Stuck        bool  `json:"stuck"`
	Task         struct {
		Name string `json:"name"`
	} `json:"task"`
}

func (jenkinsChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c JenkinsConfig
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
	get := func(path string) (int, http.Header, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, nil, err
		}
		req.Header.Set("Accept", "application/json")
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, nil, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		return resp.StatusCode, resp.Header, body, err
	}
	start := time.Now()
	code, hdr, body, err := get("/computer/api/json?tree=computer[displayName,offline,temporarilyOffline,offlineCauseReason]")
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		return Result{Up: false, PingMs: ping, Message: jenkinsDenied(c.Username, code)}
	}
	var set struct {
		Computer *[]jenkinsComputer `json:"computer"`
	}
	if code != http.StatusOK || json.Unmarshal(body, &set) != nil || set.Computer == nil {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Jenkins API'si gibi görünmüyor (HTTP %d)", code)}
	}
	var queue []jenkinsQueueItem
	if c.MaxQueue > 0 || c.MaxWaitMin > 0 {
		code, _, body, err := get("/queue/api/json?tree=items[inQueueSince,stuck,task[name]]")
		if err != nil {
			return down(describeErr(ctx, err))
		}
		var q struct {
			Items *[]jenkinsQueueItem `json:"items"`
		}
		if code != http.StatusOK || json.Unmarshal(body, &q) != nil || q.Items == nil {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Jenkins kuyruğu okunamadı (HTTP %d)", code)}
		}
		queue = *q.Items
	}
	return jenkinsVerdict(c, hdr.Get("X-Jenkins"), *set.Computer, queue, time.Now(), ping)
}

// jenkinsVerdict düğüm ve kuyruk durumunu sınırlarla karşılaştırır (saf).
func jenkinsVerdict(c JenkinsConfig, version string, computers []jenkinsComputer, queue []jenkinsQueueItem, now time.Time, ping int64) Result {
	byName := map[string]jenkinsComputer{}
	for _, pc := range computers {
		byName[pc.DisplayName] = pc
	}
	nodes := computers
	if filter := caddyList(c.Nodes); len(filter) > 0 {
		var missing []string
		nodes = nil
		for _, n := range filter {
			pc, ok := byName[n]
			if !ok {
				missing = append(missing, n)
				continue
			}
			nodes = append(nodes, pc)
		}
		if len(missing) > 0 {
			return Result{Up: false, PingMs: ping, Message: "Jenkins düğümü bulunamadı: " + caddyNames(missing)}
		}
	}
	var offline, temp []string
	reason := ""
	for _, pc := range nodes {
		if !pc.Offline {
			continue
		}
		if pc.TemporarilyOffline && !c.CountTempOffline {
			temp = append(temp, pc.DisplayName)
			continue
		}
		offline = append(offline, pc.DisplayName)
		if reason == "" {
			reason = kcTrace(pc.OfflineCauseReason)
		}
	}
	head := "Jenkins"
	if version != "" {
		head += " " + version
	}
	head = fmt.Sprintf("%s: %d düğüm", head, len(nodes))
	if len(temp) > 0 {
		head = fmt.Sprintf("%s; geçici çevrimdışı: %s", head, caddyNames(temp))
	}
	if n := len(offline); n > c.MaxOffline {
		msg := fmt.Sprintf("Jenkins: %d çevrimdışı düğüm (sınır %d): %s", n, c.MaxOffline, caddyNames(offline))
		if reason != "" {
			msg += "; neden: " + reason
		}
		return Result{Up: false, PingMs: ping, Message: msg}
	} else if n > 0 {
		head = fmt.Sprintf("%s; %d çevrimdışı düğüm, sınır içinde: %s", head, n, caddyNames(offline))
	}
	if c.MaxQueue > 0 || c.MaxWaitMin > 0 {
		oldest, oldestName := int64(0), ""
		for _, it := range queue {
			if it.InQueueSince > 0 && (oldest == 0 || it.InQueueSince < oldest) {
				oldest, oldestName = it.InQueueSince, it.Task.Name
			}
		}
		waitMin := 0
		if oldest > 0 {
			if d := now.Sub(time.UnixMilli(oldest)); d > 0 {
				waitMin = int(d / time.Minute)
			}
		}
		if c.MaxQueue > 0 && len(queue) > c.MaxQueue {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Jenkins kuyruğunda %d iş bekliyor (sınır %d)", len(queue), c.MaxQueue)}
		}
		if c.MaxWaitMin > 0 && waitMin > c.MaxWaitMin {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Jenkins kuyruğunda %s %d dakikadır bekliyor (sınır %d dk)", oldestName, waitMin, c.MaxWaitMin)}
		}
		head = fmt.Sprintf("%s; kuyrukta %d iş", head, len(queue))
		if waitMin > 0 {
			head = fmt.Sprintf("%s, en eski %d dk", head, waitMin)
		}
	}
	return Result{Up: true, PingMs: ping, Message: head}
}

// jenkinsDenied 401/403 iletisi: kimlik girilmemişse (anonim okuma kapalı) bunu söyler.
func jenkinsDenied(user string, code int) string {
	if user == "" {
		return fmt.Sprintf("Jenkins kimlik istiyor (HTTP %d): anonim okuma kapalı, kullanıcı adı ve API belirteci girin", code)
	}
	return fmt.Sprintf("Jenkins yetki reddi (HTTP %d): kullanıcı adı ve API belirtecini denetleyin", code)
}
