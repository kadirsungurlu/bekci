package check

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// OpenWrt izleyicisi (ubus JSON-RPC, uhttpd-mod-ubus + rpcd). POST <adres>/ubus
// ile session login (kullanıcı + parola, oturum 60 sn), sonra aynı oturumla
// system board (model, sürüm), system info (uptime, load 1/65536, bellek) ve
// network.interface dump okunur. 1 dk yük max_load'u (0 kapalı) aşarsa ya da
// boş bellek yüzdesi min_free_mem_pct'nin (0 kapalı) altına inerse down.
// interfaces doluysa (varsayılan wan; virgülle, sonda * önek) up olmayan
// arayüz ya da bulunamayan tam ad down. Uptime 15 dk'dan kısaysa "yeni
// başladı" iletiye yazılır (durumsuz yeniden başlama izi). Yönlendirme izlenmez.

type OpenWrtConfig struct {
	URL           string `json:"url"` // ör. https://192.168.1.1
	Username      string `json:"username"`
	Password      string `json:"password,omitempty"`
	MaxLoad       int    `json:"max_load"`
	MinFreeMemPct int    `json:"min_free_mem_pct"`
	Interfaces    string `json:"interfaces"`
	IgnoreTLS     bool   `json:"ignore_tls"`
}

type openwrtChecker struct{}

func init() { Register("openwrt", openwrtChecker{}) }

func (openwrtChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	c := OpenWrtConfig{Username: "root", MinFreeMemPct: 10, Interfaces: "wan"}
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "ubus", "cgi-bin")
	if c.URL == "" {
		return nil, invalid("OpenWrt adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("OpenWrt adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" {
		return nil, invalid("OpenWrt kullanıcı adı gerekli")
	}
	if strings.ContainsAny(c.Username, " \t\r\n") || len(c.Username) > 256 {
		return nil, invalid("OpenWrt kullanıcı adı boşluk içermemeli")
	}
	if len(c.Password) > 1024 {
		return nil, invalid("OpenWrt parolası çok uzun")
	}
	if c.MaxLoad < 0 || c.MaxLoad > 1000 {
		return nil, invalid("OpenWrt yük sınırı 0-1000 olmalı")
	}
	if c.MinFreeMemPct < 0 || c.MinFreeMemPct > 100 {
		return nil, invalid("OpenWrt boş bellek sınırı 0-100 olmalı")
	}
	if c.Interfaces, err = prtgNames(c.Interfaces, "OpenWrt arayüz adı geçersiz: %s", "OpenWrt arayüz listesi en çok 100 ad"); err != nil {
		return nil, err
	}
	return encode(c), nil
}

