package check

import (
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

// SeaweedFS izleyicisi: master HTTP adresi (varsayılan 9333). Okunanlar:
// /cluster/status (Leader boşsa lider seçilmemiş: down; IsLeader yalnız
// iletide) ve /dir/status (Topology.Free boş birim yuvası, veri düğümü
// sayısı). Yuva biterse yeni birim açılamaz, yazmalar durur. Master'ın
// okuma uçlarında kimlik yoktur; önünde Basic kimlik isteyen vekil varsa
// kullanıcı adı ve parola girilir.

type SeaweedConfig struct {
	URL       string `json:"url"` // ör. http://10.0.0.5:9333
	MinFree   int    `json:"min_free,omitempty"`
	MinNodes  int    `json:"min_nodes,omitempty"`
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type seaweedChecker struct{}

func init() { Register("seaweedfs", seaweedChecker{}) }

func (seaweedChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c SeaweedConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoAdresi(c.URL, "/ui/index.html", "/ui", "/cluster/status", "/dir/status")
	if c.URL == "" {
		return nil, invalid("SeaweedFS master adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("SeaweedFS master adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("SeaweedFS master adresinde sorgu ya da kimlik olmamalı")
	}
	if c.MinFree < 0 || c.MinFree > 1000000 {
		return nil, invalid("Boş birim yuvası sınırı 0-1000000 arasında olmalı")
	}
	if c.MinNodes < 0 || c.MinNodes > 10000 {
		return nil, invalid("Birim sunucusu sınırı 0-10000 arasında olmalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	return encode(c), nil
}

func (seaweedChecker) Target(raw json.RawMessage) string {
	var c SeaweedConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type seaweedCluster struct {
	IsLeader bool     `json:"IsLeader"`
	Leader   string   `json:"Leader"`
	Peers    []string `json:"Peers"`
}

type seaweedDir struct {
	Topology *struct {
		Max         int `json:"Max"`
		Free        int `json:"Free"`
		DataCenters []struct {
			Racks []struct {
				DataNodes []struct {
					URL string `json:"Url"`
				} `json:"DataNodes"`
			} `json:"Racks"`
		} `json:"DataCenters"`
	} `json:"Topology"`
}

func (seaweedChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c SeaweedConfig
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
	get := func(path string, out any) *Result {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return &r
		}
		req.Header.Set("Accept", "application/json")
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = time.Since(start).Milliseconds()
			return &r
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		ping := time.Since(start).Milliseconds()
		if err != nil {
			return &Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("SeaweedFS yetki reddi (HTTP %d): vekilin kullanıcı adı ve parolasını denetleyin", resp.StatusCode)}
		}
		if resp.StatusCode != http.StatusOK || json.Unmarshal(body, out) != nil {
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt SeaweedFS master gibi görünmüyor (HTTP %d): adres master portu (9333) olmalı, birim sunucusu ya da filer değil", resp.StatusCode)}
		}
		return nil
	}
	var cl seaweedCluster
	if r := get("/cluster/status", &cl); r != nil {
		return *r
	}
	var d seaweedDir
	if r := get("/dir/status", &d); r != nil {
		return *r
	}
	if d.Topology == nil {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "Yanıt SeaweedFS master gibi görünmüyor (HTTP 200): adres master portu (9333) olmalı, birim sunucusu ya da filer değil"}
	}
	return seaweedVerdict(c, cl, d, time.Since(start).Milliseconds())
}

// seaweedLeader "host:port.grpcport" biçimindeki lider adresinden gRPC
// portunu atar.
func seaweedLeader(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndexByte(s, '.'); i > strings.LastIndexByte(s, ':') && strings.LastIndexByte(s, ':') > 0 {
		if strings.Trim(s[i+1:], "0123456789") == "" && i+1 < len(s) {
			return s[:i]
		}
	}
	return s
}

// seaweedVerdict lider, yuva ve düğüm durumunu değerlendirir (saf).
func seaweedVerdict(c SeaweedConfig, cl seaweedCluster, d seaweedDir, ping int64) Result {
	nodes := 0
	for _, dc := range d.Topology.DataCenters {
		for _, r := range dc.Racks {
			nodes += len(r.DataNodes)
		}
	}
	free, max := d.Topology.Free, d.Topology.Max
	leader := seaweedLeader(cl.Leader)
	var bad []string
	if leader == "" {
		bad = append(bad, "lider seçilmemiş")
	}
	if nodes == 0 {
		bad = append(bad, "bağlı birim sunucusu yok")
	} else if c.MinNodes > 0 && nodes < c.MinNodes {
		bad = append(bad, fmt.Sprintf("%d birim sunucusu (en az %d)", nodes, c.MinNodes))
	}
	if c.MinFree > 0 && free < c.MinFree {
		bad = append(bad, fmt.Sprintf("%d boş birim yuvası (en az %d, toplam %d)", free, c.MinFree, max))
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "SeaweedFS sağlıksız: " + strings.Join(bad, ", ")}
	}
	msg := fmt.Sprintf("SeaweedFS sağlıklı: lider %s, %d birim sunucusu, %d/%d boş birim yuvası", leader, nodes, free, max)
	if !cl.IsLeader {
		msg += ", bu düğüm izleyici (follower)"
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
