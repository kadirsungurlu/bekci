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
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// PRTG Network Monitor izleyicisi (klasik HTTP API). API belirteci (apitoken)
// sorgu parametresiyle GET /api/table.json?content=sensors okunur: status_raw
// 5 (Down), 13 (Down, onaylı) ya da 14 (Down, kısmi) olan sensör sorunlu
// sayılır; warn_down açıksa 4 (Warning) da. Sayı max_down sınırını aşarsa
// down, ilk 5 "cihaz / sensör (durum)" iletide. Warning (4) ve Unusual (10)
// sensörler iletide sayılır; duraklatılmışlar (7-12) sayılmaz. Cihaz ve grup
// süzgeci (virgülle, sonda * önek) yalnız uyan sensörleri sayar. Sağlıklıyken
// GET /api/status.json sürümü iletiye eklenir. Yönlendirme izlenmez; belirteç
// adreste gittiği için hata iletilerine adres yazılmaz.

type PRTGConfig struct {
	URL       string `json:"url"` // ör. https://prtg.ornek.com
	Token     string `json:"token,omitempty"`
	MaxDown   int    `json:"max_down"`
	WarnDown  bool   `json:"warn_down"`
	Devices   string `json:"devices,omitempty"`
	Groups    string `json:"groups,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type prtgChecker struct{}

func init() { Register("prtg", prtgChecker{}) }

func prtgNames(s, badMsg, longMsg string) (string, error) {
	parts := argocdList(s)
	for _, p := range parts {
		if len(p) > 255 || strings.Contains(strings.TrimSuffix(p, "*"), "*") {
			return "", invalid(badMsg, p)
		}
	}
	if len(parts) > 100 {
		return "", invalid("%s", longMsg)
	}
	return strings.Join(parts, ","), nil
}

func (prtgChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c PRTGConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	for _, s := range []string{"/api", "/index.htm", "/welcome.htm"} {
		c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, s), "/")
	}
	if c.URL == "" {
		return nil, invalid("PRTG adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("PRTG adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("PRTG API belirteci gerekli")
	}
	if strings.ContainsAny(c.Token, " \t\r\n&#?") || len(c.Token) > 512 {
		return nil, invalid("PRTG API belirteci boşluk ya da & ? # içermemeli")
	}
	if c.MaxDown < 0 || c.MaxDown > 100000 {
		return nil, invalid("PRTG çalışmayan sensör sınırı 0-100000 olmalı")
	}
	if c.Devices, err = prtgNames(c.Devices, "PRTG cihaz adı geçersiz: %s", "PRTG cihaz listesi en çok 100 ad"); err != nil {
		return nil, err
	}
	if c.Groups, err = prtgNames(c.Groups, "PRTG grup adı geçersiz: %s", "PRTG grup listesi en çok 100 ad"); err != nil {
		return nil, err
	}
	return encode(c), nil
}

func (prtgChecker) Target(raw json.RawMessage) string {
	var c PRTGConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type prtgSensor struct {
	Device    string          `json:"device"`
	Group     string          `json:"group"`
	Sensor    string          `json:"sensor"`
	Status    string          `json:"status"`
	StatusRaw json.RawMessage `json:"status_raw"`
}

func (s prtgSensor) code() int {
	v := strings.Trim(strings.TrimSpace(string(s.StatusRaw)), `"`)
	n, _ := strconv.Atoi(v)
	return n
}

