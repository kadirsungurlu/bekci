package check

import (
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

// Synology DSM izleyicisi (DSM 6.2/7.x, <adres>/webapi/entry.cgi).
// SYNO.API.Auth login (POST form, format=sid; 2FA açık hesap açık iletiyle
// reddedilir) sonra aynı oturumla SYNO.Storage.CGI.Storage load_info:
// depolama havuzu ya da birim bozuk (degraded/crashed) down, diğer normal dışı
// durum iletide; bağlı birim doluluğu max_used_pct'yi (0 kapalı) aşarsa down;
// disk durumu bozuk ya da SMART normal değilse down. SYNO.Core.System info
// sürüm ve sıcaklık (okunamazsa yok sayılır). Sonda logout. Yalnız okuma;
// yönlendirme izlenmez, parola ve oturum kimliği iletiye yazılmaz.

type SynologyConfig struct {
	URL        string `json:"url"` // ör. https://nas.local:5001
	Username   string `json:"username"`
	Password   string `json:"password,omitempty"`
	MaxUsedPct int    `json:"max_used_pct"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type synologyChecker struct{}

func init() { Register("synology", synologyChecker{}) }

func (synologyChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	c := SynologyConfig{MaxUsedPct: 90}
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, "/webapi/entry.cgi"), "/")
	c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, "/webapi"), "/")
	if c.URL == "" {
		return nil, invalid("Synology adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Synology adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" {
		return nil, invalid("Synology kullanıcı adı gerekli")
	}
	if strings.ContainsAny(c.Username, "\t\r\n") || len(c.Username) > 256 {
		return nil, invalid("Synology kullanıcı adı geçersiz")
	}
	if len(c.Password) > 1024 {
		return nil, invalid("Synology parolası çok uzun")
	}
	if c.MaxUsedPct < 0 || c.MaxUsedPct > 100 {
		return nil, invalid("Synology doluluk sınırı 0-100 olmalı")
	}
	return encode(c), nil
}

func (synologyChecker) Target(raw json.RawMessage) string {
	var c SynologyConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type synoPool struct {
	ID     string `json:"id"`
	Num    omvInt `json:"num_id"`
	Status string `json:"status"`
}

type synoVolume struct {
	ID      string `json:"id"`
	VolPath string `json:"vol_path"`
	Status  string `json:"status"`
	Size    struct {
		Total omvInt `json:"total"`
		Used  omvInt `json:"used"`
	} `json:"size"`
}

type synoDisk struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	SmartStatus string `json:"smart_status"`
}

type synoStorage struct {
	Pools   []synoPool   `json:"storagePools"`
	Volumes []synoVolume `json:"volumes"`
	Disks   []synoDisk   `json:"disks"`
}

// synoBad bozuk sayılan durum (havuz, birim, disk).
func synoBad(st string) bool {
	st = strings.ToLower(st)
	for _, k := range []string{"degrad", "crash", "fail", "abnormal", "broken"} {
		if strings.Contains(st, k) {
			return true
		}
	}
	return false
}

// synoBenign normal ya da zararsız arka plan durumu.
func synoBenign(st string) bool {
	switch strings.ToLower(strings.TrimSpace(st)) {
	case "", "normal", "background", "expanding", "data_scrubbing", "initialized", "not_initialized", "not_use", "none":
		return true
	}
	return false
}

func synoName(v ...string) string {
	for _, s := range v {
		if s = owClean(s, 40); s != "" {
			return s
		}
	}
	return "?"
}

// synoVerdict load_info sonucunu değerlendirir (saf).
func synoVerdict(c SynologyConfig, s synoStorage, version string, temp int) (bool, string) {
	var problems, notes []string
	var badPools, badVols, full, badDisks, other []string
	for _, p := range s.Pools {
		n := synoName(p.ID)
		switch {
		case synoBad(p.Status):
			badPools = append(badPools, fmt.Sprintf("%s (%s)", n, owClean(p.Status, 30)))
		case !synoBenign(p.Status):
			other = append(other, fmt.Sprintf("%s (%s)", n, owClean(p.Status, 30)))
		}
	}
	worstPct, worst := -1, ""
	for _, v := range s.Volumes {
		n := synoName(v.VolPath, v.ID)
		switch {
		case synoBad(v.Status):
			badVols = append(badVols, fmt.Sprintf("%s (%s)", n, owClean(v.Status, 30)))
		case !synoBenign(v.Status):
			other = append(other, fmt.Sprintf("%s (%s)", n, owClean(v.Status, 30)))
		}
		if v.Size.Total > 0 {
			p := int(float64(v.Size.Used) * 100 / float64(v.Size.Total))
			if p > worstPct {
				worstPct, worst = p, n
			}
			if c.MaxUsedPct > 0 && p > c.MaxUsedPct {
				full = append(full, fmt.Sprintf("%s doluluk %%%d", n, p))
			}
		}
	}
	for _, d := range s.Disks {
		n := synoName(d.Name, d.ID)
		sm := strings.ToLower(strings.TrimSpace(d.SmartStatus))
		switch {
		case synoBad(d.Status):
			badDisks = append(badDisks, fmt.Sprintf("%s (%s)", n, owClean(d.Status, 30)))
		case sm != "" && sm != "normal":
			badDisks = append(badDisks, fmt.Sprintf("%s (SMART %s)", n, owClean(d.SmartStatus, 30)))
		}
	}
	if len(badPools) > 0 {
		problems = append(problems, fmt.Sprintf("bozuk depolama havuzu %d: %s", len(badPools), omvList(badPools, " ve %d havuz daha")))
	}
	if len(badVols) > 0 {
		problems = append(problems, fmt.Sprintf("bozuk birim %d: %s", len(badVols), omvList(badVols, " ve %d birim daha")))
	}
	if len(full) > 0 {
		problems = append(problems, fmt.Sprintf("%%%d üstü dolu birim %d: %s", c.MaxUsedPct, len(full), omvList(full, " ve %d birim daha")))
	}
	if len(badDisks) > 0 {
		problems = append(problems, fmt.Sprintf("sorunlu disk %d: %s", len(badDisks), omvList(badDisks, " ve %d disk daha")))
	}
	if len(other) > 0 {
		notes = append(notes, fmt.Sprintf("dikkat gerektiren durum %d: %s", len(other), omvList(other, " ve %d öğe daha")))
	}
	if len(problems) > 0 {
		return false, "Synology: " + strings.Join(append(problems, notes...), "; ")
	}
	msg := fmt.Sprintf("Synology çalışıyor: %d birim, %d disk", len(s.Volumes), len(s.Disks))
	if worstPct >= 0 {
		msg += "; " + fmt.Sprintf("en dolu %%%d (%s)", worstPct, worst)
	}
	for _, n := range notes {
		msg += "; " + n
	}
	if temp > 0 {
		msg += "; " + fmt.Sprintf("sistem sıcaklığı %d °C", temp)
	}
	if v := owClean(version, 60); v != "" {
		msg += "; " + fmt.Sprintf("Synology sürümü %s", v)
	}
	return true, msg
}

// synoAuthMsg SYNO.API.Auth hata kodunu iletiye çevirir.
func synoAuthMsg(code int) string {
	switch code {
	case 400:
		return "Synology kullanıcı adını ya da parolayı reddetti"
	case 401:
		return "Synology hesabı devre dışı"
	case 402:
		return "Synology hesabının bu işleme izni yok"
	case 403, 404, 406:
		return "Synology hesabında iki adımlı doğrulama açık: izleme için 2FA'sız ayrı bir yönetici hesabı açın"
	case 407:
		return "Synology bu IP adresini engelledi (otomatik engelleme)"
	case 408, 409, 410:
		return "Synology hesabının parolası süresi dolmuş ya da değiştirilmeli"
	}
	return fmt.Sprintf("Synology oturumu açılamadı (kod %d)", code)
}

func (synologyChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c SynologyConfig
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
	// call tek API çağrısı (POST form). msg doluysa iletim/biçim hatası;
	// code > 0 ise DSM success:false döndürdü.
	call := func(form url.Values) (data json.RawMessage, code int, msg string) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/webapi/entry.cgi", strings.NewReader(form.Encode()))
		if err != nil {
			return nil, 0, "Synology isteği hazırlanamadı"
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r, err := client.Do(req)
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
		defer r.Body.Close()
		rb, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
		var out struct {
			Success *bool           `json:"success"`
			Data    json.RawMessage `json:"data"`
			Error   struct {
				Code int `json:"code"`
			} `json:"error"`
		}
		ok := json.Unmarshal(rb, &out) == nil && out.Success != nil
		switch sc := r.StatusCode; {
		case sc == http.StatusNotFound:
			return nil, 0, "Synology API ucu bulunamadı (HTTP 404): adresi denetleyin"
		case sc >= 300 && sc < 400:
			return nil, 0, fmt.Sprintf("Synology yönlendirdi (HTTP %d): adresi doğru şema ve bağlantı noktasıyla yazın (5000/5001)", sc)
		case sc != http.StatusOK:
			return nil, 0, fmt.Sprintf("Synology yanıtı HTTP %d", sc)
		case !ok:
			return nil, 0, "Synology yanıtı okunamadı: adres Synology DSM değil olabilir"
		}
		if !*out.Success {
			if out.Error.Code == 0 {
				out.Error.Code = -1
			}
			return nil, out.Error.Code, ""
		}
		return out.Data, 0, ""
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }

	data, code, msg := call(url.Values{
		"api": {"SYNO.API.Auth"}, "version": {"6"}, "method": {"login"},
		"account": {c.Username}, "passwd": {c.Password}, "session": {"bekci"}, "format": {"sid"},
	})
	if msg != "" {
		return fail(msg)
	}
	if code != 0 {
		return fail(synoAuthMsg(code))
	}
	var login struct {
		SID string `json:"sid"`
	}
	if json.Unmarshal(data, &login) != nil || login.SID == "" {
		return fail("Synology yanıtı okunamadı: adres Synology DSM değil olabilir")
	}
	sid := login.SID
	defer call(url.Values{"api": {"SYNO.API.Auth"}, "version": {"6"}, "method": {"logout"}, "session": {"bekci"}, "_sid": {sid}})

	data, code, msg = call(url.Values{"api": {"SYNO.Storage.CGI.Storage"}, "version": {"1"}, "method": {"load_info"}, "_sid": {sid}})
	if msg != "" {
		return fail(msg)
	}
	if code != 0 {
		return fail(fmt.Sprintf("Synology depolama bilgisi okunamadı (kod %d): yönetici grubunda (administrators) bir hesap gerekir", code))
	}
	var st synoStorage
	if json.Unmarshal(data, &st) != nil {
		return fail("Synology yanıtı okunamadı: adres Synology DSM değil olabilir")
	}
	var sys struct {
		Firmware string `json:"firmware_ver"`
		Temp     omvInt `json:"sys_temp"`
	}
	if data, code, msg = call(url.Values{"api": {"SYNO.Core.System"}, "version": {"1"}, "method": {"info"}, "_sid": {sid}}); msg == "" && code == 0 {
		json.Unmarshal(data, &sys)
	}
	up, m := synoVerdict(c, st, sys.Firmware, int(sys.Temp))
	return Result{Up: up, PingMs: ping, Message: m}
}
