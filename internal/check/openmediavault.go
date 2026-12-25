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
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// OpenMediaVault izleyicisi (OMV 6/7/8, POST <adres>/rpc.php JSON-RPC).
// Session.login (kullanıcı + parola, oturum çerezi) sonra aynı oturumla
// FileSystemMgmt.getList (eksik ya da bağlı olmayan dosya sistemi down; doluluk
// max_used_pct'yi (0 kapalı) aşarsa down), Smart.getList (genel durumu kötü disk
// down; geçmişte kötü öznitelik iletide), MdMgmt.getList (degraded/inactive dizi
// down; eşitleme iletide) ve System.getInformation (sürüm) okunur; sonda
// Session.logout. Yalnız okuma yöntemleri çağrılır. Yönlendirme izlenmez; parola
// ve sunucu hata izi (trace) iletiye yazılmaz.
//
// Gerçek serviste ölçüldü (8.9.5): giriş yanıtında authenticated alanı yok, yerine
// status "authenticated" ya da iki adımlı girişte "challengeRequired" gelir. RAID
// servisi 7'den beri MdMgmt (openmediavault-md eklentisi), 6'da RaidMgmt; servis
// yoksa "RPC service '...' not found" döner ve RAID atlanır. Dosya sistemi durumu
// 1 var, 2 hazırlanıyor (biçimlendirme sürüyor), 3 eksik (6, 7 ve 8'de aynı).
// Listede yalnız OMV'de tanımlı dosya sistemleri vardır.

type OpenMediaVaultConfig struct {
	URL        string `json:"url"` // ör. https://nas.local
	Username   string `json:"username"`
	Password   string `json:"password,omitempty"`
	MaxUsedPct int    `json:"max_used_pct"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type openmediavaultChecker struct{}

func init() { Register("openmediavault", openmediavaultChecker{}) }

func (openmediavaultChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	c := OpenMediaVaultConfig{Username: "admin", MaxUsedPct: 90}
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoAdresi(c.URL, "/rpc.php", "/index.html")
	if c.URL == "" {
		return nil, invalid("OpenMediaVault adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("OpenMediaVault adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" {
		return nil, invalid("OpenMediaVault kullanıcı adı gerekli")
	}
	if strings.ContainsAny(c.Username, " \t\r\n") || len(c.Username) > 256 {
		return nil, invalid("OpenMediaVault kullanıcı adı boşluk içermemeli")
	}
	if len(c.Password) > 1024 {
		return nil, invalid("OpenMediaVault parolası çok uzun")
	}
	if c.MaxUsedPct < 0 || c.MaxUsedPct > 100 {
		return nil, invalid("OpenMediaVault doluluk sınırı 0-100 olmalı")
	}
	return encode(c), nil
}

func (openmediavaultChecker) Target(raw json.RawMessage) string {
	var c OpenMediaVaultConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// omvBool OMV'nin bazen dize, bazen sayı, bazen bool verdiği bayraklar için.
type omvBool bool

func (b *omvBool) UnmarshalJSON(p []byte) error {
	s := strings.Trim(strings.ToLower(string(p)), `"`)
	*b = omvBool(s == "true" || s == "1" || s == "yes")
	return nil
}

// omvInt sayı ya da sayı dizesi.
type omvInt int64

func (n *omvInt) UnmarshalJSON(p []byte) error {
	v, _ := strconv.ParseFloat(strings.Trim(string(p), `"`), 64)
	*n = omvInt(v)
	return nil
}

// omvStr okunamayan alanı false olarak veren OMV alanları için: dize değilse boş.
type omvStr string

func (v *omvStr) UnmarshalJSON(p []byte) error {
	var s string
	json.Unmarshal(p, &s)
	*v = omvStr(s)
	return nil
}

// Dosya sistemi durumları (FileSystemMgmt.getList).
const (
	omvFSInitializing = 2
	omvFSMissing      = 3
)

