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

// Rancher izleyicisi. GET /v3/clusters Bearer API anahtarıyla
// (token-xxxxx:gizli) okunur. state "active" olmayan ya da Ready koşulu
// "False" olan küme sorunlu sayılır; "updating" iken Ready True olan küme
// yalnız iletide (güncelleniyor) sayılır. Sorunlu sayısı max_down sınırını
// aşarsa down; ilk 5 ad durumuyla iletide. clusters (virgülle, sonda * önek)
// süzgeci küme adına uygulanır; uyan yoksa down. Süzgeçsiz hiç küme dönmezse de
// down: Rancher, küme görme yetkisi olmayan anahtara 403 değil 200 ve boş liste
// verir (2.16'da ölçüldü). Sayfalama pagination.next sorgusuyla, hep ayardaki
// adresten izlenir (en çok 20 sayfa). Sağlıklıyken
// GET /v3/settings/server-version sürümü iletiye eklenir. Yönlendirme
// izlenmez (giriş sayfasına düşmesin).

type RancherConfig struct {
	URL       string `json:"url"` // ör. https://rancher.ornek.com
	Token     string `json:"token,omitempty"`
	MaxDown   int    `json:"max_down"`
	Clusters  string `json:"clusters,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type rancherChecker struct{}

func init() { Register("rancher", rancherChecker{}) }

func (rancherChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c RancherConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Yapıştırılan pano ya da API adresi (/dashboard/c/local/explorer) köke iner.
	c.URL = panoKoku(c.URL, "dashboard", "v3", "v1")
	if c.URL == "" {
		return nil, invalid("Rancher adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Rancher adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Rancher API anahtarı gerekli")
	}
	if strings.ContainsAny(c.Token, " \t\r\n") || len(c.Token) > 512 {
		return nil, invalid("Rancher API anahtarı boşluk içermemeli")
	}
	if c.MaxDown < 0 || c.MaxDown > 10000 {
		return nil, invalid("Rancher sorunlu küme sınırı 0-10000 olmalı")
	}
	parts := argocdList(c.Clusters)
	for _, p := range parts {
		if len(p) > 255 || strings.Contains(strings.TrimSuffix(p, "*"), "*") {
			return nil, invalid("Rancher küme adı geçersiz: %s", p)
		}
	}
	if len(parts) > 100 {
		return nil, invalid("Rancher küme listesi en çok 100 ad")
	}
	c.Clusters = strings.Join(parts, ",")
	return encode(c), nil
}

func (rancherChecker) Target(raw json.RawMessage) string {
	var c RancherConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type rancherCluster struct {
	Name       string `json:"name"`
	State      string `json:"state"`
	Conditions []struct {
		Type   string `json:"type"`
		Status string `json:"status"`
	} `json:"conditions"`
}

// rancherVerdict küme listesini değerlendirir (saf).
func rancherVerdict(c RancherConfig, clusters []rancherCluster) (bool, string) {
	var names []string
	if c.Clusters != "" {
		names = strings.Split(c.Clusters, ",")
	}
	var bad []string
	total, updating := 0, 0
	for _, cl := range clusters {
		if names != nil && !netbirdMatch(names, cl.Name) {
			continue
		}
		total++
		ready := ""
		for _, cond := range cl.Conditions {
			if strings.EqualFold(cond.Type, "Ready") {
				ready = strings.ToLower(cond.Status)
			}
		}
		st := strings.ToLower(cl.State)
		switch {
		case ready == "false":
			if st == "" || st == "active" {
				st = "not ready"
			}
		case st == "active":
			continue
		case st == "updating" && ready == "true":
			updating++
			continue
		}
		if st == "" {
			st = "?"
		}
		bad = append(bad, truncate(cl.Name, 60)+" ("+truncate(st, 30)+")")
	}
	if names != nil && total == 0 {
		return false, "Rancher: süzgece uyan küme yok"
	}
	if total == 0 {
		return false, "Rancher hiç küme döndürmedi: anahtarın sahibine kümeleri görme yetkisi verin"
	}
	if len(bad) > c.MaxDown {
		if len(bad) > 5 {
			return false, fmt.Sprintf("Rancher: %d/%d küme sorunlu: %s ve %d küme daha", len(bad), total, strings.Join(bad[:5], ", "), len(bad)-5)
		}
		return false, fmt.Sprintf("Rancher: %d/%d küme sorunlu: %s", len(bad), total, strings.Join(bad, ", "))
	}
	msg := fmt.Sprintf("Rancher çalışıyor: %d küme", total)
	if len(bad) > 0 {
		msg += "; " + fmt.Sprintf("sorunlu %d (sınır %d)", len(bad), c.MaxDown)
	}
	if updating > 0 {
		msg += "; " + fmt.Sprintf("güncelleniyor %d", updating)
	}
	return true, msg
}

// rancherNext sonraki sayfanın adresini verir. Rancher bağlantıyı isteğin Host ve
// X-Forwarded-Proto başlıklarından kurar; vekil arkasında şema ya da ad ayardakinden
// farklı olabilir, bu yüzden yalnız sorgusu alınır (anahtar başka adrese gitmez).
func rancherNext(base, next string) string {
	u, err := url.Parse(next)
	if next == "" || err != nil || u.RawQuery == "" {
		return ""
	}
	return base + "/v3/clusters?" + u.RawQuery
}

// rancherVersion GET /v3/settings/server-version yanıtından sürümü okur.
func rancherVersion(body []byte) string {
	var resp struct {
		Value string `json:"value"`
	}
	if json.Unmarshal(body, &resp) != nil {
		return ""
	}
	v := strings.TrimSpace(resp.Value)
	if v == "" || len(v) > 60 || strings.ContainsAny(v, "<>{}\r\n\t ") {
		return ""
	}
	return v
}

func (rancherChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c RancherConfig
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
	get := func(full string, limit int64) (int, string, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, full, nil)
		if err != nil {
			return 0, "", nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", "Bearer "+c.Token)
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, resp.Header.Get("Content-Type"), body, nil
	}
	start := time.Now()
	var ping int64
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	var all []rancherCluster
	next := c.URL + "/v3/clusters?limit=1000"
	for page := 0; next != "" && page < 20; page++ {
		code, ctype, body, err := get(next, 32<<20)
		if page == 0 {
			ping = time.Since(start).Milliseconds()
		}
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = ping
			return r
		}
		switch {
		case code == http.StatusUnauthorized:
			return fail("Rancher kimliği reddetti (HTTP 401): API anahtarını token-xxxxx:gizli biçiminde, kapsamsız (no scope) açın; süresi dolmuş da olabilir")
		case code == http.StatusForbidden:
			return fail("Rancher erişimi reddetti (HTTP 403): anahtarın sahibine kümeleri görme izni verin")
		case code == http.StatusNotFound:
			return fail("Rancher API ucu bulunamadı (HTTP 404): adresi denetleyin")
		case code >= 300 && code < 400:
			return fail(fmt.Sprintf("Rancher yönlendirdi (HTTP %d): adresi https:// ile yazın", code))
		case code == http.StatusBadRequest && bytes.Contains(body, []byte("HTTP request to an HTTPS server")):
			return fail("Rancher bu portta TLS bekliyor: adresi https:// ile girin")
		case code != http.StatusOK:
			return fail(fmt.Sprintf("Rancher yanıtı HTTP %d", code))
		}
		var resp struct {
			Type       string           `json:"type"`
			Data       []rancherCluster `json:"data"`
			Pagination struct {
				Next string `json:"next"`
			} `json:"pagination"`
		}
		if !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, &resp) != nil || resp.Type != "collection" {
			return fail("Rancher yanıtı okunamadı: adres Rancher API'si değil olabilir")
		}
		all = append(all, resp.Data...)
		next = rancherNext(c.URL, resp.Pagination.Next)
	}
	up, msg := rancherVerdict(c, all)
	if !up {
		return fail(msg)
	}
	if vc, _, vb, err := get(c.URL+"/v3/settings/server-version", 64<<10); err == nil && vc == http.StatusOK {
		if v := rancherVersion(vb); v != "" {
			msg += "; " + fmt.Sprintf("Rancher sürümü %s", v)
		}
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