func (openwrtChecker) Target(raw json.RawMessage) string {
	var c OpenWrtConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type owBoard struct {
	Model    string `json:"model"`
	Hostname string `json:"hostname"`
	Release  struct {
		Distribution string `json:"distribution"`
		Version      string `json:"version"`
	} `json:"release"`
}

type owInfo struct {
	Uptime int64    `json:"uptime"`
	Load   []uint64 `json:"load"`
	Memory struct {
		Total     uint64 `json:"total"`
		Free      uint64 `json:"free"`
		Buffered  uint64 `json:"buffered"`
		Cached    uint64 `json:"cached"`
		Available uint64 `json:"available"`
	} `json:"memory"`
}

type owIface struct {
	Interface string `json:"interface"`
	Up        bool   `json:"up"`
	Available bool   `json:"available"`
}

// owResult JSON-RPC yanıtını açar (saf): result [kod, veri] ya da error.
// rpcErr JSON-RPC hata kodu (ör. -32002 erişim yok), status ubus durum kodu.
func owResult(body []byte) (data json.RawMessage, status int, rpcErr int, ok bool) {
	var r struct {
		Result []json.RawMessage `json:"result"`
		Error  *struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &r) != nil {
		return nil, 0, 0, false
	}
	if r.Error != nil {
		return nil, 0, r.Error.Code, true
	}
	if len(r.Result) == 0 || json.Unmarshal(r.Result[0], &status) != nil {
		return nil, 0, 0, false
	}
	if len(r.Result) > 1 {
		data = r.Result[1]
	}
	return data, status, 0, true
}

func owClean(s string, n int) string {
	s = strings.TrimSpace(s)
	if strings.ContainsAny(s, "<>{}\r\n\t") {
		return ""
	}
	return truncate(s, n)
}

// owUptime çalışma süresini iletiye uygun parçaya çevirir (çevrilebilir kalıplar).
func owUptime(sec int64) string {
	d, h, m := sec/86400, sec%86400/3600, sec%3600/60
	switch {
	case d > 0:
		return fmt.Sprintf("açık kalma %d gün %d saat", d, h)
	case h > 0:
		return fmt.Sprintf("açık kalma %d saat %d dk", h, m)
	case sec < 900:
		return fmt.Sprintf("yeni başladı, açık kalma %d dk", m)
	}
	return fmt.Sprintf("açık kalma %d dk", m)
}

// owService ubus nesnesini veren cihaz hizmetinin adı (iletide ipucu).
func owService(obj string) string {
	switch obj {
	case "session":
		return "rpcd"
	case "network.interface":
		return "netifd"
	}
	return "procd"
}

// openwrtVerdict board/info/arayüz verisini değerlendirir (saf).
func openwrtVerdict(c OpenWrtConfig, b owBoard, info owInfo, ifaces []owIface) (bool, string) {
	var problems []string
	load1 := 0.0
	if len(info.Load) > 0 {
		load1 = float64(info.Load[0]) / 65536
	}
	if c.MaxLoad > 0 && load1 > float64(c.MaxLoad) {
		problems = append(problems, fmt.Sprintf("yük %.2f > %d", load1, c.MaxLoad))
	}
	freePct := -1
	if m := info.Memory; m.Total > 0 {
		avail := m.Available
		if avail == 0 {
			avail = m.Free + m.Buffered + m.Cached
		}
		if avail > m.Total {
			avail = m.Total
		}
		freePct = int(avail * 100 / m.Total)
	}
	if c.MinFreeMemPct > 0 && freePct >= 0 && freePct < c.MinFreeMemPct {
		problems = append(problems, fmt.Sprintf("boş bellek %%%d < %%%d", freePct, c.MinFreeMemPct))
	}
	var down []string
	upCount := 0
	if c.Interfaces != "" {
		filter := strings.Split(c.Interfaces, ",")
		seen := map[string]bool{}
		for _, i := range ifaces {
			for _, f := range filter {
				if netbirdMatch([]string{f}, i.Interface) {
					seen[f] = true
				}
			}
			if !netbirdMatch(filter, i.Interface) {
				continue
			}
			if i.Up {
				upCount++
			} else {
				down = append(down, truncate(i.Interface, 40))
			}
		}
		for _, f := range filter {
			if !seen[f] && !strings.HasSuffix(f, "*") {
				down = append(down, fmt.Sprintf("%s (yok)", truncate(f, 40)))
			}
		}
	}
	if len(down) > 0 {
		list := down
		if len(list) > 5 {
			list = list[:5]
		}
		s := fmt.Sprintf("çalışmayan arayüz: %s", strings.Join(list, ", "))
		if len(down) > 5 {
			s += fmt.Sprintf(" ve %d arayüz daha", len(down)-5)
		}
		problems = append(problems, s)
	}
	if len(problems) > 0 {
		return false, fmt.Sprintf("OpenWrt: %s", strings.Join(problems, "; "))
	}
	msg := "OpenWrt çalışıyor"
	if m := owClean(b.Model, 60); m != "" {
		msg = fmt.Sprintf("OpenWrt çalışıyor: %s", m)
	}
	if v := owClean(b.Release.Version, 40); v != "" {
		msg += "; " + fmt.Sprintf("sürüm %s", v)
	}
	if info.Uptime > 0 {
		msg += "; " + owUptime(info.Uptime)
	}
	msg += "; " + fmt.Sprintf("yük %.2f", load1)
	if freePct >= 0 {
		msg += "; " + fmt.Sprintf("boş bellek %%%d", freePct)
	}
	if c.Interfaces != "" {
		msg += "; " + fmt.Sprintf("arayüz çalışıyor %d", upCount)
	}
	return true, msg
}

func (openwrtChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c OpenWrtConfig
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
	var ping int64
	id := 0
	// call tek ubus çağrısı yapar; hata iletisi doluysa denetim biter.
	call := func(sid, obj, method string, args any) (json.RawMessage, int, string) {
		id++
		body, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0", "id": id, "method": "call",
			"params": []any{sid, obj, method, args},
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/ubus", bytes.NewReader(body))
		if err != nil {
			return nil, 0, "OpenWrt isteği hazırlanamadı"
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if ping == 0 {
			ping = time.Since(start).Milliseconds()
		}
		if err != nil {
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			return nil, 0, describeErr(ctx, err)
		}
		defer resp.Body.Close()
		// uhttpd başlığı hemen yollar, gövde ubus yanıtını bekler: hizmet
		// takılırsa hata istekte değil gövde okunurken çıkar.
		rb, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			if ctx.Err() != nil {
				return nil, 0, fmt.Sprintf("OpenWrt %s %s yanıtı gelmedi (zaman aşımı): cihazda %s takılmış olabilir", obj, method, owService(obj))
			}
			return nil, 0, describeErr(ctx, err)
		}
		switch code := resp.StatusCode; {
		case code == http.StatusNotFound:
			return nil, 0, "OpenWrt ubus ucu bulunamadı (HTTP 404): uhttpd-mod-ubus ve rpcd kurulu olmalı (LuCI ile birlikte gelir)"
		case code >= 300 && code < 400:
			return nil, 0, fmt.Sprintf("OpenWrt yönlendirdi (HTTP %d): adresi https:// ile yazın", code)
		case code != http.StatusOK:
			return nil, 0, fmt.Sprintf("OpenWrt yanıtı HTTP %d", code)
		}
		data, status, rpcErr, ok := owResult(rb)
		switch {
		case !ok:
			return nil, 0, "OpenWrt yanıtı okunamadı: adres OpenWrt ubus ucu değil olabilir"
		case rpcErr == -32002:
			return nil, 0, fmt.Sprintf("OpenWrt erişimi reddetti (%s %s): kullanıcının rpcd ACL'ine okuma izni ekleyin (/usr/share/rpcd/acl.d)", obj, method)
		case rpcErr == -32000:
			return nil, 0, fmt.Sprintf("OpenWrt %s nesnesini bulamadı: cihazda %s çalışmıyor olabilir", obj, owService(obj))
		case rpcErr != 0:
			return nil, 0, fmt.Sprintf("OpenWrt JSON-RPC hatası %d (%s %s)", rpcErr, obj, method)
		}
		return data, status, ""
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }

	data, status, msg := call("00000000000000000000000000000000", "session", "login",
		map[string]any{"username": c.Username, "password": c.Password, "timeout": 60})
	if msg != "" {
		return fail(msg)
	}
	var sess struct {
		SID string `json:"ubus_rpc_session"`
	}
	if status == 6 {
		return fail("OpenWrt kullanıcı adını ya da parolayı reddetti: kullanıcı /etc/config/rpcd içinde tanımlı olmalı (root için sistem parolası)")
	}
	if status != 0 || json.Unmarshal(data, &sess) != nil || sess.SID == "" {
		return fail(fmt.Sprintf("OpenWrt oturum açılamadı (ubus durum %d)", status))
	}
	get := func(obj, method string, v any) string {
		data, status, msg := call(sess.SID, obj, method, map[string]any{})
		if msg != "" {
			return msg
		}
		if status == 6 {
			return fmt.Sprintf("OpenWrt erişimi reddetti (%s %s): kullanıcının rpcd ACL'ine okuma izni ekleyin (/usr/share/rpcd/acl.d)", obj, method)
		}
		if status != 0 || json.Unmarshal(data, v) != nil {
			return fmt.Sprintf("OpenWrt %s %s okunamadı (ubus durum %d)", obj, method, status)
		}
		return ""
	}
	var board owBoard
	var info owInfo
	if msg := get("system", "board", &board); msg != "" {
		return fail(msg)
	}
	if msg := get("system", "info", &info); msg != "" {
		return fail(msg)
	}
	var dump struct {
		Interface []owIface `json:"interface"`
	}
	if c.Interfaces != "" {
		if msg := get("network.interface", "dump", &dump); msg != "" {
			return fail(msg)
		}
	}
	up, msg := openwrtVerdict(c, board, info, dump.Interface)
	return Result{Up: up, PingMs: ping, Message: msg}
}
