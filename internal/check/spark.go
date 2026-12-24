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

// Apache Spark standalone master izleyicisi: master web arayüzünün /json/
// ucu (varsayılan port 8080). Master durumu ALIVE değilse (HA kurulumunda
// STANDBY yalnız allow_standby ile kabul edilir) çalışmıyor sayılır. ALIVE
// işçi sayısı min_workers altına düşerse, check_dead açıkken DEAD işçi sayısı
// max_dead'i aşarsa ya da apps ile adı verilen uygulama RUNNING değilse
// çalışmıyor sayılır.

const sparkJSONPath = "/json/"

type SparkConfig struct {
	URL          string `json:"url"`            // ör. http://10.0.0.5:8080
	Apps         string `json:"apps,omitempty"` // virgülle ayrılmış uygulama adı ya da kimliği
	MinWorkers   int    `json:"min_workers,omitempty"`
	CheckDead    bool   `json:"check_dead,omitempty"`
	MaxDead      int    `json:"max_dead,omitempty"`
	AllowStandby bool   `json:"allow_standby,omitempty"`
	Username     string `json:"username,omitempty"`
	Password     string `json:"password,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type sparkChecker struct{}

func init() { Register("spark", sparkChecker{}) }

func (sparkChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c SparkConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Spark adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Spark adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Spark adresinde sorgu ya da kimlik olmamalı")
	}
	list := caddyList(c.Apps)
	if len(list) > 50 {
		return nil, invalid("En çok 50 uygulama adı girilebilir")
	}
	for _, n := range list {
		if !flinkNameOK(n) {
			return nil, invalid("Geçersiz uygulama adı: %s", n)
		}
	}
	c.Apps = strings.Join(list, ",")
	if c.MinWorkers < 0 || c.MinWorkers > 10000 {
		return nil, invalid("İşçi sınırı 0-10000 arasında olmalı")
	}
	if c.MaxDead < 0 || c.MaxDead > 10000 {
		return nil, invalid("Ölü işçi sınırı 0-10000 arasında olmalı")
	}
	if !c.CheckDead {
		c.MaxDead = 0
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

func (sparkChecker) Target(raw json.RawMessage) string {
	var c SparkConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type sparkWorker struct {
	ID    string `json:"id"`
	Host  string `json:"host"`
	State string `json:"state"`
}

type sparkApp struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"`
}

type sparkMaster struct {
	URL          string        `json:"url"`
	Status       *string       `json:"status"`
	Workers      []sparkWorker `json:"workers"`
	AliveWorkers *int          `json:"aliveworkers"`
	Cores        int           `json:"cores"`
	CoresUsed    int           `json:"coresused"`
	ActiveApps   []sparkApp    `json:"activeapps"`
}

func (sparkChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c SparkConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+sparkJSONPath, nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	if c.Username != "" {
		req.SetBasicAuth(c.Username, c.Password)
	}
	resp, err := client.Do(req)
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Spark yetki reddi (HTTP %d): kullanıcı adı ve parolayı denetleyin", resp.StatusCode)}
	}
	var m sparkMaster
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &m) != nil || m.Status == nil || m.AliveWorkers == nil {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Spark master /json/ ucu gibi görünmüyor (HTTP %d)", resp.StatusCode)}
	}
	return sparkVerdict(c, m, ping)
}

// sparkVerdict master durumunu, işçileri ve uygulamaları değerlendirir (saf).
func sparkVerdict(c SparkConfig, m sparkMaster, ping int64) Result {
	status := strings.ToUpper(*m.Status)
	if status == "STANDBY" {
		if c.AllowStandby {
			return Result{Up: true, PingMs: ping, Message: "Spark master yedekte (STANDBY)"}
		}
		return Result{Up: false, PingMs: ping, Message: "Spark master yedekte (STANDBY): HA kurulumunda yedek master için 'Yedek master kabul' seçeneğini açın"}
	}
	if status != "ALIVE" {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Spark master durumu %s", status)}
	}
	var bad []string
	alive := *m.AliveWorkers
	if c.MinWorkers > 0 && alive < c.MinWorkers {
		bad = append(bad, fmt.Sprintf("%d çalışan işçi (en az %d)", alive, c.MinWorkers))
	}
	dead := 0
	var deadHosts []string
	// Aynı makinede yeniden başlayan işçinin eski DEAD kaydı Spark'ta bir süre
	// kalır (gerçek Spark 4.0, SAĞLAM-38): o makinede canlı işçi varsa sayılmaz.
	aliveHost := map[string]bool{}
	for _, w := range m.Workers {
		if strings.ToUpper(w.State) == "ALIVE" {
			aliveHost[w.Host] = true
		}
	}
	for _, w := range m.Workers {
		if strings.ToUpper(w.State) == "DEAD" && !aliveHost[w.Host] {
			dead++
			if len(deadHosts) < 5 {
				deadHosts = append(deadHosts, w.Host)
			}
		}
	}
	if c.CheckDead && dead > c.MaxDead {
		if dead > 5 {
			deadHosts = append(deadHosts, "...")
		}
		bad = append(bad, fmt.Sprintf("%d ölü işçi (sınır %d): %s", dead, c.MaxDead, strings.Join(deadHosts, ", ")))
	}
	for _, n := range caddyList(c.Apps) {
		var app *sparkApp
		for i := range m.ActiveApps {
			a := &m.ActiveApps[i]
			if a.ID == n || a.Name == n {
				// Aynı adla birden çok uygulama varsa RUNNING olanı yeğle.
				if app == nil || strings.ToUpper(a.State) == "RUNNING" {
					app = a
				}
			}
		}
		if app == nil {
			bad = append(bad, fmt.Sprintf("%s (çalışmıyor)", n))
			continue
		}
		if st := strings.ToUpper(app.State); st != "RUNNING" {
			bad = append(bad, fmt.Sprintf("%s (%s)", n, st))
		}
	}
	// Çalışan işçi yokken uygulamalar WAITING kalır (gerçek Spark 4.0, SAĞLAM-38).
	if alive == 0 && len(m.ActiveApps) > 0 && c.MinWorkers == 0 {
		bad = append(bad, fmt.Sprintf("çalışan işçi yok, %d uygulama bekliyor", len(m.ActiveApps)))
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Spark sağlıksız: " + strings.Join(bad, ", ")}
	}
	msg := fmt.Sprintf("Spark sağlıklı: %d çalışan işçi, %d/%d çekirdek kullanımda, %d etkin uygulama", alive, m.CoresUsed, m.Cores, len(m.ActiveApps))
	if dead > 0 {
		msg += fmt.Sprintf(", %d ölü işçi", dead)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
