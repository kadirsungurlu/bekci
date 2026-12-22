package check

import (
	"context"
	"crypto/sha256"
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

// Google Cloud Run hizmet hazır durumu izleyicisi.
// Erişim belirteci gcpAccessToken (cloudbuild.go) ile hizmet hesabı JSON
// anahtarından alınır; GET run.googleapis.com/v2/projects/{p}/locations/{l}/
// services/{s} okunur. terminalCondition (Ready) CONDITION_SUCCEEDED ise
// çalışıyor; CONDITION_FAILED ya da bilinmeyen durum çalışmıyor (koşul iletisi
// iletide); hizmet güncellenirken (reconciling ya da CONDITION_PENDING/
// RECONCILING) beklenmez, çalışıyor sayılır. latestCreatedRevision hazır
// değilse (trafik eski sürümde) bilgi olarak yazılır; revision_down açıksa
// çalışmıyor sayılır. Yalnız okunur (Cloud Run Görüntüleyici rolü yeter);
// yönlendirme izlenmez.

var (
	gcrServiceRe  = regexp.MustCompile(`^[a-z]([-a-z0-9]{0,47}[a-z0-9])?$`)
	gcrLocationRe = regexp.MustCompile(`^[a-z]+-[a-z]+[0-9]{1,2}$`)
)

type CloudRunConfig struct {
	Project      string `json:"project"`
	Location     string `json:"location"`
	Service      string `json:"service"`
	Credentials  string `json:"credentials"`
	RevisionDown bool   `json:"revision_down"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type cloudRunChecker struct{}

func init() { Register("gcp_cloudrun", cloudRunChecker{}) }

// gcrFromURL konsol adresinden (…/run/detail/{bölge}/{hizmet}/…?project=p)
// proje, konum ve hizmeti ayıklar.
func gcrFromURL(s string) (project, location, service string) {
	u, err := url.Parse(s)
	if err != nil {
		return
	}
	project = u.Query().Get("project")
	p := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i, seg := range p {
		if seg == "detail" && i > 0 && p[i-1] == "run" && i+2 < len(p) {
			location, service = p[i+1], p[i+2]
		}
	}
	return
}

func (cloudRunChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CloudRunConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Service = strings.TrimSpace(c.Service)
	if strings.Contains(c.Service, "://") {
		p, l, s := gcrFromURL(c.Service)
		c.Service = s
		if strings.TrimSpace(c.Project) == "" {
			c.Project = p
		}
		if strings.TrimSpace(c.Location) == "" {
			c.Location = l
		}
	}
	c.Credentials = strings.TrimSpace(c.Credentials)
	if c.Credentials == "" {
		return nil, invalid("Hizmet hesabı anahtarı gerekli")
	}
	sa, _, err := parseGCPKey(c.Credentials)
	if err != nil {
		return nil, err
	}
	c.Project = strings.TrimSpace(c.Project)
	if c.Project == "" {
		c.Project = sa.ProjectID
	}
	if !gcpProjectRe.MatchString(c.Project) {
		return nil, invalid("Google Cloud proje kimliği geçersiz")
	}
	c.Location = strings.ToLower(strings.TrimSpace(c.Location))
	if !gcrLocationRe.MatchString(c.Location) {
		return nil, invalid("Cloud Run bölgesi geçersiz (ör. europe-west1)")
	}
	if c.Service == "" {
		return nil, invalid("Cloud Run hizmet adı gerekli")
	}
	if !gcrServiceRe.MatchString(c.Service) {
		return nil, invalid("Cloud Run hizmet adı geçersiz (küçük harf, rakam ve tire, en çok 49 karakter)")
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("Cloud Run uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (cloudRunChecker) Target(raw json.RawMessage) string {
	var c CloudRunConfig
	json.Unmarshal(raw, &c)
	return c.Service + " (" + c.Location + ", " + c.Project + ")"
}

type gcrCondition struct {
	Type           string `json:"type"`
	State          string `json:"state"`
	Message        string `json:"message"`
	Reason         string `json:"reason"`
	RevisionReason string `json:"revisionReason"`
}

type gcrService struct {
	Name                  string        `json:"name"`
	Reconciling           bool          `json:"reconciling"`
	TerminalCondition     *gcrCondition `json:"terminalCondition"`
	LatestReadyRevision   string        `json:"latestReadyRevision"`
	LatestCreatedRevision string        `json:"latestCreatedRevision"`
}

// gcrRev tam sürüm adının son parçası (projects/…/revisions/<ad>).
func gcrRev(s string) string {
	if i := strings.LastIndex(s, "/"); i >= 0 {
		return s[i+1:]
	}
	return s
}

// cloudRunVerdict hizmet durumunu değerlendirir (saf).
func cloudRunVerdict(s gcrService, c CloudRunConfig) (bool, string) {
	ready, created := gcrRev(s.LatestReadyRevision), gcrRev(s.LatestCreatedRevision)
	tc := s.TerminalCondition
	st := ""
	if tc != nil {
		st = tc.State
	}
	if s.Reconciling || st == "CONDITION_PENDING" || st == "CONDITION_RECONCILING" {
		if ready != "" {
			return true, fmt.Sprintf("Cloud Run: %s güncelleniyor, trafik %s sürümünde", c.Service, ready)
		}
		return true, fmt.Sprintf("Cloud Run: %s güncelleniyor", c.Service)
	}
	switch st {
	case "CONDITION_SUCCEEDED":
		if created != "" && ready != "" && created != ready {
			if c.RevisionDown {
				return false, fmt.Sprintf("Cloud Run: %s son oluşturulan sürüm %s hazır değil, trafik %s sürümünde", c.Service, created, ready)
			}
			return true, fmt.Sprintf("Cloud Run: %s hazır, sürüm %s; son oluşturulan sürüm %s hazır değil", c.Service, ready, created)
		}
		if ready == "" {
			return true, fmt.Sprintf("Cloud Run: %s hazır", c.Service)
		}
		return true, fmt.Sprintf("Cloud Run: %s hazır, sürüm %s", c.Service, ready)
	case "CONDITION_FAILED":
		why := gcbLine(tc.Message)
		if why == "" {
			why = gcbLine(tc.Reason + " " + tc.RevisionReason)
		}
		if why != "" {
			return false, fmt.Sprintf("Cloud Run: %s hazır değil: %s", c.Service, why)
		}
		return false, fmt.Sprintf("Cloud Run: %s hazır değil", c.Service)
	}
	return false, fmt.Sprintf("Cloud Run: %s hazır durumu bilinmiyor", c.Service)
}

func (cloudRunChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CloudRunConfig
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
	tok, err := gcpAccessToken(ctx, client, c.Credentials)
	if err != nil {
		if e, ok := err.(errGCPToken); ok {
			return res(false, string(e))
		}
		return res(false, describeErr(ctx, err))
	}
	ep := c.APIURL
	if ep == "" {
		ep = "https://run.googleapis.com"
	}
	u := ep + "/v2/projects/" + url.PathEscape(c.Project) + "/locations/" + url.PathEscape(c.Location) + "/services/" + url.PathEscape(c.Service)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return res(false, fmt.Sprintf("Cloud Run yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error struct {
				Message string `json:"message"`
				Status  string `json:"status"`
			} `json:"error"`
		}
		json.Unmarshal(b, &e)
		switch {
		case resp.StatusCode == http.StatusUnauthorized:
			gcpTokenMu.Lock()
			delete(gcpTokenCache, sha256.Sum256([]byte(c.Credentials)))
			gcpTokenMu.Unlock()
			return res(false, "Google erişim belirteci reddedildi (HTTP 401): hizmet hesabı anahtarını denetleyin")
		case resp.StatusCode == http.StatusForbidden && (strings.Contains(string(b), "SERVICE_DISABLED") || strings.Contains(e.Error.Message, "has not been used")):
			return res(false, fmt.Sprintf("Cloud Run API %s projesinde etkin değil", c.Project))
		case resp.StatusCode == http.StatusForbidden:
			return res(false, "Google Cloud erişim reddi: hizmet hesabında run.services.get izni olmalı (Cloud Run Görüntüleyici rolü)")
		case resp.StatusCode == http.StatusNotFound && e.Error.Status != "":
			return res(false, fmt.Sprintf("Cloud Run: %s hizmeti bulunamadı (%s, %s)", c.Service, c.Location, c.Project))
		case resp.StatusCode == http.StatusBadRequest && e.Error.Message != "":
			return res(false, fmt.Sprintf("Cloud Run isteği reddedildi: %s", cpFirstLine(e.Error.Message)))
		case resp.StatusCode == http.StatusTooManyRequests:
			return res(false, "Google Cloud istek sınırı aşıldı (HTTP 429): denetim aralığını artırın")
		}
		return res(false, fmt.Sprintf("Yanıt Cloud Run API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var s gcrService
	if json.Unmarshal(b, &s) != nil || !strings.HasPrefix(strings.TrimSpace(string(b)), "{") || (s.Name == "" && s.TerminalCondition == nil) {
		return res(false, fmt.Sprintf("Yanıt Cloud Run API'si gibi görünmüyor (HTTP %d)", 200))
	}
	up, m := cloudRunVerdict(s, c)
	return res(up, m)
}
