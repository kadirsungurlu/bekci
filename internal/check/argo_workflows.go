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
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Argo Workflows son çalışma izleyicisi. Argo Server'dan
// GET /api/v1/workflows/<ad alanı>?listOptions.labelSelector=... ile
// iş akışları okunur (yalnız gereken alanlar, fields). Liste sıralı
// gelmediğinden biten (Succeeded/Failed/Error) iş akışları bitiş zamanına
// göre yeniden sıralanır; en yenisi Failed ya da Error ise çalışmıyor.
// Süren (Pending/Running) iş akışları beklenmez. Süzgeç: WorkflowTemplate
// adı (workflows.argoproj.io/workflow-template etiketi), CronWorkflow adı
// (workflows.argoproj.io/cron-workflow) ve serbest etiket seçici; birlikte
// verilirse hepsi uyar. max_age_h > 0 ise son biten çalışma o kadar
// saatten eskiyse bayat. Kimlik: Bearer belirteç (argo auth token ya da
// hizmet hesabı belirteci); sunucu kipi açıksa boş. Yalnız okunur;
// yönlendirme izlenmez.
// Sunucuda iş akışı arşivi açıksa aynı uç arşivdekileri de döndürür: TTL ile
// kümeden silinen çalışma da sayılır (v4.1.8 ile ölçüldü).

