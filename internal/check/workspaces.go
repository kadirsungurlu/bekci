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

// Amazon WorkSpaces masaüstü durumu izleyicisi. Masaüstü
// WorkspacesService.DescribeWorkspaces (JSON 1.1 POST, AWS imza sürümü 4,
// hizmet workspaces) ile okunur. AVAILABLE başarılı; UNHEALTHY, ERROR,
// IMPAIRED, SUSPENDED, TERMINATING ve TERMINATED düşürür. STOPPED, çalışma kipi
// AUTO_STOP ise olağandır; değilse stopped_ok yoksa düşer. PENDING, STARTING,
// REBOOTING, REBUILDING, RESTORING, MAINTENANCE, ADMIN_MAINTENANCE, UPDATING ve
// STOPPING beklenir (transient_max_min). Hedef: ws-… kimliği, d-… dizin
// kimliği (dizindeki tüm masaüstleri, en çok 200), ARN ya da konsol adresi.
// Yalnız okunur (workspaces:DescribeWorkspaces).

var (
	wsIDRe  = regexp.MustCompile(`^ws-[0-9a-z]{8,63}$`)
	wsDirRe = regexp.MustCompile(`^d-[0-9a-f]{10}$`)
	wsARNRe = regexp.MustCompile(`^arn:aws[a-z-]*:workspaces:([a-z]{2}(?:-[a-z]+)+-[0-9]{1,2}):[0-9]{12}:(?:workspace/(ws-[0-9a-z]{8,63})|directory/(d-[0-9a-f]{10}))$`)
	wsURLRe = regexp.MustCompile(`[/=](ws-[0-9a-zA-Z]{8,63}|d-[0-9a-fA-F]{10})(?:[/?&#]|$)`)
)

const wsMaxPages = 8