// prtgVerdict sensör listesini değerlendirir (saf).
func prtgVerdict(c PRTGConfig, sensors []prtgSensor) (bool, string) {
	var devs, grps []string
	if c.Devices != "" {
		devs = strings.Split(c.Devices, ",")
	}
	if c.Groups != "" {
		grps = strings.Split(c.Groups, ",")
	}
	var bad []string
	total, warn, unusual := 0, 0, 0
	for _, s := range sensors {
		if devs != nil && !netbirdMatch(devs, s.Device) {
			continue
		}
		if grps != nil && !netbirdMatch(grps, s.Group) {
			continue
		}
		total++
		code := s.code()
		switch code {
		case 4:
			warn++
			if !c.WarnDown {
				continue
			}
		case 10:
			unusual++
			continue
		case 5, 13, 14:
		default:
			continue
		}
		label := strings.TrimSpace(s.Status)
		if label == "" {
			label = strconv.Itoa(code)
		}
		bad = append(bad, truncate(s.Device, 60)+" / "+truncate(s.Sensor, 60)+" ("+truncate(label, 30)+")")
	}
	if (devs != nil || grps != nil) && total == 0 {
		return false, "PRTG: süzgece uyan sensör yok"
	}
	if len(bad) > c.MaxDown {
		if len(bad) > 5 {
			return false, fmt.Sprintf("PRTG: %d/%d sensör sorunlu: %s ve %d sensör daha", len(bad), total, strings.Join(bad[:5], ", "), len(bad)-5)
		}
		return false, fmt.Sprintf("PRTG: %d/%d sensör sorunlu: %s", len(bad), total, strings.Join(bad, ", "))
	}
	msg := fmt.Sprintf("PRTG çalışıyor: %d sensör", total)
	if len(bad) > 0 {
		msg += "; " + fmt.Sprintf("sorunlu %d (sınır %d)", len(bad), c.MaxDown)
	}
	if warn > 0 && !c.WarnDown {
		msg += "; " + fmt.Sprintf("uyarı %d", warn)
	}
	if unusual > 0 {
		msg += "; " + fmt.Sprintf("olağandışı %d", unusual)
	}
	return true, msg
}

// prtgVersion GET /api/status.json yanıtından sürümü okur (saf).
func prtgVersion(body []byte) string {
	var st struct {
		Version string `json:"Version"`
	}
	if json.Unmarshal(body, &st) != nil {
		return ""
	}
	v := strings.TrimSpace(st.Version)
	if i := strings.IndexByte(v, '+'); i > 0 {
		v = v[:i]
	}
	if v == "" || len(v) > 60 || strings.ContainsAny(v, "<>{}\r\n\t ") {
		return ""
	}
	return v
}

func (prtgChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c PRTGConfig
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
	get := func(path string, q url.Values, limit int64) (int, string, []byte, error) {
		q.Set("apitoken", c.Token)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path+"?"+q.Encode(), nil)
		if err != nil {
			return 0, "", nil, errors.New("PRTG isteği hazırlanamadı")
		}
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			// url.Error adresi (ve belirteci) içerir: yalnız iç hata kalır.
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			return 0, "", nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, resp.Header.Get("Content-Type"), body, nil
	}
	start := time.Now()
	q := url.Values{}
	q.Set("content", "sensors")
	q.Set("columns", "objid,device,group,sensor,status")
	q.Set("count", "50000")
	code, ctype, body, err := get("/api/table.json", q, 32<<20)
	ping := time.Since(start).Milliseconds()
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	var tbl struct {
		Sensors *[]prtgSensor `json:"sensors"`
	}
	switch {
	case code == http.StatusUnauthorized || code == http.StatusBadRequest && strings.Contains(strings.ToLower(string(body)), "token"):
		return fail("PRTG kimliği reddetti (HTTP 401): API belirtecini denetleyin; belirteç Kurulum > Hesap Ayarları > API Anahtarları bölümünde açılır")
	case code == http.StatusForbidden:
		return fail("PRTG erişimi reddetti (HTTP 403): belirtecin kullanıcısına izlenecek nesnelerde okuma izni verin")
	case code == http.StatusNotFound:
		return fail("PRTG API ucu bulunamadı (HTTP 404): adresi denetleyin (PRTG web arayüzünün adresi)")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("PRTG yönlendirdi (HTTP %d): adresi https:// ile yazın", code))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("PRTG yanıtı HTTP %d", code))
	case !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, &tbl) != nil || tbl.Sensors == nil:
		return fail("PRTG yanıtı okunamadı: adres PRTG API'si değil olabilir")
	}
	up, msg := prtgVerdict(c, *tbl.Sensors)
	if !up {
		return fail(msg)
	}
	if vc, _, vb, err := get("/api/status.json", url.Values{}, 256<<10); err == nil && vc == http.StatusOK {
		if v := prtgVersion(vb); v != "" {
			msg += "; " + fmt.Sprintf("PRTG sürümü %s", v)
		}
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
