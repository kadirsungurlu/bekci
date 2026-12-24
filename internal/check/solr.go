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

// Apache Solr izleyicisi: GET <kök>/admin/cores?action=STATUS&wt=json okunur.
// initFailures içinde çekirdek varsa (açılamayan çekirdek: bozuk dizin,
// eksik yapılandırma) çalışmıyor sayılır. Çekirdek süzgeci verilirse yalnız
// o çekirdekler sayılır ve yüklü olmayan süzgeç çekirdeği de çalışmıyor
// sayılır. İsteğe bağlı olarak her çekirdeğe <kök>/<çekirdek>/admin/ping
// gönderilir; status OK değilse çalışmıyor sayılır. Kimlik doğrulama
// eklentisi açıksa Basic kimlik (parola sır).

type SolrConfig struct {
	URL       string `json:"url"`             // ör. http://solr.example.com:8983 (kök /solr eklenir)
	Cores     string `json:"cores,omitempty"` // virgülle ayrılmış çekirdek adları
	Ping      bool   `json:"ping"`
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type solrChecker struct{}

func init() { Register("solr", solrChecker{}) }

func (solrChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c SolrConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Tarayıcıdan kopyalanan pano adresi (/solr/#/, /solr/#/cek1/query) kabul edilir.
	c.URL, _, _ = strings.Cut(strings.TrimSpace(c.URL), "#")
	c.URL = strings.TrimRight(c.URL, "/")
	if c.URL == "" {
		return nil, invalid("Solr adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Solr adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.User != nil {
		return nil, invalid("Solr adresinde sorgu ya da kimlik olmamalı")
	}
	if u.Path == "" {
		c.URL += "/solr"
	}
	cores := caddyList(c.Cores)
	if len(cores) > 50 {
		return nil, invalid("En çok 50 çekirdek adı girilebilir")
	}
	for _, n := range cores {
		if len(n) > 200 || strings.ContainsAny(n, "/\\?#% \t\r\n\"") {
			return nil, invalid("Çekirdek adı geçersiz")
		}
	}
	c.Cores = strings.Join(cores, ",")
	c.Username = strings.TrimSpace(c.Username)
	if strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	return encode(c), nil
}

func (solrChecker) Target(raw json.RawMessage) string {
	var c SolrConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type solrStatus struct {
	InitFailures map[string]any             `json:"initFailures"`
	Status       map[string]json.RawMessage `json:"status"`
}

func (solrChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c SolrConfig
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
	get := func(path string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return resp.StatusCode, body, err
	}
	start := time.Now()
	code, body, err := get("/admin/cores?action=STATUS&indexInfo=false&wt=json")
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if code == http.StatusForbidden {
		return Result{Up: false, PingMs: ping, Message: "Solr kullanıcısının çekirdek durumunu okuma yetkisi yok (HTTP 403): core-admin-read izni gerekli"}
	}
	if code == http.StatusUnauthorized {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Solr kimliği reddetti (HTTP %d): kullanıcı adı ve parolayı denetleyin", code)}
	}
	var st solrStatus
	if code != http.StatusOK || json.Unmarshal(body, &st) != nil || st.Status == nil {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Solr /admin/cores ucu gibi görünmüyor (HTTP %d)", code)}
	}
	r, names := solrVerdict(c, st, ping)
	if !r.Up || !c.Ping {
		return r
	}
	var bad []string
	for _, n := range names {
		code, body, err := get("/" + url.PathEscape(n) + "/admin/ping?wt=json")
		if err != nil {
			if ctx.Err() != nil {
				return down(describeErr(ctx, err))
			}
			bad = append(bad, n)
			continue
		}
		var p struct {
			Status string `json:"status"`
		}
		json.Unmarshal(body, &p)
		if code != http.StatusOK || !strings.EqualFold(p.Status, "OK") {
			bad = append(bad, n)
		}
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Solr: %d/%d çekirdek ping yanıtı vermedi: %s", len(bad), len(names), caddyNames(bad))}
	}
	r.Message = fmt.Sprintf("Solr: %d çekirdek yüklü, ping OK", len(names))
	return r
}

// solrVerdict çekirdek durumunu süzgeçle karşılaştırır (saf); denetlenecek
// çekirdek adlarını da döner.
func solrVerdict(c SolrConfig, st solrStatus, ping int64) (Result, []string) {
	filter := caddyList(c.Cores)
	want := map[string]bool{}
	for _, n := range filter {
		want[n] = true
	}
	var failed []string
	for n := range st.InitFailures {
		if len(want) == 0 || want[n] {
			failed = append(failed, n)
		}
	}
	if len(failed) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Solr çekirdeği açılamadı (initFailures): " + caddyNames(failed)}, nil
	}
	var names []string
	if len(want) > 0 {
		var missing []string
		for _, n := range filter {
			if _, ok := st.Status[n]; ok {
				names = append(names, n)
			} else {
				missing = append(missing, n)
			}
		}
		if len(missing) > 0 {
			return Result{Up: false, PingMs: ping, Message: "Solr çekirdeği yüklü değil: " + caddyNames(missing)}, nil
		}
	} else {
		for n := range st.Status {
			names = append(names, n)
		}
		sort.Strings(names)
	}
	if len(names) == 0 {
		return Result{Up: false, PingMs: ping, Message: "Solr'da yüklü çekirdek yok"}, nil
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Solr: %d çekirdek yüklü, açılamayan yok", len(names))}, names
}
