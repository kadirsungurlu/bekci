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

// Zammad izleyicisi. GET /api/v1/monitoring/health_check?token=<izleme
// belirteci> (Yönetim > Sistem > İzleme): healthy false ise down, issues
// (yoksa message) iletide. Belirteç sorguda gittiği için hata iletilerinde
// adres gösterilmez. ignore_issues: virgüllü metin parçaları; tüm sorunlar
// bunlardan birini içeriyorsa çalışıyor sayılır (ör. bilinen kanal uyarısı).

type ZammadConfig struct {
	URL          string `json:"url"` // ör. https://destek.example.com
	Token        string `json:"token"`
	IgnoreIssues string `json:"ignore_issues,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type zammadChecker struct{}

func init() { Register("zammad", zammadChecker{}) }

func (zammadChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ZammadConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Token = strings.TrimSpace(c.Token)
	// Zammad'ın İzleme sayfası sağlık ucunu belirteciyle birlikte verir; olduğu
	// gibi yapıştırılırsa kök adrese iner, belirteç adresten alınır.
	if u, err := url.Parse(strings.TrimSpace(c.URL)); err == nil && c.Token == "" {
		c.Token = strings.TrimSpace(u.Query().Get("token"))
	}
	c.URL = panoKoku(c.URL, "api", "desktop", "mobile")
	if c.URL == "" {
		return nil, invalid("Zammad adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Zammad adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if c.Token == "" {
		return nil, invalid("Zammad izleme belirteci gerekli")
	}
	if len(c.Token) > 200 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Zammad izleme belirteci geçersiz")
	}
	var parts []string
	for _, p := range strings.Split(c.IgnoreIssues, ",") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) > 20 {
		return nil, invalid("En çok 20 yok sayılan sorun verilebilir")
	}
	c.IgnoreIssues = strings.Join(parts, ", ")
	return encode(c), nil
}

func (zammadChecker) Target(raw json.RawMessage) string {
	var c ZammadConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type zammadHealth struct {
	Healthy *bool    `json:"healthy"`
	Message string   `json:"message"`
	Issues  []string `json:"issues"`
}

// zammadVerdict sağlık yanıtından sonucu üretir (saf).
func zammadVerdict(c ZammadConfig, h zammadHealth, ping int64) Result {
	issues := h.Issues
	if len(issues) == 0 && !*h.Healthy && h.Message != "" && h.Message != "success" {
		issues = strings.Split(h.Message, ";")
	}
	var ignore []string
	for _, p := range strings.Split(c.IgnoreIssues, ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			ignore = append(ignore, p)
		}
	}
	var bad, skipped []string
	for _, is := range issues {
		is = strings.TrimSpace(is)
		if is == "" {
			continue
		}
		ign := false
		for _, p := range ignore {
			if strings.Contains(strings.ToLower(is), p) {
				ign = true
				break
			}
		}
		if ign {
			skipped = append(skipped, is)
		} else {
			bad = append(bad, is)
		}
	}
	if len(bad) > 0 {
		msg := fmt.Sprintf("Zammad sağlıksız (%d sorun): ", len(bad))
		if len(bad) > 3 {
			bad = append(bad[:3], "…")
		}
		return Result{Up: false, PingMs: ping, Message: msg + truncate(strings.Join(bad, "; "), 400)}
	}
	if !*h.Healthy && len(skipped) == 0 {
		return Result{Up: false, PingMs: ping, Message: "Zammad sağlıksız bildirdi"}
	}
	if len(skipped) > 0 {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Zammad çalışıyor (%d sorun yok sayıldı)", len(skipped))}
	}
	return Result{Up: true, PingMs: ping, Message: "Zammad sağlıklı"}
}

func (zammadChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ZammadConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/v1/monitoring/health_check?token="+url.QueryEscape(c.Token), nil)
	if err != nil {
		return down("Zammad isteği oluşturulamadı")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		// url.Error adresi (belirteçle) içerir; iletiye yalnız iç hata girer.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return Result{Up: false, PingMs: ping, Message: "Zammad yanıtı okunamadı"}
	}
	switch code := resp.StatusCode; {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Zammad izleme belirteci reddedildi (HTTP %d)", code)}
	case code == http.StatusNotFound:
		return Result{Up: false, PingMs: ping, Message: "Zammad sağlık ucu bulunamadı (HTTP 404): adres Zammad kök adresi olmalı"}
	case code >= 300 && code < 400 && strings.HasPrefix(c.URL, "http://") && strings.HasPrefix(resp.Header.Get("Location"), "https://"):
		return Result{Up: false, PingMs: ping, Message: "Zammad TLS bekliyor: adresi https:// ile yazın"}
	case code >= 300 && code < 400:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Zammad yönlendirdi (HTTP %d): adresi denetleyin", code)}
	case code != http.StatusOK:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Zammad yanıtı HTTP %d", code)}
	}
	if htmlPage(body) {
		return Result{Up: false, PingMs: ping, Message: htmlPageMsg("Zammad")}
	}
	var h zammadHealth
	if err := json.Unmarshal(body, &h); err != nil || h.Healthy == nil {
		return Result{Up: false, PingMs: ping, Message: "Zammad yanıtı okunamadı"}
	}
	return zammadVerdict(c, h, ping)
}
