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

// Nextcloud izleyicisi. Önce status.php okunur (kimliksiz): kurulum
// tamamlanmamışsa, bakım kipindeyse ya da veritabanı yükseltmesi bekliyorsa
// (needsDbUpgrade, "occ upgrade" çalıştırılmamış) çalışmıyor sayılır.
// Belirteç (serverinfo uygulamasının token ayarı) verilirse serverinfo ucu
// NC-Token başlığıyla okunur: veri klasörünün boş alanı min_free_gb altına
// inerse çalışmıyor; çekirdek ve uygulama güncellemeleri iletide görünür,
// updates_down açıksa güncelleme varken de çalışmıyor sayılır.

type NextcloudConfig struct {
	URL         string  `json:"url"` // ör. https://bulut.example.com ya da .../nextcloud
	Token       string  `json:"token,omitempty"`
	MinFreeGB   float64 `json:"min_free_gb"`
	UpdatesDown bool    `json:"updates_down"`
	IgnoreTLS   bool    `json:"ignore_tls"`
}

type nextcloudChecker struct{}

func init() { Register("nextcloud", nextcloudChecker{}) }

func (nextcloudChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c NextcloudConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimSuffix(c.URL, "/status.php")
	if c.URL == "" {
		return nil, invalid("Nextcloud adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Nextcloud adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Nextcloud adresinde sorgu ya da kimlik olmamalı")
	}
	c.Token = strings.TrimSpace(c.Token)
	if strings.ContainsAny(c.Token, "\r\n") || len(c.Token) > 500 {
		return nil, invalid("Geçersiz Nextcloud belirteci")
	}
	if c.MinFreeGB < 0 || c.MinFreeGB > 1000000 {
		return nil, invalid("En az boş alan 0-1000000 GB arasında olmalı")
	}
	if c.Token == "" && (c.MinFreeGB > 0 || c.UpdatesDown) {
		return nil, invalid("Boş alan ve güncelleme denetimi için serverinfo belirteci gerekli")
	}
	return encode(c), nil
}

func (nextcloudChecker) Target(raw json.RawMessage) string {
	var c NextcloudConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type nextcloudStatus struct {
	Installed      *bool  `json:"installed"`
	Maintenance    bool   `json:"maintenance"`
	NeedsDbUpgrade bool   `json:"needsDbUpgrade"`
	VersionString  string `json:"versionstring"`
	ProductName    string `json:"productname"`
}

type nextcloudInfo struct {
	Ocs struct {
		Data struct {
			Nextcloud struct {
				System struct {
					FreeSpace *float64 `json:"freespace"`
					Apps      *struct {
						Updates float64 `json:"num_updates_available"`
					} `json:"apps"`
					Update *struct {
						Available bool   `json:"available"`
						Version   string `json:"available_version"`
					} `json:"update"`
				} `json:"system"`
			} `json:"nextcloud"`
		} `json:"data"`
	} `json:"ocs"`
}

// nextcloudSys serverinfo yanıtının kullandığımız özeti (saf ayrıştırma).
type nextcloudSys struct {
	Free       float64 // bayt; -1 bilinmiyor
	AppUpdates int
	Core       string // boş = çekirdek güncellemesi yok ya da bilinmiyor
}

func nextcloudParseInfo(b []byte) (nextcloudSys, bool) {
	var i nextcloudInfo
	if json.Unmarshal(b, &i) != nil {
		return nextcloudSys{}, false
	}
	s := i.Ocs.Data.Nextcloud.System
	if s.FreeSpace == nil && s.Apps == nil && s.Update == nil {
		return nextcloudSys{}, false
	}
	out := nextcloudSys{Free: -1}
	if s.FreeSpace != nil {
		out.Free = *s.FreeSpace
	}
	if s.Apps != nil {
		out.AppUpdates = int(s.Apps.Updates)
	}
	if s.Update != nil && s.Update.Available {
		out.Core = s.Update.Version
		if out.Core == "" {
			out.Core = "?"
		}
	}
	return out, true
}

func (nextcloudChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c NextcloudConfig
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
	get := func(path string, hdr map[string]string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return resp.StatusCode, b, err
	}
	start := time.Now()
	code, body, err := get("/status.php", nil)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	var st nextcloudStatus
	if code != http.StatusOK || json.Unmarshal(body, &st) != nil || st.Installed == nil {
		if code >= 300 && code < 400 {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Nextcloud status.php yönlendiriyor (HTTP %d): adresi https:// ile yazın", code)}
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Nextcloud status.php gibi görünmüyor (HTTP %d)", code)}
	}
	if r := nextcloudVerdict(c, st, nil, ping); !r.Up || c.Token == "" {
		return r // bakım kipinde serverinfo 503 döner; önce durum
	}
	var sys *nextcloudSys
	{
		code, body, err := get("/ocs/v2.php/apps/serverinfo/api/v1/info?format=json&skipApps=false&skipUpdate=false",
			map[string]string{"NC-Token": c.Token, "OCS-APIRequest": "true"})
		if err != nil {
			return Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}
		}
		if code == http.StatusUnauthorized || code == http.StatusForbidden {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Nextcloud serverinfo belirteci kabul etmedi (HTTP %d)", code)}
		}
		s, ok := nextcloudParseInfo(body)
		if code != http.StatusOK || !ok {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Nextcloud serverinfo yanıtı okunamadı (HTTP %d): serverinfo uygulaması açık mı?", code)}
		}
		sys = &s
	}
	return nextcloudVerdict(c, st, sys, ping)
}

// nextcloudVerdict durum ve serverinfo özetini değerlendirir (saf).
func nextcloudVerdict(c NextcloudConfig, st nextcloudStatus, sys *nextcloudSys, ping int64) Result {
	ver := st.VersionString
	if ver == "" {
		ver = "?"
	}
	name := "Nextcloud"
	if st.ProductName != "" && len(st.ProductName) <= 40 {
		name = st.ProductName
	}
	switch {
	case st.Installed != nil && !*st.Installed:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s %s: kurulum tamamlanmamış", name, ver)}
	case st.Maintenance:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s %s: bakım kipinde", name, ver)}
	case st.NeedsDbUpgrade:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s %s: veritabanı yükseltmesi bekliyor (occ upgrade)", name, ver)}
	}
	msg := fmt.Sprintf("%s %s çalışıyor", name, ver)
	if sys == nil {
		return Result{Up: true, PingMs: ping, Message: msg}
	}
	if sys.Free >= 0 {
		gb := sys.Free / (1 << 30)
		if c.MinFreeGB > 0 && gb < c.MinFreeGB {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s %s: boş alan %.1f GB (sınır %.1f GB)", name, ver, gb, c.MinFreeGB)}
		}
		msg += "; " + fmt.Sprintf("boş alan %.1f GB", gb)
	}
	var upd []string
	if sys.Core != "" {
		upd = append(upd, fmt.Sprintf("çekirdek güncellemesi %s", sys.Core))
	}
	if sys.AppUpdates > 0 {
		upd = append(upd, fmt.Sprintf("uygulama güncellemesi: %d", sys.AppUpdates))
	}
	if len(upd) > 0 {
		if c.UpdatesDown {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s %s: %s", name, ver, strings.Join(upd, "; "))}
		}
		msg += "; " + strings.Join(upd, "; ")
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