type ArgoWorkflowsConfig struct {
	URL          string `json:"url"`
	Namespace    string `json:"namespace"`
	Template     string `json:"template,omitempty"`
	CronWorkflow string `json:"cron_workflow,omitempty"`
	Labels       string `json:"labels,omitempty"`
	Token        string `json:"token,omitempty"`
	MaxAgeH      int    `json:"max_age_h"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type argoWorkflowsChecker struct{}

func init() { Register("argo_workflows", argoWorkflowsChecker{}) }

var (
	argoNameRe  = regexp.MustCompile(`^[a-z0-9]([a-z0-9.\-]{0,251}[a-z0-9])?$`)
	argoLabelRe = regexp.MustCompile(`^[A-Za-z0-9_.\-/=!, ()]{1,500}$`)
	// Arayüz sayfa yolları: tarayıcıdan yapıştırılan adres köke indirilir.
	argoUISegs = []string{"/workflows", "/workflow-templates", "/cron-workflows", "/archived-workflows", "/cluster-workflow-templates", "/event-sources", "/sensors", "/userinfo", "/api/v1",
		"/login", "/reports", "/event-flow", "/workflow-event-bindings", "/timeline", "/widgets", "/plugins", "/apidocs", "/help"}
)

func (argoWorkflowsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ArgoWorkflowsConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Argo Workflows adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Argo Workflows adresi http:// ya da https:// ile başlamalı")
	}
	if u.User != nil {
		return nil, invalid("Argo Workflows adresinde kimlik olmamalı")
	}
	u.RawQuery, u.Fragment = "", ""
	p := u.Path
	for _, s := range argoUISegs {
		if i := strings.Index(p+"/", s+"/"); i >= 0 {
			p = p[:i]
		}
	}
	u.Path = strings.TrimRight(p, "/")
	u.RawPath = ""
	c.URL = u.String()
	c.Namespace = strings.TrimSpace(c.Namespace)
	if c.Namespace == "" {
		return nil, invalid("Kubernetes ad alanı gerekli")
	}
	if len(c.Namespace) > 63 || !argoNameRe.MatchString(c.Namespace) || strings.Contains(c.Namespace, ".") {
		return nil, invalid("Kubernetes ad alanı yalnız küçük harf, rakam ve tire içerebilir")
	}
	c.Template = strings.TrimSpace(c.Template)
	c.CronWorkflow = strings.TrimSpace(c.CronWorkflow)
	for _, n := range []string{c.Template, c.CronWorkflow} {
		if n != "" && !argoNameRe.MatchString(n) {
			return nil, invalid("Şablon ve CronWorkflow adı yalnız küçük harf, rakam, nokta ve tire içerebilir")
		}
	}
	c.Labels = strings.TrimSpace(c.Labels)
	if c.Labels != "" && !argoLabelRe.MatchString(c.Labels) {
		return nil, invalid("Etiket seçici geçersiz (ör. ekip=veri,ortam!=test)")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 2 && strings.EqualFold(c.Token[:min(7, len(c.Token))], "bearer ") {
		c.Token = strings.TrimSpace(c.Token[7:])
	}
	if len(c.Token) > 8000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Argo Workflows belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (argoWorkflowsChecker) Target(raw json.RawMessage) string {
	var c ArgoWorkflowsConfig
	json.Unmarshal(raw, &c)
	t := c.URL + "/workflows/" + c.Namespace
	switch {
	case c.Template != "":
		t += " (" + c.Template + ")"
	case c.CronWorkflow != "":
		t += " (" + c.CronWorkflow + ")"
	}
	return t
}

// argoSelector etiket seçicisini kurar.
func argoSelector(c ArgoWorkflowsConfig) string {
	var s []string
	if c.Template != "" {
		s = append(s, "workflows.argoproj.io/workflow-template="+c.Template)
	}
	if c.CronWorkflow != "" {
		s = append(s, "workflows.argoproj.io/cron-workflow="+c.CronWorkflow)
	}
	if c.Labels != "" {
		s = append(s, c.Labels)
	}
	return strings.Join(s, ",")
}

type argoWorkflow struct {
	Metadata struct {
		Name string `json:"name"`
	} `json:"metadata"`
	Status struct {
		Phase      string `json:"phase"`
		StartedAt  string `json:"startedAt"`
		FinishedAt string `json:"finishedAt"`
		Message    string `json:"message"`
	} `json:"status"`
}

func argoTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

// argoWorkflowsVerdict iş akışlarını değerlendirir (saf; sıra önemsiz).
func argoWorkflowsVerdict(wfs []argoWorkflow, c ArgoWorkflowsConfig, now time.Time) (bool, string) {
	var done []argoWorkflow
	for _, w := range wfs {
		switch w.Status.Phase {
		case "Succeeded", "Failed", "Error":
			done = append(done, w)
		}
	}
	scope := c.Namespace
	if c.Template != "" {
		scope += "/" + c.Template
	} else if c.CronWorkflow != "" {
		scope += "/" + c.CronWorkflow
	}
	if len(done) == 0 {
		return false, fmt.Sprintf("Argo Workflows: %s için biten iş akışı yok", scope)
	}
	at := func(w argoWorkflow) time.Time {
		if t := argoTime(w.Status.FinishedAt); !t.IsZero() {
			return t
		}
		return argoTime(w.Status.StartedAt)
	}
	sort.SliceStable(done, func(i, j int) bool { return at(done[i]).After(at(done[j])) })
	w := done[0]
	var age time.Duration
	if t := at(w); !t.IsZero() {
		if age = now.Sub(t); age < 0 {
			age = 0
		}
	}
	name := w.Metadata.Name
	if w.Status.Phase != "Succeeded" {
		msg := truncate(strings.TrimSpace(w.Status.Message), 200)
		if w.Status.Phase == "Error" {
			if msg == "" {
				return false, fmt.Sprintf("Argo Workflows: %s hatayla bitti (Error), %s önce", name, ghAgo(age))
			}
			return false, fmt.Sprintf("Argo Workflows: %s hatayla bitti (Error): %s, %s önce", name, msg, ghAgo(age))
		}
		if msg == "" {
			return false, fmt.Sprintf("Argo Workflows: %s başarısız (Failed), %s önce", name, ghAgo(age))
		}
		return false, fmt.Sprintf("Argo Workflows: %s başarısız (Failed): %s, %s önce", name, msg, ghAgo(age))
	}
	if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
		return false, fmt.Sprintf("Argo Workflows: %s son biten iş akışı %s %s önce, en fazla %d sa olmalı", scope, name, ghAgo(age), c.MaxAgeH)
	}
	return true, fmt.Sprintf("Argo Workflows: %s başarılı, %s önce", name, ghAgo(age))
}

func (argoWorkflowsChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ArgoWorkflowsConfig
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
	q := url.Values{}
	if s := argoSelector(c); s != "" {
		q.Set("listOptions.labelSelector", s)
	}
	q.Set("fields", "metadata,items.metadata.name,items.status.phase,items.status.startedAt,items.status.finishedAt,items.status.message")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/v1/workflows/"+url.PathEscape(c.Namespace)+"?"+q.Encode(), nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		if c.Token == "" {
			return res(false, fmt.Sprintf("Argo Workflows yetki reddi (HTTP %d): erişim belirteci girin", resp.StatusCode))
		}
		return res(false, fmt.Sprintf("Argo Workflows yetki reddi (HTTP %d): belirteci denetleyin", resp.StatusCode))
	case resp.StatusCode == http.StatusForbidden:
		return res(false, fmt.Sprintf("Argo Workflows yetki reddi (HTTP %d): %s ad alanında iş akışlarını listeleme izni yok", resp.StatusCode, c.Namespace))
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "Argo Workflows API'si bulunamadı (HTTP 404): adresi ve --base-href yolunu denetleyin")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Argo Workflows yönlendirme döndürdü (HTTP %d): adresi ve belirteci denetleyin", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		// Go'nun TLS dinleyicisi düz HTTP isteğine bu metinle 400 döner.
		if strings.Contains(string(b), "HTTP request to an HTTPS server") {
			return res(false, "Argo Workflows TLS bekliyor: adresi https:// ile yazın")
		}
		// Argo hataları {"code":3,"message":"..."} biçimindedir (ör. bozuk etiket seçici).
		var e struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}
		if json.Unmarshal(b, &e) == nil && e.Code != 0 && strings.TrimSpace(e.Message) != "" {
			return res(false, fmt.Sprintf("Argo Workflows hatası (HTTP %d): %s", resp.StatusCode, truncate(strings.TrimSpace(e.Message), 200)))
		}
	} else if strings.HasPrefix(strings.TrimSpace(string(b)), "<") {
		// Bilinmeyen her yol arayüzün HTML sayfasını 200 ile döndürür.
		return res(false, "Argo Workflows API'si yerine web sayfası döndü: adresi ve alt yolu denetleyin")
	}
	var page struct {
		Items *[]argoWorkflow `json:"items"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &page) != nil {
		return res(false, fmt.Sprintf("Yanıt Argo Workflows API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var items []argoWorkflow
	if page.Items != nil {
		items = *page.Items
	} else if !strings.Contains(string(b), `"metadata"`) {
		// Boş liste items alanını hiç göndermez; metadata yoksa Argo değildir.
		return res(false, fmt.Sprintf("Yanıt Argo Workflows API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	up, msg := argoWorkflowsVerdict(items, c, time.Now())
	return res(up, msg)
}