type omvFS struct {
	DeviceFile string  `json:"devicefile"`
	Label      string  `json:"label"`
	MountPoint string  `json:"mountpoint"`
	Mounted    omvBool `json:"mounted"`
	Status     omvInt  `json:"status"` // 1 var, 2 hazırlanıyor, 3 eksik
	Percentage omvInt  `json:"percentage"`
}

func (f omvFS) name() string {
	for _, s := range []string{f.Label, f.MountPoint, f.DeviceFile} {
		if s = owClean(s, 64); s != "" { // /srv/dev-disk-by-uuid-<uuid> 59 karakter
			return s
		}
	}
	return "?"
}

type omvDisk struct {
	DeviceFile    omvStr `json:"devicefile"`
	Canonical     omvStr `json:"canonicaldevicefile"` // ör. /dev/sda; devicefile by-id yoludur
	OverallStatus omvStr `json:"overallstatus"`
}

func (d omvDisk) name() string {
	if s := owClean(string(d.Canonical), 40); s != "" {
		return s
	}
	return owClean(string(d.DeviceFile), 40)
}

type omvRaid struct {
	DeviceFile omvStr `json:"devicefile"`
	Name       omvStr `json:"name"`
	State      omvStr `json:"state"`
}

func omvList(items []string, more string) string {
	list := items
	if len(list) > 5 {
		list = list[:5]
	}
	s := strings.Join(list, ", ")
	if len(items) > 5 {
		s += fmt.Sprintf(more, len(items)-5)
	}
	return s
}

// omvVerdict okunan listeleri değerlendirir (saf). smart nil ise okunamadı;
// unread okunamayan bölümlerin notlarıdır.
func omvVerdict(c OpenMediaVaultConfig, fss []omvFS, smart []omvDisk, raid []omvRaid, version string, unread ...string) (bool, string) {
	var problems, notes []string
	var missing, unmounted, full []string
	preparing := 0
	worstPct, worst := -1, ""
	for _, f := range fss {
		switch {
		case f.Status == omvFSMissing:
			missing = append(missing, f.name())
		case f.Status == omvFSInitializing:
			preparing++
		case !bool(f.Mounted):
			unmounted = append(unmounted, f.name())
		default:
			p := int(f.Percentage)
			if p > worstPct {
				worstPct, worst = p, f.name()
			}
			if c.MaxUsedPct > 0 && p > c.MaxUsedPct {
				full = append(full, fmt.Sprintf("%s doluluk %%%d", f.name(), p))
			}
		}
	}
	if len(missing) > 0 {
		problems = append(problems, fmt.Sprintf("eksik dosya sistemi %d: %s", len(missing), omvList(missing, " ve %d dosya sistemi daha")))
	}
	if len(unmounted) > 0 {
		problems = append(problems, fmt.Sprintf("bağlı olmayan dosya sistemi %d: %s", len(unmounted), omvList(unmounted, " ve %d dosya sistemi daha")))
	}
	if len(full) > 0 {
		problems = append(problems, fmt.Sprintf("%%%d üstü dolu %d: %s", c.MaxUsedPct, len(full), omvList(full, " ve %d dosya sistemi daha")))
	}
	if preparing > 0 {
		notes = append(notes, fmt.Sprintf("hazırlanan dosya sistemi %d", preparing))
	}
	var bad []string
	past := 0
	for _, d := range smart {
		st := strings.ToUpper(strings.TrimSpace(string(d.OverallStatus)))
		switch st {
		case "", "GOOD":
		case "BAD_ATTRIBUTE_IN_THE_PAST":
			past++
		default:
			bad = append(bad, fmt.Sprintf("%s (%s)", d.name(), owClean(st, 30)))
		}
	}
	if len(bad) > 0 {
		problems = append(problems, fmt.Sprintf("SMART kötü disk %d: %s", len(bad), omvList(bad, " ve %d disk daha")))
	}
	if past > 0 {
		notes = append(notes, fmt.Sprintf("geçmişte kötü SMART özniteliği %d disk", past))
	}
	var degraded []string
	syncing := 0
	for _, r := range raid {
		// "clean, degraded, recovering (0.6% (2048/306176) finish=..)": parantez her
		// denetimde değişir, iletiye alınmaz.
		state, _, _ := strings.Cut(string(r.State), " (")
		st := strings.ToLower(state)
		n := owClean(string(r.DeviceFile), 40)
		if n == "" {
			n = owClean(string(r.Name), 40)
		}
		switch {
		case strings.Contains(st, "degraded") || strings.Contains(st, "inactive") || strings.Contains(st, "fail"):
			degraded = append(degraded, fmt.Sprintf("%s (%s)", n, owClean(state, 40)))
		case strings.Contains(st, "recover") || strings.Contains(st, "resync") || strings.Contains(st, "reshap"):
			syncing++
		}
	}
	if len(degraded) > 0 {
		problems = append(problems, fmt.Sprintf("bozuk RAID %d: %s", len(degraded), omvList(degraded, " ve %d dizi daha")))
	}
	if syncing > 0 {
		notes = append(notes, fmt.Sprintf("eşitlenen RAID %d", syncing))
	}
	notes = append(notes, unread...)
	if len(problems) > 0 {
		return false, "OpenMediaVault: " + strings.Join(append(problems, notes...), "; ")
	}
	msg := fmt.Sprintf("OpenMediaVault çalışıyor: %d dosya sistemi", len(fss))
	if worstPct >= 0 {
		msg += "; " + fmt.Sprintf("en dolu %%%d (%s)", worstPct, worst)
	}
	if smart != nil {
		msg += "; " + fmt.Sprintf("SMART %d disk", len(smart))
	}
	if len(raid) > 0 {
		msg += "; " + fmt.Sprintf("RAID %d dizi", len(raid))
	}
	for _, n := range notes {
		msg += "; " + n
	}
	if v := owClean(version, 60); v != "" {
		msg += "; " + fmt.Sprintf("OpenMediaVault sürümü %s", v)
	}
	return true, msg
}

