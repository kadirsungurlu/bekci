package check

import (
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

// GoCD boru hattı sonucu izleyicisi. GET /go/api/pipelines/<ad>/history
// (Accept application/vnd.go.cd.v1+json) ile son çalışmalar okunur (yeni
// önce). Bir çalışmanın sonucu çalışan (scheduled) aşamalarından çıkar:
// başarısız (Failed) aşama varsa çalışmıyor; aşamalardan biri sürüyorsa
// (Building/Unknown) çalışma geçilir; iptal (Cancelled) cancelled_down
// kapalıyken geçilir. Elle onay bekleyen, hiç çalışmamış aşamalar sayılmaz.
// max_age_h > 0 ise son çalışma o kadar saatten eskiyse bayat. Kimlik:
// kullanıcı adı + parola (Basic) ya da yalnız erişim belirteci (Bearer);
// misafir erişimi açıksa boş. Yalnız okunur; yönlendirme izlenmez.

type GoCDPipelineConfig struct {
	URL           string `json:"url"`
	Pipeline      string `json:"pipeline"`
	Username      string `json:"username,omitempty"`
	Token         string `json:"token,omitempty"`
	MaxAgeH       int    `json:"max_age_h"`
	CancelledDown bool   `json:"cancelled_down"`
	IgnoreTLS     bool   `json:"ignore_tls"`
}

type gocdPipelineChecker struct{}

func init() { Register("gocd_pipeline", gocdPipelineChecker{}) }

var gocdNameRe = regexp.MustCompile(`^[A-Za-z0-9_.\-]{1,255}$`)

func (gocdPipelineChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c GoCDPipelineConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Pano adresi (/go/pipelines#!/..., /go/tab/...?a=1) /go bölümünün önünde kesilir (SAĞLAM-40).
	c.URL = strings.TrimRight(panoKoku(c.URL, "go"), "/")
	if c.URL == "" {
		return nil, invalid("GoCD adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("GoCD adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("GoCD adresinde sorgu ya da kimlik olmamalı")
	}
	// Tarayıcıdan yapıştırılan .../go/tab/pipeline/history/<ad> gibi
	// adresler sunucu köküne indirilir; /go eki istekte eklenir.
	p := u.Path
	if i := strings.Index(p+"/", "/go/"); i >= 0 {
		p = p[:i]
	}
	u.Path = strings.TrimRight(p, "/")
	c.URL = u.String()
	c.Pipeline = strings.TrimSpace(c.Pipeline)
	if c.Pipeline == "" {
		return nil, invalid("GoCD boru hattı adı gerekli")
	}
	if !gocdNameRe.MatchString(c.Pipeline) {
		return nil, invalid("GoCD boru hattı adı yalnız harf, rakam, nokta, tire ve alt çizgi içerebilir")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 1000 || strings.ContainsAny(c.Token, "\r\n") || (c.Username == "" && strings.ContainsAny(c.Token, " \t")) {
		return nil, invalid("GoCD parolası ya da erişim belirteci geçersiz")
	}
	if c.Username != "" && c.Token == "" {
		return nil, invalid("Kullanıcı adı girildiyse parola da gerekli")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (gocdPipelineChecker) Target(raw json.RawMessage) string {
	var c GoCDPipelineConfig
	json.Unmarshal(raw, &c)
	return c.URL + "/go/pipelines/" + c.Pipeline
}

type gocdRun struct {
	Counter       int64  `json:"counter"`
	Label         string `json:"label"`
	ScheduledDate int64  `json:"scheduled_date"`
	Stages        []struct {
		Name      string `json:"name"`
		Result    string `json:"result"` // Passed, Failed, Cancelled, Unknown
		Status    string `json:"status"` // Passed, Failed, Building, Cancelled
		Scheduled bool   `json:"scheduled"`
		Jobs      []struct {
			ScheduledDate int64 `json:"scheduled_date"`
		} `json:"jobs"`
	} `json:"stages"`
}

// gocdPipelineVerdict çalışmaları değerlendirir (saf; yeni önce).
func gocdPipelineVerdict(runs []gocdRun, c GoCDPipelineConfig, now time.Time) (bool, string) {
	for _, r := range runs {
		var failed, cancelled string
		running, any := false, false
		last := r.ScheduledDate
		for _, s := range r.Stages {
			if !s.Scheduled {
				continue
			}
			any = true
			for _, j := range s.Jobs {
				if j.ScheduledDate > last {
					last = j.ScheduledDate
				}
			}
			res := strings.ToLower(s.Result)
			if res == "" || res == "unknown" {
				res = strings.ToLower(s.Status)
			}
			switch res {
			case "passed":
			case "failed":
				if failed == "" {
					failed = s.Name
				}
			case "cancelled":
				if cancelled == "" {
					cancelled = s.Name
				}
			default: // building, unknown
				running = true
			}
		}
		if !any || (failed == "" && running) {
			continue
		}
		if failed == "" && cancelled != "" && !c.CancelledDown {
			continue
		}
		var age time.Duration
		if last > 0 {
			if age = now.Sub(time.UnixMilli(last)); age < 0 {
				age = 0
			}
		}
		if failed != "" {
			return false, fmt.Sprintf("GoCD: %s #%d başarısız (%s aşaması), %s önce", c.Pipeline, r.Counter, failed, ghAgo(age))
		}
		if cancelled != "" {
			return false, fmt.Sprintf("GoCD: %s #%d iptal edildi (%s aşaması), %s önce", c.Pipeline, r.Counter, cancelled, ghAgo(age))
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("GoCD: %s #%d son çalışma %s önce, en fazla %d sa olmalı", c.Pipeline, r.Counter, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("GoCD: %s #%d başarılı, %s önce", c.Pipeline, r.Counter, ghAgo(age))
	}
	return false, fmt.Sprintf("GoCD: %s için biten çalışma yok", c.Pipeline)
}

func (gocdPipelineChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c GoCDPipelineConfig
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
	res := func(up bool, m string) Result {
		return Result{Up: up, PingMs: time.Since(start).Milliseconds(), Message: m}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/go/api/pipelines/"+url.PathEscape(c.Pipeline)+"/history?page_size=20", nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/vnd.go.cd.v1+json")
	switch {
	case c.Username != "":
		req.SetBasicAuth(c.Username, c.Token)
	case c.Token != "":
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		if c.Token == "" {
			return res(false, fmt.Sprintf("GoCD yetki reddi (HTTP %d): kullanıcı adı ve parola ya da erişim belirteci girin", resp.StatusCode))
		}
		return res(false, fmt.Sprintf("GoCD yetki reddi (HTTP %d): kimlik bilgisini ve boru hattını görme iznini denetleyin", resp.StatusCode))
	case resp.StatusCode == http.StatusNotFound:
		// GoCD 404 yanıtı application/vnd.go.cd türündedir; başka tür (HTML, düz JSON)
		// adresin GoCD olmadığını gösterir (SAĞLAM-40).
		if !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "vnd.go.cd") {
			return res(false, "Yanıt GoCD gibi görünmüyor (HTTP 404): GoCD kök adresini girin (varsayılan 8153)")
		}
		return res(false, fmt.Sprintf("GoCD: %s boru hattı bulunamadı", c.Pipeline))
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("GoCD yönlendirme döndürdü (HTTP %d): adresi ve kimlik bilgisini denetleyin", resp.StatusCode))
	}
	var page struct {
		Pipelines *[]gocdRun `json:"pipelines"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &page) != nil || page.Pipelines == nil {
		return res(false, fmt.Sprintf("Yanıt GoCD API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	up, msg := gocdPipelineVerdict(*page.Pipelines, c, time.Now())
	return res(up, msg)
}
