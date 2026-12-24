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

// Couchbase izleyicisi: GET /pools/default (Basic kimlik zorunlu; küme okuma
// izni olan herhangi bir rol, ör. Read-Only Admin yeter). Her düğümün status
// (healthy/unhealthy/warmup) ve clusterMembership (active/inactiveAdded/
// inactiveFailed) alanı okunur. healthy olmayan ya da yük devri yapılmış
// (inactiveFailed) düğüm sağlıksızdır; sayıları max_unhealthy sınırını
// aşarsa çalışmıyor sayılır. Eklenip yeniden dengelenmemiş düğüm
// (inactiveAdded) iletide yazılır; fail_unbalanced açıksa küme dengeli
// değilken (balanced false, yeniden dengeleme sürmüyorsa) çalışmıyor sayılır.

type CouchbaseConfig struct {
	URL            string `json:"url"` // ör. http://cb.example.com:8091
	Username       string `json:"username"`
	Password       string `json:"password,omitempty"`
	MaxUnhealthy   int    `json:"max_unhealthy"`
	FailUnbalanced bool   `json:"fail_unbalanced,omitempty"`
	IgnoreTLS      bool   `json:"ignore_tls"`
}

type couchbaseChecker struct{}

func init() { Register("couchbase", couchbaseChecker{}) }

func (couchbaseChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CouchbaseConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Tarayıcıdan kopyalanan pano adresi (/ui/index.html#/overview) köke iner.
	c.URL = panoKoku(c.URL, "ui", "pools")
	if c.URL == "" {
		return nil, invalid("Couchbase adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Couchbase adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
		return nil, invalid("Couchbase adresi yalnız şema, ad ve bağlantı noktası olmalı")
	}
	c.URL = u.Scheme + "://" + u.Host
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" {
		return nil, invalid("Couchbase kullanıcı adı gerekli")
	}
	if strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	if c.MaxUnhealthy < 0 || c.MaxUnhealthy > 1000 {
		return nil, invalid("Sağlıksız düğüm sınırı 0-1000 arasında olmalı")
	}
	return encode(c), nil
}

func (couchbaseChecker) Target(raw json.RawMessage) string {
	var c CouchbaseConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type couchbaseNode struct {
	Hostname          string `json:"hostname"`
	Status            string `json:"status"`
	ClusterMembership string `json:"clusterMembership"`
}

type couchbasePool struct {
	Nodes           []couchbaseNode `json:"nodes"`
	Balanced        *bool           `json:"balanced"`
	RebalanceStatus string          `json:"rebalanceStatus"`
}

func (couchbaseChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CouchbaseConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/pools/default", nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	req.SetBasicAuth(c.Username, c.Password)
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return Result{Up: false, PingMs: ping, Message: "Couchbase kimliği reddetti (HTTP 401): kullanıcı adı ve parolayı denetleyin"}
	case http.StatusForbidden:
		return Result{Up: false, PingMs: ping, Message: "Couchbase kullanıcısının küme okuma izni yok (HTTP 403): ör. Read-Only Admin rolü verin"}
	case http.StatusNotFound:
		return Result{Up: false, PingMs: ping, Message: "Couchbase düğümü bir kümeye katılmamış (HTTP 404, /pools/default yok)"}
	}
	var p couchbasePool
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &p) != nil || p.Nodes == nil {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Couchbase /pools/default ucu gibi görünmüyor (HTTP %d)", resp.StatusCode)}
	}
	return couchbaseVerdict(c, p, ping)
}

func couchbaseNames(list []string) string {
	sort.Strings(list)
	if len(list) > 5 {
		return strings.Join(list[:5], ", ") + fmt.Sprintf(" (+%d)", len(list)-5)
	}
	return strings.Join(list, ", ")
}

// couchbaseVerdict düğüm listesini sınırla karşılaştırır (saf).
func couchbaseVerdict(c CouchbaseConfig, p couchbasePool, ping int64) Result {
	total := len(p.Nodes)
	if total == 0 {
		return Result{Up: false, PingMs: ping, Message: "Couchbase kümesinde düğüm yok"}
	}
	var bad, added []string
	for _, n := range p.Nodes {
		name := n.Hostname
		if name == "" {
			name = "?"
		}
		switch {
		case n.ClusterMembership == "inactiveFailed":
			bad = append(bad, name+" (failed over)")
		case n.Status != "healthy":
			st := n.Status
			if st == "" {
				st = "?"
			}
			bad = append(bad, name+" ("+st+")")
		case n.ClusterMembership == "inactiveAdded":
			added = append(added, name)
		}
	}
	extra := ""
	if len(added) > 0 {
		extra += fmt.Sprintf("; yeniden dengeleme bekleyen düğüm: %s", couchbaseNames(added))
	}
	rebalancing := p.RebalanceStatus == "running"
	if rebalancing {
		extra += "; yeniden dengeleme sürüyor"
	}
	// Couchbase 8.0'da yük devriyle çıkarılan erişilemeyen düğüm listeden tamamen
	// düşer; geride yalnız balanced=false kalır. Sessiz yeşil olmasın diye yazılır.
	unbalanced := !rebalancing && p.Balanced != nil && !*p.Balanced
	if unbalanced && len(added) == 0 && !c.FailUnbalanced {
		extra += "; küme dengeli değil (düğüm çıkmış ya da yük devri yapılmış olabilir, yeniden dengeleme gerekli)"
	}
	if len(bad) > c.MaxUnhealthy {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Couchbase: %d/%d düğüm sağlıksız (sınır %d): %s%s", len(bad), total, c.MaxUnhealthy, couchbaseNames(bad), extra)}
	}
	if c.FailUnbalanced && unbalanced {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Couchbase kümesi dengeli değil (yeniden dengeleme gerekli); %d düğüm%s", total, extra)}
	}
	if len(bad) > 0 {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Couchbase çalışıyor; %d/%d düğüm sağlıksız, sınır içinde: %s%s", len(bad), total, couchbaseNames(bad), extra)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Couchbase çalışıyor; %d/%d düğüm sağlıklı%s", total, total, extra)}
}
