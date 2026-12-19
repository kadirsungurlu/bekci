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

// Syncthing izleyicisi: GUI/REST adresinde (genelde 8384) X-API-Key ile
// GET /rest/system/status (anahtar ve erişim denetimi, kendi cihaz kimliği).
// Cihaz denetimi: /rest/config/devices + /rest/system/connections; duraklatılmış
// cihazlar atlanır, bağlı olmayan cihaz sayısı max_disconnected'i aşarsa down.
// Klasör denetimi: /rest/config/folders + klasör başına /rest/db/status;
// duraklatılmış klasör atlanır, durum "error" ise ya da eşitlenemeyen öğe
// sayısı max_folder_errors'u aşarsa down (ilk hatalı yol /rest/folder/errors).
// Süzgeçler: cihaz adı, tam kimlik ya da kısa kimlik (ilk 7 kr); klasör kimliği
// ya da etiketi. Süzgeçte adı geçip bulunamayan down.

type SyncthingConfig struct {
	URL             string `json:"url"` // ör. http://127.0.0.1:8384
	APIKey          string `json:"api_key"`
	CheckDevices    bool   `json:"check_devices,omitempty"`
	Devices         string `json:"devices,omitempty"`
	MaxDisconnected int    `json:"max_disconnected"`
	CheckFolders    bool   `json:"check_folders,omitempty"`
	Folders         string `json:"folders,omitempty"`
	MaxFolderErrors int    `json:"max_folder_errors"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type syncthingChecker struct{}

func init() { Register("syncthing", syncthingChecker{}) }

func stList(s string) (string, int) {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, ","), len(out)
}

func (syncthingChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c SyncthingConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Syncthing adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Syncthing adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Syncthing adresinde sorgu ya da kimlik olmamalı")
	}
	c.URL = u.Scheme + "://" + u.Host + strings.TrimRight(u.Path, "/")
	c.APIKey = strings.TrimSpace(c.APIKey)
	if c.APIKey == "" {
		return nil, invalid("Syncthing API anahtarı gerekli")
	}
	if strings.ContainsAny(c.APIKey, "\r\n") || len(c.APIKey) > 256 {
		return nil, invalid("Syncthing API anahtarı geçersiz")
	}
	var n int
	if c.Devices, n = stList(c.Devices); n > 100 {
		return nil, invalid("En çok 100 cihaz girilebilir")
	}
	if c.Folders, n = stList(c.Folders); n > 100 {
		return nil, invalid("En çok 100 klasör girilebilir")
	}
	if c.MaxDisconnected < 0 || c.MaxDisconnected > 10000 {
		return nil, invalid("Bağlı olmayan cihaz sınırı 0-10000 olmalı")
	}
	if c.MaxFolderErrors < 0 || c.MaxFolderErrors > 1000000 {
		return nil, invalid("Klasör hata sınırı 0-1000000 olmalı")
	}
	return encode(c), nil
}

func (syncthingChecker) Target(raw json.RawMessage) string {
	var c SyncthingConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type stDevice struct {
	ID     string `json:"deviceID"`
	Name   string `json:"name"`
	Paused bool   `json:"paused"`
}

type stConn struct {
	Connected bool `json:"connected"`
	Paused    bool `json:"paused"`
}

type stFolder struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Paused bool   `json:"paused"`
	// aşağıdakiler /rest/db/status ve /rest/folder/errors'tan doldurulur
	State    string `json:"-"`
	Err      string `json:"-"`
	Errors   int    `json:"-"`
	FirstErr string `json:"-"`
}

func (f stFolder) name() string {
	if f.Label != "" {
		return f.Label
	}
	return f.ID
}

func stWant(list string) map[string]bool {
	m := map[string]bool{}
	for _, s := range strings.Split(list, ",") {
		if s != "" {
			m[strings.ToLower(s)] = true
		}
	}
	return m
}

func stShort(id string) string {
	if len(id) >= 7 {
		return id[:7]
	}
	return id
}

func stMore(list []string) string {
	sort.Strings(list)
	if len(list) > 5 {
		return strings.Join(list[:5], ", ") + fmt.Sprintf(" (+%d)", len(list)-5)
	}
	return strings.Join(list, ", ")
}

func (syncthingChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c SyncthingConfig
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
	get := func(path string, v any) (int, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("X-API-Key", c.APIKey)
		resp, err := client.Do(req)
		if err != nil {
			return 0, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		if err != nil {
			return resp.StatusCode, err
		}
		if resp.StatusCode == http.StatusOK && json.Unmarshal(body, v) != nil {
			return -1, nil
		}
		return resp.StatusCode, nil
	}
	bad := func(code int, ping int64, what string) Result {
		switch code {
		case http.StatusUnauthorized, http.StatusForbidden:
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Syncthing API anahtarını reddetti (HTTP %d)", code)}
		case -1:
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Syncthing %s gibi görünmüyor", what)}
		}
		if code >= 300 && code < 400 {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Syncthing yönlendirdi (HTTP %d): adres https ile mi başlamalı?", code)}
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Syncthing %s gibi görünmüyor (HTTP %d)", what, code)}
	}
	start := time.Now()
	var status struct {
		MyID string `json:"myID"`
	}
	code, err := get("/rest/system/status", &status)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if code != http.StatusOK || status.MyID == "" {
		if code == http.StatusOK {
			code = -1
		}
		return bad(code, ping, "REST API'si")
	}
	var devs []stDevice
	conns := map[string]stConn{}
	if c.CheckDevices {
		if code, err = get("/rest/config/devices", &devs); err != nil {
			return down(describeErr(ctx, err))
		} else if code != http.StatusOK {
			return bad(code, ping, "cihaz listesi")
		}
		var cr struct {
			Connections map[string]stConn `json:"connections"`
		}
		if code, err = get("/rest/system/connections", &cr); err != nil {
			return down(describeErr(ctx, err))
		} else if code != http.StatusOK {
			return bad(code, ping, "bağlantı listesi")
		}
		conns = cr.Connections
	}
	var folders []stFolder
	if c.CheckFolders {
		if code, err = get("/rest/config/folders", &folders); err != nil {
			return down(describeErr(ctx, err))
		} else if code != http.StatusOK {
			return bad(code, ping, "klasör listesi")
		}
		want := stWant(c.Folders)
		for i := range folders {
			f := &folders[i]
			if f.Paused || (len(want) > 0 && !want[strings.ToLower(f.ID)] && !want[strings.ToLower(f.Label)]) {
				continue
			}
			var ds struct {
				State      string `json:"state"`
				Error      string `json:"error"`
				Errors     int    `json:"errors"`
				PullErrors int    `json:"pullErrors"`
			}
			q := url.QueryEscape(f.ID)
			if code, err = get("/rest/db/status?folder="+q, &ds); err != nil {
				return down(describeErr(ctx, err))
			} else if code != http.StatusOK {
				return bad(code, ping, "klasör durumu")
			}
			f.State, f.Err, f.Errors = ds.State, ds.Error, max(ds.Errors, ds.PullErrors)
			if f.Errors > c.MaxFolderErrors {
				var fe struct {
					Errors []struct {
						Path  string `json:"path"`
						Error string `json:"error"`
					} `json:"errors"`
				}
				if code, err = get("/rest/folder/errors?perpage=1&page=1&folder="+q, &fe); err == nil && code == http.StatusOK && len(fe.Errors) > 0 {
					f.FirstErr = fe.Errors[0].Path + ": " + fe.Errors[0].Error
				}
			}
		}
	}
	return syncthingVerdict(c, status.MyID, devs, conns, folders, ping)
}

// syncthingVerdict cihaz ve klasör bilgisini yapılandırmaya göre değerlendirir (saf).
// Klasörlerde State boş olanlar denetlenmemiştir (duraklatılmış ya da süzgeç dışı).
func syncthingVerdict(c SyncthingConfig, myID string, devs []stDevice, conns map[string]stConn, folders []stFolder, ping int64) Result {
	// Önce eksikler (süzgeçte olup bulunamayan), sonra klasör hata durumu,
	// sonra eşitlenemeyen öğeler, sonra kopuk cihazlar: ilk sorun iletilir.
	devTotal, folderTotal := 0, 0
	var off []string
	if c.CheckDevices {
		want := stWant(c.Devices)
		found := map[string]bool{}
		for _, d := range devs {
			if d.ID == myID {
				continue
			}
			name := d.Name
			if name == "" {
				name = stShort(d.ID)
			}
			if len(want) > 0 {
				hit := false
				for _, k := range []string{strings.ToLower(d.Name), strings.ToLower(d.ID), strings.ToLower(stShort(d.ID))} {
					if k != "" && want[k] {
						found[k], hit = true, true
					}
				}
				if !hit {
					continue
				}
			}
			cn := conns[d.ID]
			if d.Paused || cn.Paused {
				continue
			}
			devTotal++
			if !cn.Connected {
				off = append(off, name)
			}
		}
		var missing []string
		for k := range want {
			if !found[k] {
				missing = append(missing, k)
			}
		}
		if len(missing) > 0 {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Syncthing: cihaz bulunamadı: %s", stMore(missing))}
		}
	}
	if c.CheckFolders {
		want := stWant(c.Folders)
		found := map[string]bool{}
		var errState []string
		var worst *stFolder
		for i := range folders {
			f := &folders[i]
			if len(want) > 0 {
				id, lb := strings.ToLower(f.ID), strings.ToLower(f.Label)
				hit := false
				if want[id] {
					found[id], hit = true, true
				}
				if lb != "" && want[lb] {
					found[lb], hit = true, true
				}
				if !hit {
					continue
				}
			}
			if f.State == "" || f.Paused {
				continue
			}
			folderTotal++
			if f.State == "error" {
				e := f.name()
				if f.Err != "" {
					e += ": " + f.Err
				}
				errState = append(errState, e)
			} else if f.Errors > c.MaxFolderErrors && (worst == nil || f.Errors > worst.Errors) {
				worst = f
			}
		}
		var missing []string
		for k := range want {
			if !found[k] {
				missing = append(missing, k)
			}
		}
		if len(missing) > 0 {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Syncthing: klasör bulunamadı: %s", stMore(missing))}
		}
		if len(errState) > 0 {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Syncthing: %d/%d klasör hata durumunda: %s", len(errState), folderTotal, stMore(errState))}
		}
		if worst != nil {
			if worst.FirstErr != "" {
				return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Syncthing: %s klasöründe %d öğe eşitlenemiyor (sınır %d): %s", worst.name(), worst.Errors, c.MaxFolderErrors, worst.FirstErr)}
			}
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Syncthing: %s klasöründe %d öğe eşitlenemiyor (sınır %d)", worst.name(), worst.Errors, c.MaxFolderErrors)}
		}
	}
	if c.CheckDevices && len(off) > c.MaxDisconnected {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Syncthing: %d/%d cihaz bağlı değil (sınır %d): %s", len(off), devTotal, c.MaxDisconnected, stMore(off))}
	}
	switch {
	case c.CheckDevices && c.CheckFolders && len(off) > 0:
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Syncthing: %d/%d cihaz bağlı değil, sınır içinde: %s; %d klasör sağlıklı", len(off), devTotal, stMore(off), folderTotal)}
	case c.CheckDevices && c.CheckFolders:
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Syncthing: %d cihaz bağlı, %d klasör sağlıklı", devTotal, folderTotal)}
	case c.CheckDevices && len(off) > 0:
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Syncthing: %d/%d cihaz bağlı değil, sınır içinde: %s", len(off), devTotal, stMore(off))}
	case c.CheckDevices:
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Syncthing: %d cihaz bağlı", devTotal)}
	case c.CheckFolders:
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Syncthing: %d klasör sağlıklı", folderTotal)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Syncthing çalışıyor (%s)", stShort(myID))}
}