type WorkSpacesConfig struct {
	Workspace       string `json:"workspace"`
	Region          string `json:"region"`
	AccessKey       string `json:"access_key"`
	SecretKey       string `json:"secret_key"`
	SessionToken    string `json:"session_token,omitempty"`
	StoppedOK       bool   `json:"stopped_ok,omitempty"`
	TransientMaxMin int    `json:"transient_max_min,omitempty"`
	APIURL          string `json:"api_url,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type workspacesChecker struct{}

func init() { Register("aws_workspaces", workspacesChecker{}) }

// wsRef masaüstü ya da dizin kimliğini ve (varsa) bölgeyi döndürür.
func wsRef(s string) (id, region string, ok bool) {
	switch {
	case strings.HasPrefix(s, "arn:"):
		m := wsARNRe.FindStringSubmatch(s)
		if m == nil {
			return "", "", false
		}
		return m[2] + m[3], m[1], true
	case strings.Contains(s, "://"):
		if !strings.Contains(s, ".console.aws.amazon.com/") && !strings.Contains(s, "://console.aws.amazon.com/") {
			return "", "", false
		}
		if d, err := url.QueryUnescape(s); err == nil {
			s = d
		}
		m := wsURLRe.FindStringSubmatch(s)
		if m == nil {
			return "", "", false
		}
		return strings.ToLower(m[1]), dmsRegionOf(s), true
	}
	s = strings.ToLower(s)
	if wsIDRe.MatchString(s) || wsDirRe.MatchString(s) {
		return s, "", true
	}
	return "", "", false
}

func (workspacesChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c WorkSpacesConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Workspace = strings.TrimSpace(c.Workspace)
	if c.Workspace == "" {
		return nil, invalid("WorkSpaces masaüstü ya da dizini gerekli")
	}
	id, region, ok := wsRef(c.Workspace)
	if !ok {
		return nil, invalid("WorkSpaces masaüstü ya da dizin kimliği, ARN ya da konsol adresinden alınamadı (ör. ws-0123abcde, d-0123456789)")
	}
	c.Workspace = id
	c.Region = strings.ToLower(strings.TrimSpace(c.Region))
	if c.Region == "" {
		c.Region = region
	}
	if !awsRegionRe.MatchString(c.Region) {
		return nil, invalid("AWS bölgesi geçersiz (ör. eu-central-1)")
	}
	c.AccessKey = strings.TrimSpace(c.AccessKey)
	if !awsAccessKeyRe.MatchString(c.AccessKey) {
		return nil, invalid("AWS erişim anahtarı geçersiz")
	}
	c.SecretKey = strings.TrimSpace(c.SecretKey)
	if c.SecretKey == "" {
		return nil, invalid("AWS gizli anahtarı gerekli")
	}
	if len(c.SecretKey) > 200 || strings.ContainsAny(c.SecretKey, " \t\r\n") {
		return nil, invalid("AWS gizli anahtarı geçersiz")
	}
	c.SessionToken = strings.TrimSpace(c.SessionToken)
	if len(c.SessionToken) > 4096 || strings.ContainsAny(c.SessionToken, " \t\r\n") {
		return nil, invalid("AWS oturum belirteci geçersiz")
	}
	if c.TransientMaxMin < 0 || c.TransientMaxMin > 10080 {
		return nil, invalid("Geçici durum sınırı 0 ile 10080 dakika arasında olmalı")
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("WorkSpaces uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (workspacesChecker) Target(raw json.RawMessage) string {
	var c WorkSpacesConfig
	json.Unmarshal(raw, &c)
	return "WorkSpaces " + c.Workspace + " (" + c.Region + ")"
}

type workspace struct {
	WorkspaceId         string `json:"WorkspaceId"`
	DirectoryId         string `json:"DirectoryId"`
	UserName            string `json:"UserName"`
	State               string `json:"State"`
	ErrorCode           string `json:"ErrorCode"`
	ErrorMessage        string `json:"ErrorMessage"`
	WorkspaceProperties struct {
		RunningMode string `json:"RunningMode"`
	} `json:"WorkspaceProperties"`
}

// wsTransient beklenen geçici durumlar.
var wsTransient = map[string]string{
	"PENDING":           "oluşturuluyor",
	"STARTING":          "başlatılıyor",
	"REBOOTING":         "yeniden başlatılıyor",
	"REBUILDING":        "yeniden kuruluyor",
	"RESTORING":         "geri yükleniyor",
	"MAINTENANCE":       "bakımda",
	"ADMIN_MAINTENANCE": "bakımda",
	"UPDATING":          "güncelleniyor",
	"STOPPING":          "durduruluyor",
}

var wsBad = map[string]bool{"UNHEALTHY": true, "ERROR": true, "IMPAIRED": true, "SUSPENDED": true, "TERMINATING": true, "TERMINATED": true}

func wsName(w workspace) string {
	n := w.WorkspaceId
	if u := strings.TrimSpace(w.UserName); u != "" {
		n += " (" + smReason(u) + ")"
	}
	return n
}

// wsVerdict tek masaüstünün durumunu değerlendirir (saf). since: geçici
// durumun ilk görülme anı (sıfır = bilinmiyor).
func wsVerdict(w workspace, c WorkSpacesConfig, since, now time.Time) (bool, string) {
	name := wsName(w)
	st := strings.ToUpper(strings.TrimSpace(w.State))
	switch {
	case st == "AVAILABLE":
		return true, fmt.Sprintf("WorkSpaces: %s masaüstü kullanılabilir", name)
	case st == "STOPPED":
		if strings.EqualFold(w.WorkspaceProperties.RunningMode, "AUTO_STOP") {
			return true, fmt.Sprintf("WorkSpaces: %s masaüstü otomatik durdurmada (STOPPED)", name)
		}
		if c.StoppedOK {
			return true, fmt.Sprintf("WorkSpaces: %s masaüstü durduruldu, hata sayılmıyor", name)
		}
		return false, fmt.Sprintf("WorkSpaces: %s masaüstü durduruldu (STOPPED)", name)
	case wsBad[st]:
		reason := strings.TrimSpace(w.ErrorMessage)
		if reason == "" {
			reason = strings.TrimSpace(w.ErrorCode)
		}
		if reason != "" {
			return false, fmt.Sprintf("WorkSpaces: %s masaüstü sorunlu (%s): %s", name, st, smReason(reason))
		}
		return false, fmt.Sprintf("WorkSpaces: %s masaüstü sorunlu (%s)", name, st)
	case wsTransient[st] != "":
		if c.TransientMaxMin > 0 && !since.IsZero() {
			if d := now.Sub(since); d >= time.Duration(c.TransientMaxMin)*time.Minute {
				return false, fmt.Sprintf("WorkSpaces: %s masaüstü %d dakikadır %s durumunda (%s)", name, int(d.Minutes()), st, wsTransient[st])
			}
		}
		return true, fmt.Sprintf("WorkSpaces: %s masaüstü %s (%s), bekleniyor", name, wsTransient[st], st)
	}
	return false, fmt.Sprintf("WorkSpaces: %s masaüstü %s durumunda", name, st)
}

// wsDirVerdict dizindeki masaüstlerini toplar (saf). Tek sorunlu masaüstünde
// onun iletisi, birden çokta ilk beşi yazılır.
func wsDirVerdict(dir string, list []workspace, verdict func(workspace) (bool, string)) (bool, string) {
	if len(list) == 0 {
		return false, fmt.Sprintf("WorkSpaces: %s dizininde masaüstü bulunamadı", dir)
	}
	var bad []string
	first, n := "", 0
	for _, w := range list {
		ok, msg := verdict(w)
		if ok {
			continue
		}
		n++
		if first == "" {
			first = msg
		}
		if len(bad) < 5 {
			bad = append(bad, wsName(w)+" "+strings.ToUpper(strings.TrimSpace(w.State)))
		}
	}
	switch {
	case n == 0:
		return true, fmt.Sprintf("WorkSpaces: %s dizinindeki %d masaüstü sağlıklı", dir, len(list))
	case n == 1:
		return false, first
	}
	more := ""
	if n > len(bad) {
		more = ", …"
	}
	return false, fmt.Sprintf("WorkSpaces: %s dizininde %d/%d masaüstü sorunlu: %s", dir, n, len(list), strings.Join(bad, ", ")+more)
}

var wsSince = &mskClock{m: map[string]mskSeen{}}

func (workspacesChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c WorkSpacesConfig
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
	dir := wsDirRe.MatchString(c.Workspace)
	if (!dir && !wsIDRe.MatchString(c.Workspace)) || !awsRegionRe.MatchString(c.Region) {
		return res(false, "WorkSpaces masaüstü kimliği geçersiz")
	}
	ep := c.APIURL
	if ep == "" {
		ep = "https://workspaces." + c.Region + ".amazonaws.com"
	}
	var list []workspace
	next := ""
	for page := 0; page < wsMaxPages; page++ {
		in := map[string]any{}
		if dir {
			in["DirectoryId"] = c.Workspace
			in["Limit"] = 25
			if next != "" {
				in["NextToken"] = next
			}
		} else {
			in["WorkspaceIds"] = []string{c.Workspace}
		}
		body, _ := json.Marshal(in)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		req.Header.Set("Content-Type", "application/x-amz-json-1.1")
		req.Header.Set("X-Amz-Target", "WorkspacesService.DescribeWorkspaces")
		awsSignV4(req, body, c.Region, "workspaces", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
		resp, err := client.Do(req)
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return res(false, fmt.Sprintf("WorkSpaces yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
		}
		if resp.StatusCode != http.StatusOK {
			switch typ := sfnErrType(resp, b); typ {
			case "ResourceNotFoundException", "InvalidResourceStateException":
				return res(false, fmt.Sprintf("WorkSpaces: %s %s bölgesinde bulunamadı", c.Workspace, c.Region))
			case "InvalidParameterValuesException", "ValidationException":
				return res(false, fmt.Sprintf("WorkSpaces isteği reddedildi (%s): kimliği ve bölgeyi denetleyin", typ))
			case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "IncompleteSignatureException", "ExpiredTokenException", "InvalidClientTokenId", "MissingAuthenticationToken":
				return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
			case "AccessDeniedException":
				return res(false, "AWS erişim reddi: kimlikte workspaces:DescribeWorkspaces izni olmalı")
			case "ThrottlingException", "RequestLimitExceeded", "LimitExceededException":
				return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
			case "ServiceUnavailableException", "InternalServiceError", "InternalFailure":
				return res(false, fmt.Sprintf("WorkSpaces API'si geçici olarak yanıt vermiyor (%s)", typ))
			}
			return res(false, fmt.Sprintf("Yanıt WorkSpaces API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
		}
		var out struct {
			Workspaces *[]workspace `json:"Workspaces"`
			NextToken  string       `json:"NextToken"`
		}
		if json.Unmarshal(b, &out) != nil || out.Workspaces == nil {
			return res(false, fmt.Sprintf("Yanıt WorkSpaces API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
		}
		list = append(list, (*out.Workspaces)...)
		next = out.NextToken
		if !dir || next == "" {
			break
		}
	}
	now := time.Now()
	verdict := func(w workspace) (bool, string) {
		st := strings.ToUpper(strings.TrimSpace(w.State))
		since := wsSince.mark(c.Region+"/"+w.WorkspaceId, st, wsTransient[st] != "", now)
		return wsVerdict(w, c, since, now)
	}
	if dir {
		return res(wsDirVerdict(c.Workspace, list, verdict))
	}
	for _, w := range list {
		if strings.EqualFold(w.WorkspaceId, c.Workspace) {
			return res(verdict(w))
		}
	}
	return res(false, fmt.Sprintf("WorkSpaces: %s %s bölgesinde bulunamadı", c.Workspace, c.Region))
}
