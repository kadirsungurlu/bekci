package check

import (
	"bytes"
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

// Apache Doris izleyicisi. FE HTTP adresinde (varsayılan 8030) GET /api/health
// okunur: total_backend_num - online_backend_num (kapalı BE) max_offline'ı
// (varsayılan 0) aşarsa ya da çevrim içi BE min_backends'in (formda 1)
// altındaysa down. check_frontends açıksa (kullanıcı adı gerekir)
// /rest/v2/manager/node/frontends okunur, Alive olmayan FE sayısı
// max_fe_down'u aşarsa down. Doris yanlış parolayı HTTP 200 ve gövdede code 401
// ile bildirir; /api/health parolaya bakmaz. FE listesi için yetki gerekmez,
// giriş yapabilen her kullanıcı okur (4.0.5 ile ölçüldü).

type DorisConfig struct {
	URL            string `json:"url"` // ör. http://10.0.0.5:8030
	MinBackends    int    `json:"min_backends"`
	MaxOffline     int    `json:"max_offline"`
	CheckFrontends bool   `json:"check_frontends"`
	MaxFEDown      int    `json:"max_fe_down"`
	Username       string `json:"username,omitempty"`
	Password       string `json:"password,omitempty"`
	IgnoreTLS      bool   `json:"ignore_tls"`
}

type dorisChecker struct{}

func init() { Register("doris", dorisChecker{}) }

func (dorisChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c DorisConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.URL) == "" {
		return nil, invalid("Doris FE adresi gerekli")
	}
	c.URL = panoKoku(c.URL, "login", "home", "playground", "system", "log", "queryprofile", "session", "configuration")
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Doris FE adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if c.MinBackends < 0 || c.MinBackends > 10000 {
		return nil, invalid("En az çevrim içi BE 0-10000 olmalı")
	}
	if c.MaxOffline < 0 || c.MaxOffline > 10000 {
		return nil, invalid("En çok kapalı BE 0-10000 olmalı")
	}
	if c.MaxFEDown < 0 || c.MaxFEDown > 1000 {
		return nil, invalid("En çok kapalı FE 0-1000 olmalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Doris kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
		if c.CheckFrontends {
			return nil, invalid("FE denetimi için Doris kullanıcı adı gerekli")
		}
	}
	if !c.CheckFrontends {
		c.MaxFEDown = 0
	}
	if len(c.Password) > 4096 {
		return nil, invalid("Doris parolası çok uzun")
	}
	return encode(c), nil
}

func (dorisChecker) Target(raw json.RawMessage) string {
	var c DorisConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type dorisHealth struct {
	Status string `json:"status"` // yalnız BE (8040) verir: {"status":"OK","msg":"OK"}
	Data   *struct {
		Online *int `json:"online_backend_num"`
		Total  *int `json:"total_backend_num"`
	} `json:"data"`
}

type dorisNodes struct {
	Data *struct {
		ColumnNames  []string        `json:"columnNames"`
		ColumnNames2 []string        `json:"column_names"`
		Rows         [][]interface{} `json:"rows"`
	} `json:"data"`
}

// dorisHealthVerdict /api/health yanıtını değerlendirir (saf).
func dorisHealthVerdict(c DorisConfig, h dorisHealth) (bool, string) {
	if h.Data == nil && h.Status != "" {
		return false, "Doris BE yanıt verdi: BE değil FE HTTP adresini (varsayılan 8030) girin"
	}
	if h.Data == nil || h.Data.Online == nil || h.Data.Total == nil {
		return false, "Doris yanıtı okunamadı"
	}
	on, total := *h.Data.Online, *h.Data.Total
	off := total - on
	if off < 0 {
		off = 0
	}
	var bad []string
	if off > c.MaxOffline {
		bad = append(bad, fmt.Sprintf("kapalı BE %d/%d, en çok %d", off, total, c.MaxOffline))
	}
	if on < c.MinBackends {
		bad = append(bad, fmt.Sprintf("çevrim içi BE %d, en az %d", on, c.MinBackends))
	}
	if len(bad) > 0 {
		return false, "Doris: " + strings.Join(bad, "; ")
	}
	return true, fmt.Sprintf("Doris çalışıyor: BE %d/%d çevrim içi", on, total)
}

// dorisFEVerdict FE listesinde Alive olmayanları sayar (saf).
func dorisFEVerdict(c DorisConfig, n dorisNodes) (ok bool, msg string, alive, total int) {
	if n.Data == nil {
		return false, "Doris FE listesi okunamadı", 0, 0
	}
	cols := n.Data.ColumnNames
	if len(cols) == 0 {
		cols = n.Data.ColumnNames2
	}
	ai, hi, ni := -1, -1, -1
	for i, col := range cols {
		switch strings.ToLower(col) {
		case "alive":
			ai = i
		case "host", "ip":
			if hi < 0 {
				hi = i
			}
		case "name":
			ni = i
		}
	}
	if ai < 0 {
		return false, "Doris FE listesi okunamadı", 0, 0
	}
	var dead []string
	for _, row := range n.Data.Rows {
		if ai >= len(row) {
			continue
		}
		total++
		if strings.EqualFold(fmt.Sprint(row[ai]), "true") {
			alive++
			continue
		}
		name := fmt.Sprintf("#%d", total)
		if hi >= 0 && hi < len(row) {
			name = fmt.Sprint(row[hi])
		} else if ni >= 0 && ni < len(row) {
			name = fmt.Sprint(row[ni])
		}
		dead = append(dead, truncate(name, 80))
	}
	if total == 0 {
		return false, "Doris FE listesi boş", 0, 0
	}
	if len(dead) > c.MaxFEDown {
		head := dead
		if len(head) > 3 {
			head = append(head[:3:3], fmt.Sprintf("+%d", len(dead)-3))
		}
		return false, fmt.Sprintf("Doris: kapalı FE %d/%d, en çok %d (%s)", len(dead), total, c.MaxFEDown, strings.Join(head, ", ")), alive, total
	}
	return true, "", alive, total
}

func (dorisChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c DorisConfig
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
	fail := func(msg string) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: msg}
	}
	get := func(path string, v any) *Result {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return &r
		}
		// Başlık olmazsa ana olmayan FE, isteği ana FE'ye XML olarak iletir ve
		// biçimi bozuk JSON döndürür ("code":"0", rows nesne).
		req.Header.Set("Accept", "application/json")
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			if strings.Contains(err.Error(), "malformed HTTP") {
				r := fail("Doris bu portta HTTP konuşmuyor: FE HTTP adresini (varsayılan 8030) girin")
				return &r
			}
			r := fail(describeErr(ctx, err))
			return &r
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			r := fail(describeErr(ctx, err))
			return &r
		}
		code := resp.StatusCode
		var r Result
		var head struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		switch {
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			r = fail(fmt.Sprintf("Doris erişimi reddetti (HTTP %d): kullanıcı adı ve parolayı denetleyin", code))
		case code >= 300 && code < 400:
			r = fail(fmt.Sprintf("Doris yönlendirdi (HTTP %d): FE adresini denetleyin", code))
		case code == http.StatusNotFound:
			r = fail("Doris API bulunamadı (HTTP 404): FE HTTP adresini (varsayılan 8030) denetleyin")
		case code == http.StatusServiceUnavailable && bytes.Contains(b, []byte("not ready")):
			r = fail("Doris FE henüz hazır değil (HTTP 503): açılıyor ya da kümeye katılamadı")
		case code != http.StatusOK:
			r = fail(fmt.Sprintf("Doris yanıtı HTTP %d", code))
		case bytes.HasPrefix(bytes.TrimSpace(b), []byte("<")):
			r = fail("Doris API yerine web sayfası döndü: yalnız FE kök adresini girin")
		case json.Unmarshal(b, &head) != nil:
			r = fail("Doris yanıtı okunamadı")
		case head.Code == http.StatusUnauthorized || head.Code == http.StatusForbidden:
			// data burada nesne değil metindir ("Access denied for user ...").
			r = fail(fmt.Sprintf("Doris erişimi reddetti (kod %d): kullanıcı adı ve parolayı denetleyin", head.Code))
		case head.Code != 0:
			r = fail(fmt.Sprintf("Doris hata döndürdü (kod %d): %s", head.Code, truncate(head.Msg, 200)))
		case json.Unmarshal(b, v) != nil:
			r = fail("Doris yanıtı okunamadı")
		default:
			return nil
		}
		return &r
	}
	var h dorisHealth
	if r := get("/api/health", &h); r != nil {
		return *r
	}
	ok, msg := dorisHealthVerdict(c, h)
	if !ok || !c.CheckFrontends {
		return Result{Up: ok, PingMs: time.Since(start).Milliseconds(), Message: msg}
	}
	var n dorisNodes
	if r := get("/rest/v2/manager/node/frontends", &n); r != nil {
		return *r
	}
	fok, fmsg, alive, total := dorisFEVerdict(c, n)
	if !fok {
		return fail(fmsg)
	}
	return Result{Up: true, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("Doris çalışıyor: BE %d/%d çevrim içi, FE %d/%d çalışıyor", *h.Data.Online, *h.Data.Total, alive, total)}
}
