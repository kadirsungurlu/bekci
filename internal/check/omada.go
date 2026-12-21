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
	"regexp"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// TP-Link Omada izleyicisi (Omada SDN denetleyicisi 5.9+ / Omada Cloud
// Essentials, Open API). Her denetimde istemci kimliği + gizliyle
// /openapi/authorize/token?grant_type=client_credentials erişim belirteci
// alınır (Authorization: AccessToken=...). omadacId verilmezse kimliksiz
// /api/info yanıtından okunur (sürüm de oradan). Siteler
// /openapi/v1/{omadacId}/sites, her sitenin cihazları .../sites/{id}/devices
// sayfalı okunur; bağlı olmayan (Disconnected, Heartbeat Missed, Isolated)
// cihaz sayısı max_offline sınırını aşarsa down, ilk 5 ad iletide. Bekleyen
// (Pending, benimsenmemiş) cihaz sayılmaz. sites ve devices süzgeçleri
// (virgülle, sonda * önek); uyan site/cihaz yoksa down. Yalnız okuma;
// yönlendirme izlenmez, gizli iletiye girmez.

type OmadaConfig struct {
	URL          string `json:"url"`
	OmadacID     string `json:"omadac_id,omitempty"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret,omitempty"`
	Sites        string `json:"sites,omitempty"`
	Devices      string `json:"devices,omitempty"`
	MaxOffline   int    `json:"max_offline"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type omadaChecker struct{}

func init() { Register("omada", omadaChecker{}) }

var omadaIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func (omadaChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c OmadaConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Omada adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Omada adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.OmadacID = strings.TrimSpace(c.OmadacID)
	if c.OmadacID != "" && !omadaIDRe.MatchString(c.OmadacID) {
		return nil, invalid("Omada denetleyici kimliği (omadacId) geçersiz")
	}
	c.ClientID = strings.TrimSpace(c.ClientID)
	c.ClientSecret = strings.TrimSpace(c.ClientSecret)
	if c.ClientID == "" || c.ClientSecret == "" {
		return nil, invalid("Omada istemci kimliği ve gizlisi gerekli")
	}
	if len(c.ClientID) > 256 || len(c.ClientSecret) > 512 || strings.ContainsAny(c.ClientID+c.ClientSecret, "\r\n\t \"") {
		return nil, invalid("Omada istemci kimliği ya da gizlisi geçersiz")
	}
	for _, f := range []*string{&c.Sites, &c.Devices} {
		parts := argocdList(*f)
		if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
			return nil, invalid("Omada süzgeci çok uzun")
		}
		*f = strings.Join(parts, ",")
	}
	if c.MaxOffline < 0 || c.MaxOffline > 100000 {
		return nil, invalid("En çok bağlı olmayan cihaz 0-100000 olmalı")
	}
	return encode(c), nil
}

func (omadaChecker) Target(raw json.RawMessage) string {
	var c OmadaConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type omadaEnvelope struct {
	ErrorCode *int            `json:"errorCode"`
	Msg       string          `json:"msg"`
	Result    json.RawMessage `json:"result"`
}

type omadaPage struct {
	TotalRows int             `json:"totalRows"`
	Data      json.RawMessage `json:"data"`
}

type omadaSite struct {
	ID   string `json:"siteId"`
	Name string `json:"name"`
}

type omadaDevice struct {
	Name     string `json:"name"`
	MAC      string `json:"mac"`
	Status   *int   `json:"status"`
	Category *int   `json:"statusCategory"`
}

// omadaCategory cihaz durumunu kategoriye çevirir: 0 bağlı değil, 1 bağlı,
// 2 bekliyor, 3 kalp atışı kayıp, 4 yalıtılmış. statusCategory yoksa ayrıntılı
// status kodundan (onlar basamağı) türetilir; o da yoksa -1.
func omadaCategory(d omadaDevice) int {
	if d.Category != nil {
		return *d.Category
	}
	if d.Status == nil {
		return -1
	}
	s := *d.Status
	switch {
	case s < 10:
		return 0
	case s < 20:
		return 1
	case s < 30:
		return 2
	case s < 40:
		return 3
	}
	return 4
}

// omadaStatus HTTP yanıt kodunu değerlendirir; boş dize tamam demektir.
func omadaStatus(code int) string {
	switch {
	case code == http.StatusOK:
		return ""
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("Omada erişimi reddetti (HTTP %d)", code)
	case code == http.StatusNotFound:
		return "Omada Open API bulunamadı (HTTP 404): adresi ve denetleyici sürümünü (5.9+) denetleyin"
	case code >= 300 && code < 400:
		return fmt.Sprintf("Omada yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("Omada yanıtı HTTP %d", code)
}

// omadaResult zarfı açar; hata iletisi boşsa result döner.
func omadaResult(body []byte) (json.RawMessage, string) {
	var e omadaEnvelope
	if json.Unmarshal(body, &e) != nil || e.ErrorCode == nil {
		return nil, "Omada yanıtı okunamadı: adres Omada denetleyicisi olmayabilir"
	}
	if *e.ErrorCode != 0 {
		return nil, fmt.Sprintf("Omada hata kodu %d: %s", *e.ErrorCode, truncate(e.Msg, 120))
	}
	return e.Result, ""
}

// omadaVerdict siteleri ve cihazları değerlendirir (saf). devices site kimliğine göre.
func omadaVerdict(c OmadaConfig, sites []omadaSite, devices map[string][]omadaDevice) (bool, string) {
	var siteF, devF []string
	if c.Sites != "" {
		siteF = strings.Split(c.Sites, ",")
	}
	if c.Devices != "" {
		devF = strings.Split(c.Devices, ",")
	}
	ns, total, pending := 0, 0, 0
	var bad []string
	for _, s := range sites {
		if !netbirdMatch(siteF, s.Name) {
			continue
		}
		ns++
		for _, d := range devices[s.ID] {
			name := d.Name
			if name == "" {
				name = d.MAC
			}
			if !netbirdMatch(devF, name) {
				continue
			}
			total++
			switch omadaCategory(d) {
			case 1:
			case 2:
				pending++
			default:
				bad = append(bad, truncate(name, 60))
			}
		}
	}
	if ns == 0 {
		return false, "Omada: süzgece uyan site yok"
	}
	if total == 0 && c.Devices != "" {
		return false, "Omada: süzgece uyan cihaz yok"
	}
	if len(bad) > c.MaxOffline {
		list := bad
		if len(list) > 5 {
			list = list[:5]
		}
		return false, fmt.Sprintf("Omada: %d/%d cihaz bağlı değil: %s", len(bad), total, strings.Join(list, ", "))
	}
	if pending > 0 {
		return true, fmt.Sprintf("Omada çalışıyor: %d site, %d cihaz, %d bağlı değil, %d bekliyor", ns, total, len(bad), pending)
	}
	return true, fmt.Sprintf("Omada çalışıyor: %d site, %d cihaz, %d bağlı değil", ns, total, len(bad))
}

func (omadaChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c OmadaConfig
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
	token := ""
	call := func(method, path string, body []byte) (json.RawMessage, string) {
		var rd io.Reader
		if body != nil {
			rd = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.URL+path, rd)
		if err != nil {
			return nil, describeErr(ctx, err)
		}
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "AccessToken="+token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, describeErr(ctx, err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		if m := omadaStatus(resp.StatusCode); m != "" {
			return nil, m
		}
		return omadaResult(b)
	}
	fail := func(msg string) Result {
		r := down(msg)
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	version := ""
	omadac := c.OmadacID
	if res, msg := call(http.MethodGet, "/api/info", nil); msg == "" {
		var info struct {
			Ver string `json:"controllerVer"`
			ID  string `json:"omadacId"`
		}
		json.Unmarshal(res, &info)
		version = truncate(info.Ver, 40)
		if omadac == "" && omadaIDRe.MatchString(info.ID) {
			omadac = info.ID
		}
	} else if omadac == "" {
		return fail(msg)
	}
	if omadac == "" {
		return fail("Omada denetleyici kimliği (omadacId) bulunamadı: alanı elle girin")
	}
	ping := time.Since(start).Milliseconds()
	cred, _ := json.Marshal(map[string]string{"omadacId": omadac, "client_id": c.ClientID, "client_secret": c.ClientSecret})
	res, msg := call(http.MethodPost, "/openapi/authorize/token?grant_type=client_credentials", cred)
	if msg != "" {
		return fail(msg)
	}
	var tok struct {
		AccessToken string `json:"accessToken"`
	}
	if json.Unmarshal(res, &tok) != nil || tok.AccessToken == "" || strings.ContainsAny(tok.AccessToken, "\r\n") {
		return fail("Omada erişim belirteci alınamadı")
	}
	token = tok.AccessToken
	base := "/openapi/v1/" + url.PathEscape(omadac) + "/sites"
	// pages sayfalı listeyi okur (en çok 20 sayfa x 1000).
	pages := func(path string, out func(json.RawMessage) int) string {
		got := 0
		for page := 1; page <= 20; page++ {
			res, msg := call(http.MethodGet, fmt.Sprintf("%s?page=%d&pageSize=1000", path, page), nil)
			if msg != "" {
				return msg
			}
			var p omadaPage
			if json.Unmarshal(res, &p) != nil {
				return "Omada yanıtı okunamadı: adres Omada denetleyicisi olmayabilir"
			}
			n := out(p.Data)
			got += n
			if n == 0 || got >= p.TotalRows {
				break
			}
		}
		return ""
	}
	var sites []omadaSite
	if msg := pages(base, func(d json.RawMessage) int {
		var l []omadaSite
		json.Unmarshal(d, &l)
		sites = append(sites, l...)
		return len(l)
	}); msg != "" {
		return fail(msg)
	}
	var siteF []string
	if c.Sites != "" {
		siteF = strings.Split(c.Sites, ",")
	}
	devices := map[string][]omadaDevice{}
	for _, s := range sites {
		if !netbirdMatch(siteF, s.Name) || s.ID == "" {
			continue
		}
		if msg := pages(base+"/"+url.PathEscape(s.ID)+"/devices", func(d json.RawMessage) int {
			var l []omadaDevice
			json.Unmarshal(d, &l)
			devices[s.ID] = append(devices[s.ID], l...)
			return len(l)
		}); msg != "" {
			return fail(msg)
		}
	}
	up, m := omadaVerdict(c, sites, devices)
	if version != "" {
		m += "; " + fmt.Sprintf("Omada sürümü %s", version)
	}
	return Result{Up: up, PingMs: ping, Message: m}
}
