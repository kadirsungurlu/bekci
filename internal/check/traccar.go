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

// Traccar izleyicisi (GPS izleme sunucusu, REST API). GET /api/server
// kimliksiz sürüm; GET /api/devices Basic (e-posta:parola) ya da Bearer
// belirteçle okunur. Devre dışı olmayan ve durumu online olmayan (offline,
// unknown) cihaz sayısı max_offline değerini aşarsa down; ilk 5 ad iletide.
// Cihaz süzgeci ad ya da benzersiz kimlik (sonda * önek), grup süzgeci
// /api/groups adıyla. Yalnız okuma; yönlendirme izlenmez, sırlar iletiye girmez.

type TraccarConfig struct {
	URL        string `json:"url"`
	User       string `json:"user"`
	Password   string `json:"password"`
	Token      string `json:"token"`
	Devices    string `json:"devices"`
	Group      string `json:"group"`
	MaxOffline int    `json:"max_offline"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type traccarChecker struct{}

func init() { Register("traccar", traccarChecker{}) }

func (traccarChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c TraccarConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "api", "login", "settings", "reports", "replay", "geofences", "event", "position", "network", "emulator", "devices", "server")
	if c.URL == "" {
		return nil, invalid("Traccar adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Traccar adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.User = strings.TrimSpace(c.User)
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" && (c.User == "" || c.Password == "") {
		return nil, invalid("Traccar için API belirteci ya da kullanıcı ve parola gerekli")
	}
	if len(c.Token) > 2048 || strings.ContainsAny(c.Token, " \r\n\t") {
		return nil, invalid("Traccar API belirteci geçersiz")
	}
	if len(c.User) > 256 || strings.ContainsAny(c.User, ":\r\n") || len(c.Password) > 1024 {
		return nil, invalid("Traccar kullanıcı adı ya da parolası geçersiz")
	}
	var devs []string
	for _, d := range strings.Split(c.Devices, ",") {
		if d = strings.TrimSpace(d); d != "" {
			devs = append(devs, d)
		}
	}
	if len(devs) > 100 {
		return nil, invalid("Cihaz süzgecinde en çok 100 ad olabilir")
	}
	c.Devices = strings.Join(devs, ",")
	c.Group = strings.TrimSpace(c.Group)
	if len(c.Group) > 256 {
		return nil, invalid("Grup adı çok uzun")
	}
	if c.MaxOffline < 0 || c.MaxOffline > 100000 {
		return nil, invalid("En çok çevrimdışı cihaz 0-100000 olmalı")
	}
	return encode(c), nil
}

func (traccarChecker) Target(raw json.RawMessage) string {
	var c TraccarConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func traccarStatus(code int) string {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("Traccar kimliği reddetti (HTTP %d): kullanıcı/parola ya da belirteci denetleyin", code)
	case code >= 300 && code < 400:
		return fmt.Sprintf("Traccar yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("Traccar yanıtı HTTP %d", code)
}

const traccarUnreadable = "Traccar yanıtı okunamadı: adres Traccar sunucusu değil olabilir"

type traccarDevice struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	UniqueID string `json:"uniqueId"`
	Status   string `json:"status"`
	Disabled bool   `json:"disabled"`
	GroupID  int64  `json:"groupId"`
}

type traccarGroup struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// traccarVerdict cihaz listesini değerlendirir (saf). groupID 0 = süzgeç yok.
func traccarVerdict(c TraccarConfig, version string, devs []traccarDevice, groupID int64) (bool, string) {
	var filter []string
	if c.Devices != "" {
		filter = strings.Split(c.Devices, ",")
	}
	total := 0
	var bad []string
	for _, d := range devs {
		if d.Disabled {
			continue
		}
		if groupID != 0 && d.GroupID != groupID {
			continue
		}
		if !netbirdMatch(filter, d.Name) && (d.UniqueID == "" || !netbirdMatch(filter, d.UniqueID)) {
			continue
		}
		total++
		if !strings.EqualFold(strings.TrimSpace(d.Status), "online") {
			name := d.Name
			if name == "" {
				name = d.UniqueID
			}
			bad = append(bad, truncate(name, 60))
		}
	}
	if total == 0 {
		if len(filter) > 0 || groupID != 0 {
			return false, "Traccar: süzgeçle eşleşen cihaz yok"
		}
		return false, "Traccar: etkin cihaz yok"
	}
	ver := ""
	if version != "" {
		ver = fmt.Sprintf(" (Traccar %s)", truncate(version, 30))
	}
	if len(bad) > c.MaxOffline {
		sort.Strings(bad)
		list := bad
		if len(list) > 5 {
			list = list[:5]
		}
		return false, fmt.Sprintf("Traccar: %d/%d cihaz çevrimiçi değil: %s%s", len(bad), total, strings.Join(list, ", "), ver)
	}
	if len(bad) > 0 {
		return true, fmt.Sprintf("Traccar: %d/%d cihaz çevrimiçi, %d çevrimdışı (sınır %d)%s", total-len(bad), total, len(bad), c.MaxOffline, ver)
	}
	return true, fmt.Sprintf("Traccar: %d cihaz çevrimiçi%s", total, ver)
}

func (traccarChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c TraccarConfig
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
	fail := func(m string) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: m}
	}
	// get bir ucu okur; ok=false ise msg iletidir.
	get := func(path string, auth bool, out any) (string, bool) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return describeErr(ctx, err), false
		}
		req.Header.Set("Accept", "application/json")
		if auth {
			if c.Token != "" {
				req.Header.Set("Authorization", "Bearer "+c.Token)
			} else {
				req.SetBasicAuth(c.User, c.Password)
			}
		}
		resp, err := client.Do(req)
		if err != nil {
			return describeErr(ctx, err), false
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		// Traccar 6 biçimi bozuk belirtece 401 değil 400 döner.
		if resp.StatusCode == http.StatusBadRequest && auth && c.Token != "" {
			return fmt.Sprintf("Traccar kimliği reddetti (HTTP %d): kullanıcı/parola ya da belirteci denetleyin", resp.StatusCode), false
		}
		if resp.StatusCode != http.StatusOK {
			return traccarStatus(resp.StatusCode), false
		}
		if json.Unmarshal(body, out) != nil {
			return traccarUnreadable, false
		}
		return "", true
	}
	var server struct {
		Version string `json:"version"`
	}
	// /api/server kimliksiz açıktır; sürüm alınamazsa yine de cihazlara bakılır.
	get("/api/server", false, &server)
	var devs []traccarDevice
	if m, ok := get("/api/devices", true, &devs); !ok {
		return fail(m)
	}
	var groupID int64
	if c.Group != "" {
		var groups []traccarGroup
		if m, ok := get("/api/groups", true, &groups); !ok {
			return fail(m)
		}
		for _, g := range groups {
			if strings.EqualFold(strings.TrimSpace(g.Name), c.Group) {
				groupID = g.ID
				break
			}
		}
		if groupID == 0 {
			return fail("Traccar: grup bulunamadı")
		}
	}
	ok, m := traccarVerdict(c, server.Version, devs, groupID)
	r := fail(m)
	r.Up = ok
	return r
}
