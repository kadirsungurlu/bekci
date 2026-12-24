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

// Apache NiFi izleyicisi. NiFi REST API'de (2.x varsayılan https 8443):
// GET /nifi-api/flow/cluster/summary: kümelenmiş düğümde connectedToCluster
// false ise down, bağlı olmayan düğüm (toplam - bağlı) > max_disconnected ise
// down. GET /nifi-api/flow/status: geçersiz bileşen > max_invalid down,
// durmuş bileşen > max_stopped (0 = kapalı), kuyruktaki FlowFile >
// max_queued (0 = kapalı) down. Kimlik: sabit Bearer belirteç ya da
// kullanıcı adı/parola ile her denetimde POST /nifi-api/access/token.

type NiFiConfig struct {
	URL             string `json:"url"` // ör. https://10.0.0.5:8443
	Token           string `json:"token,omitempty"`
	Username        string `json:"username,omitempty"`
	Password        string `json:"password,omitempty"`
	MaxDisconnected int    `json:"max_disconnected,omitempty"`
	MaxInvalid      int    `json:"max_invalid,omitempty"`
	MaxStopped      int    `json:"max_stopped,omitempty"`
	MaxQueued       int64  `json:"max_queued,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type nifiChecker struct{}

func init() { Register("nifi", nifiChecker{}) }

func (nifiChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c NiFiConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Tarayıcıdan kopyalanan pano adresi (/nifi/#/process-groups/..., /nifi-api/...) köke iner.
	c.URL = panoKoku(c.URL, "nifi", "nifi-api", "nifi-docs")
	c.URL = strings.TrimSuffix(c.URL, "/nifi")
	c.URL = strings.TrimSuffix(c.URL, "/nifi-api")
	if c.URL == "" {
		return nil, invalid("NiFi adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("NiFi adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("NiFi adresinde sorgu ya da kimlik olmamalı")
	}
	if c.MaxDisconnected < 0 || c.MaxDisconnected > 10000 || c.MaxInvalid < 0 || c.MaxInvalid > 1000000 ||
		c.MaxStopped < 0 || c.MaxStopped > 1000000 || c.MaxQueued < 0 || c.MaxQueued > 1e12 {
		return nil, invalid("NiFi sınırları geçersiz")
	}
	c.Token = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.Token), "Bearer "))
	if len(c.Token) > 8192 || strings.ContainsAny(c.Token, " \r\n") {
		return nil, invalid("NiFi belirteci geçersiz")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, "\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	if c.Token != "" && c.Username != "" {
		return nil, invalid("NiFi için belirteç ya da kullanıcı adı/parola girin, ikisi birden değil")
	}
	return encode(c), nil
}

func (nifiChecker) Target(raw json.RawMessage) string {
	var c NiFiConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type nifiCluster struct {
	ClusterSummary *struct {
		Connected          int  `json:"connectedNodeCount"`
		Total              int  `json:"totalNodeCount"`
		Clustered          bool `json:"clustered"`
		ConnectedToCluster bool `json:"connectedToCluster"`
	} `json:"clusterSummary"`
}

type nifiStatus struct {
	ControllerStatus *struct {
		Threads  int   `json:"activeThreadCount"`
		Queued   int64 `json:"flowFilesQueued"`
		Running  int   `json:"runningCount"`
		Stopped  int   `json:"stoppedCount"`
		Invalid  int   `json:"invalidCount"`
		Disabled int   `json:"disabledCount"`
	} `json:"controllerStatus"`
}

// nifiVerdict küme özetini ve akış durumunu değerlendirir (saf).
func nifiVerdict(c NiFiConfig, cl nifiCluster, st nifiStatus) (bool, string) {
	cs, s := cl.ClusterSummary, st.ControllerStatus
	var bad []string
	if cs.Clustered {
		if !cs.ConnectedToCluster {
			bad = append(bad, "bu düğüm kümeye bağlı değil")
		}
		if d := cs.Total - cs.Connected; d > c.MaxDisconnected {
			bad = append(bad, fmt.Sprintf("bağlı olmayan düğüm %d (en çok %d)", d, c.MaxDisconnected))
		}
	}
	if s.Invalid > c.MaxInvalid {
		bad = append(bad, fmt.Sprintf("geçersiz bileşen %d (en çok %d)", s.Invalid, c.MaxInvalid))
	}
	if c.MaxStopped > 0 && s.Stopped > c.MaxStopped {
		bad = append(bad, fmt.Sprintf("durmuş bileşen %d (en çok %d)", s.Stopped, c.MaxStopped))
	}
	if c.MaxQueued > 0 && s.Queued > c.MaxQueued {
		bad = append(bad, fmt.Sprintf("kuyruktaki FlowFile %d (en çok %d)", s.Queued, c.MaxQueued))
	}
	if len(bad) > 0 {
		return false, "NiFi: " + strings.Join(bad, "; ")
	}
	if cs.Clustered {
		return true, fmt.Sprintf("NiFi: bağlı düğüm %d/%d, çalışan %d, durmuş %d, geçersiz %d, kuyrukta %d FlowFile", cs.Connected, cs.Total, s.Running, s.Stopped, s.Invalid, s.Queued)
	}
	return true, fmt.Sprintf("NiFi: çalışan %d, durmuş %d, geçersiz %d, kuyrukta %d FlowFile", s.Running, s.Stopped, s.Invalid, s.Queued)
}

func (nifiChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c NiFiConfig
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
	token := c.Token
	do := func(req *http.Request) ([]byte, *Result) {
		resp, err := client.Do(req)
		if err != nil {
			msg := describeErr(ctx, err)
			if strings.Contains(err.Error(), "malformed HTTP response") {
				msg = "Yanıt HTTP değil: NiFi 2.x yalnız TLS ile dinler, adresi https:// ile girin"
			}
			r := fail(msg)
			return nil, &r
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			r := fail(describeErr(ctx, err))
			return nil, &r
		}
		switch code := resp.StatusCode; {
		case code == http.StatusBadRequest && strings.HasSuffix(req.URL.Path, "/access/token"):
			r := fail("NiFi kullanıcı adı ya da parolası yanlış (HTTP 400)")
			return nil, &r
		case code == http.StatusNotFound:
			r := fail("Yanıt NiFi gibi görünmüyor (HTTP 404): adres NiFi kök adresi olmalı (ör. https://sunucu:8443)")
			return nil, &r
		case code == http.StatusUnauthorized:
			r := fail("NiFi kimlik doğrulaması başarısız (HTTP 401): belirteç süresi dolmuş ya da kullanıcı adı/parola yanlış olabilir")
			return nil, &r
		case code == http.StatusForbidden:
			r := fail("NiFi erişimi reddetti (HTTP 403): kullanıcıya 'view the user interface' ve 'access the controller' (okuma) izni verin")
			return nil, &r
		case code == http.StatusConflict:
			r := fail("NiFi isteği kabul etmedi (HTTP 409): düğüm kümeye bağlanıyor ya da bağlantısı kesilmiş olabilir")
			return nil, &r
		case code >= 300 && code < 400:
			r := fail(fmt.Sprintf("NiFi yönlendirdi (HTTP %d): adresi https:// ile ve doğru portla girin", code))
			return nil, &r
		case code < 200 || code > 299:
			r := fail(fmt.Sprintf("NiFi yanıtı HTTP %d", code))
			return nil, &r
		}
		return body, nil
	}
	if c.Username != "" {
		form := url.Values{"username": {c.Username}, "password": {c.Password}}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/nifi-api/access/token", strings.NewReader(form.Encode()))
		if err != nil {
			return down(err.Error())
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		body, r := do(req)
		if r != nil {
			return *r
		}
		token = strings.TrimSpace(string(body))
		if token == "" || strings.ContainsAny(token, " \r\n{<") {
			return fail("NiFi belirteç yanıtı okunamadı")
		}
	}
	get := func(path string, out any) *Result {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return &r
		}
		req.Header.Set("Accept", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		body, r := do(req)
		if r != nil {
			return r
		}
		if json.Unmarshal(body, out) != nil {
			r := fail("NiFi yanıtı okunamadı")
			return &r
		}
		return nil
	}
	var cl nifiCluster
	if r := get("/nifi-api/flow/cluster/summary", &cl); r != nil {
		return *r
	}
	if cl.ClusterSummary == nil {
		return fail("NiFi yanıtı okunamadı")
	}
	var st nifiStatus
	if r := get("/nifi-api/flow/status", &st); r != nil {
		return *r
	}
	if st.ControllerStatus == nil {
		return fail("NiFi yanıtı okunamadı")
	}
	up, msg := nifiVerdict(c, cl, st)
	return Result{Up: up, PingMs: time.Since(start).Milliseconds(), Message: msg}
}
