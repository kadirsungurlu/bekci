package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// SABnzbd (Usenet indirme istemcisi, varsayılan 8080). GET /api?mode=queue&output=json&apikey=
// kuyruğu verir: {"queue":{"status","paused","diskspace1","diskspace2" (GB, metin),
// "noofslots_total","speed","version"}}. Yanlış anahtar HTTP 200 ile {"status":false,"error"}
// döner. Duraklatılmış kuyruk iletiye yazılır (paused_down ile down). diskspace1 (geçici
// klasör) ve diskspace2 (tamamlanan klasör) en küçüğü min_free_gb altına inince down.
// mode=warnings uyarı sayısı iletiye eklenir (okunamazsa atlanır). Yönlendirme izlenmez;
// alt yol (ör. /sabnzbd) adreste yazılır.

type SabnzbdConfig struct {
	URL        string  `json:"url"` // ör. http://sab:8080
	APIKey     string  `json:"api_key"`
	MinFreeGB  float64 `json:"min_free_gb"`
	PausedDown bool    `json:"paused_down"`
	IgnoreTLS  bool    `json:"ignore_tls"`
}

type sabnzbdChecker struct{}

func init() { Register("sabnzbd", sabnzbdChecker{}) }

func (sabnzbdChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c SabnzbdConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "api", "config", "wizard", "status", "queue", "history", "login", "logout")
	if c.URL == "" {
		return nil, invalid("SABnzbd adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("SABnzbd adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	if c.APIKey == "" {
		return nil, invalid("SABnzbd API anahtarı gerekli")
	}
	if len(c.APIKey) > 256 || strings.ContainsAny(c.APIKey, "\r\n&#") {
		return nil, invalid("SABnzbd API anahtarı geçersiz")
	}
	if c.MinFreeGB < 0 || c.MinFreeGB > 1000000 {
		return nil, invalid("SABnzbd en az boş alan 0-1000000 GB olmalı")
	}
	return encode(c), nil
}

func (sabnzbdChecker) Target(raw json.RawMessage) string {
	var c SabnzbdConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// sabNum SABnzbd'nin metin ya da sayı olarak verdiği değeri okur.
func sabNum(raw json.RawMessage) (float64, bool) {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		return f, err == nil
	}
	var f float64
	if json.Unmarshal(raw, &f) == nil {
		return f, true
	}
	return 0, false
}

func (sabnzbdChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c SabnzbdConfig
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
	get := func(mode string) (int, []byte, error) {
		q := url.Values{"mode": {mode}, "output": {"json"}, "apikey": {c.APIKey}}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api?"+q.Encode(), nil)
		if err != nil {
			return 0, nil, err
		}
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
	code, body, err := get("queue")
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	switch {
	// SABnzbd 5 yanlış anahtarı 403 + düz metinle bildirir.
	case code == http.StatusForbidden && strings.Contains(strings.ToLower(string(body)), "api key"):
		return fail(fmt.Sprintf("SABnzbd API anahtarı reddedildi: %s", truncate(strings.TrimSpace(string(body)), 120)))
	case code == http.StatusForbidden && strings.Contains(strings.ToLower(string(body)), "hostname verification"):
		return fail("SABnzbd bu alan adını kabul etmiyor (HTTP 403): adı host_whitelist ayarına ekleyin")
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fail(fmt.Sprintf("SABnzbd erişimi reddetti (HTTP %d): adresi ve yerel ağ erişim ayarını denetleyin", code))
	case code == http.StatusNotFound:
		return fail("SABnzbd API ucu bulunamadı (HTTP 404): adresi ve alt yolu (ör. /sabnzbd) denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("SABnzbd yönlendirdi (HTTP %d): adresi denetleyin", code))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("SABnzbd yanıtı HTTP %d", code))
	}
	var r struct {
		Status any    `json:"status"`
		Error  string `json:"error"`
		Queue  *struct {
			Status  string          `json:"status"`
			Paused  bool            `json:"paused"`
			Disk1   json.RawMessage `json:"diskspace1"`
			Disk2   json.RawMessage `json:"diskspace2"`
			Slots   int             `json:"noofslots_total"`
			Speed   string          `json:"speed"`
			Version string          `json:"version"`
		} `json:"queue"`
	}
	if json.Unmarshal(body, &r) != nil {
		return fail("SABnzbd yanıtı okunamadı: adres SABnzbd değil olabilir")
	}
	if r.Queue == nil {
		if e := strings.TrimSpace(r.Error); e != "" {
			if len(e) > 120 {
				e = e[:120]
			}
			return fail(fmt.Sprintf("SABnzbd API anahtarı reddedildi: %s", e))
		}
		return fail("SABnzbd yanıtı okunamadı: adres SABnzbd değil olabilir")
	}
	q := r.Queue
	var notes []string
	if q.Version != "" {
		notes = append(notes, fmt.Sprintf("SABnzbd sürüm %s", q.Version))
	}
	notes = append(notes, fmt.Sprintf("SABnzbd kuyruk %d", q.Slots))
	if q.Speed != "" && !q.Paused && q.Slots > 0 {
		notes = append(notes, fmt.Sprintf("SABnzbd hız %s", strings.TrimSpace(q.Speed)))
	}
	free, haveFree := -1.0, false
	for _, d := range []json.RawMessage{q.Disk1, q.Disk2} {
		if f, ok := sabNum(d); ok && (!haveFree || f < free) {
			free, haveFree = f, true
		}
	}
	if haveFree {
		notes = append(notes, fmt.Sprintf("SABnzbd boş %.1f GB", free))
	}
	if _, wb, err := get("warnings"); err == nil {
		var w struct {
			Warnings []json.RawMessage `json:"warnings"`
		}
		if json.Unmarshal(wb, &w) == nil && len(w.Warnings) > 0 {
			notes = append(notes, fmt.Sprintf("SABnzbd %d uyarı", len(w.Warnings)))
		}
	}
	info := strings.Join(notes, "; ")
	paused := q.Paused || strings.EqualFold(q.Status, "Paused")
	switch {
	case c.MinFreeGB > 0 && !haveFree:
		return fail(fmt.Sprintf("SABnzbd boş alan bilgisi vermedi: %s", info))
	case c.MinFreeGB > 0 && free < c.MinFreeGB:
		return fail(fmt.Sprintf("SABnzbd boş alan %.1f GB, sınır %.1f GB: %s", free, c.MinFreeGB, info))
	case paused && c.PausedDown:
		return fail(fmt.Sprintf("SABnzbd kuyruğu duraklatılmış: %s", info))
	case paused:
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("SABnzbd kuyruğu duraklatılmış: %s", info)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("SABnzbd çalışıyor: %s", info)}
}