func (openmediavaultChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c OpenMediaVaultConfig
	json.Unmarshal(raw, &c)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar: jar,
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
	// call tek RPC çağrısı yapar. msg doluysa iletim/biçim hatası; rpcMsg
	// doluysa OMV hata döndürdü (ileti temizlenmiş, trace yok).
	call := func(service, method string, params any) (resp json.RawMessage, rpcMsg, msg string) {
		body, _ := json.Marshal(map[string]any{"service": service, "method": method, "params": params, "options": nil})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/rpc.php", bytes.NewReader(body))
		if err != nil {
			return nil, "", "OpenMediaVault isteği hazırlanamadı"
		}
		req.Header.Set("Content-Type", "application/json")
		r, err := client.Do(req)
		if ping == 0 {
			ping = time.Since(start).Milliseconds()
		}
		if err != nil {
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			return nil, "", describeErr(ctx, err)
		}
		defer r.Body.Close()
		rb, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
		var out struct {
			Response json.RawMessage `json:"response"`
			Error    *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		ok := json.Unmarshal(rb, &out) == nil
		location := strings.ToLower(r.Header.Get("Location"))
		switch code := r.StatusCode; {
		case code >= 300 && code < 400 && strings.HasPrefix(location, "https://") && strings.HasPrefix(c.URL, "http://"),
			code == http.StatusBadRequest && strings.Contains(string(rb), "HTTP request was sent to HTTPS port"):
			return nil, "", "OpenMediaVault TLS bekliyor: adresi https:// ile yazın"
		case ok && out.Error != nil: // servis yoksa OMV 404 ile JSON hata döndürür
		case code == http.StatusNotFound:
			return nil, "", "OpenMediaVault RPC ucu bulunamadı (HTTP 404): adresi denetleyin"
		case code >= 300 && code < 400:
			return nil, "", fmt.Sprintf("OpenMediaVault yönlendirdi (HTTP %d): adresi doğru şema ve bağlantı noktasıyla yazın", code)
		case !ok:
			if code != http.StatusOK {
				return nil, "", fmt.Sprintf("OpenMediaVault yanıtı HTTP %d", code)
			}
			return nil, "", "OpenMediaVault yanıtı okunamadı: adres OpenMediaVault değil olabilir"
		}
		if out.Error != nil {
			m := owClean(out.Error.Message, 120)
			if m == "" {
				m = fmt.Sprintf("kod %d", out.Error.Code)
			}
			return nil, m, ""
		}
		if r.StatusCode != http.StatusOK {
			return nil, "", fmt.Sprintf("OpenMediaVault yanıtı HTTP %d", r.StatusCode)
		}
		return out.Response, "", ""
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }

	resp, rpcMsg, msg := call("Session", "login", map[string]any{"username": c.Username, "password": c.Password})
	if msg != "" {
		return fail(msg)
	}
	var login struct {
		Authenticated omvBool `json:"authenticated"` // OMV 6/7
		Status        string  `json:"status"`        // OMV 8
	}
	if rpcMsg == "" && json.Unmarshal(resp, &login) != nil {
		return fail("OpenMediaVault yanıtı okunamadı: adres OpenMediaVault değil olabilir")
	}
	switch {
	case rpcMsg != "" && !strings.Contains(strings.ToLower(rpcMsg), "username or password"):
		return fail(fmt.Sprintf("OpenMediaVault oturum açamadı: %s", rpcMsg))
	case login.Status == "challengeRequired":
		return fail("OpenMediaVault iki adımlı doğrulama istiyor: izleme için iki adımlı doğrulaması kapalı ayrı bir kullanıcı açın")
	case rpcMsg != "" || !bool(login.Authenticated) && login.Status != "authenticated":
		return fail("OpenMediaVault kullanıcı adını ya da parolayı reddetti: yönetici grubundaki (openmediavault-admin) bir kullanıcı gerekir")
	}
	defer call("Session", "logout", nil)

	list := map[string]any{"start": 0, "limit": -1}
	var fs struct {
		Data []omvFS `json:"data"`
	}
	resp, rpcMsg, msg = call("FileSystemMgmt", "getList", list)
	if msg != "" {
		return fail(msg)
	}
	if rpcMsg != "" {
		return fail(fmt.Sprintf("OpenMediaVault dosya sistemleri okunamadı (yönetici yetkisi gerekir): %s", rpcMsg))
	}
	if json.Unmarshal(resp, &fs) != nil {
		return fail("OpenMediaVault yanıtı okunamadı: adres OpenMediaVault değil olabilir")
	}
	// Servis hiç yoksa (eklenti kurulu değil) sessizce atlanır; başka bir hata
	// iletide görünür. RAID önce okunur: uyuyan disklerde SMART yavaş olabilir.
	var unread []string
	read := func(service string, dst any) (found bool, fail string) {
		resp, rpcMsg, msg := call(service, "getList", list)
		low := strings.ToLower(rpcMsg)
		if strings.Contains(low, "rpc service") && strings.Contains(low, "not found") {
			return false, ""
		}
		var l struct {
			Data json.RawMessage `json:"data"`
		}
		switch {
		case msg != "" || rpcMsg != "":
			return true, msg + rpcMsg
		case json.Unmarshal(resp, &l) != nil || json.Unmarshal(l.Data, dst) != nil:
			return true, "yanıt okunamadı"
		}
		return true, ""
	}
	var arrays []omvRaid
	found, why := read("MdMgmt", &arrays) // OMV 7 ve sonrası
	if !found {
		_, why = read("RaidMgmt", &arrays) // OMV 6
	}
	if why != "" {
		unread = append(unread, "RAID okunamadı: "+why)
	}
	var disks []omvDisk
	if _, why = read("Smart", &disks); why != "" {
		disks, unread = nil, append(unread, "SMART okunamadı: "+why)
	}
	var sys struct {
		Version string `json:"version"`
	}
	if resp, rpcMsg, msg = call("System", "getInformation", nil); msg == "" && rpcMsg == "" {
		json.Unmarshal(resp, &sys)
	}
	up, m := omvVerdict(c, fs.Data, disks, arrays, sys.Version, unread...)
	return Result{Up: up, PingMs: ping, Message: m}
}
