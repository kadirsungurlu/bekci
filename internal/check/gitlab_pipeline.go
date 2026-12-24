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

// GitLab boru hattı (pipeline) sonucu izleyicisi. GET
// /api/v4/projects/:id/pipelines?scope=finished ile biten son boru hatları
// okunur (yeni önce); ref verilirse yalnız o dal/etiket. canceled_down
// kapalıyken iptal edilen boru hatları geçilir, ilk anlamlı boru hattının
// sonucu değerlendirilir: failed (ve canceled_down açıksa canceled)
// çalışmıyor sayılır. max_age_h > 0 ise son boru hattı o kadar saatten
// eskiyse bayat sayılır. Belirteç isteğe bağlı (açık proje); özel projede
// read_api kapsamı. Yalnız okunur; yönlendirme izlenmez.

type GitLabPipelineConfig struct {
	URL          string `json:"url"`
	Project      string `json:"project"`
	Ref          string `json:"ref"`
	Token        string `json:"token"`
	MaxAgeH      int    `json:"max_age_h"`
	CanceledDown bool   `json:"canceled_down"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type gitlabPipelineChecker struct{}

func init() { Register("gitlab_pipeline", gitlabPipelineChecker{}) }

func (gitlabPipelineChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c GitLabPipelineConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL, c.Project = gitlabProjeYapistir(c.URL, c.Project)
	if c.URL == "" {
		c.URL = "https://gitlab.com"
	}
	c.URL = strings.TrimSuffix(c.URL, "/api/v4")
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("GitLab adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Project = strings.Trim(strings.TrimSpace(c.Project), "/")
	if !gitlabPathOK(c.Project) {
		return nil, invalid("GitLab proje kimliği ya da yolu geçersiz")
	}
	c.Ref = strings.TrimSpace(c.Ref)
	if !githubBranchOK(c.Ref) {
		return nil, invalid("GitLab dal ya da etiket adı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 300 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("GitLab belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

// gitlabProjeYapistir proje alanına yapıştırılan sayfa adresini
// (https://gitlab.com/grup/proje/-/pipelines) sunucu ve proje yoluna ayırır.
func gitlabProjeYapistir(base, project string) (string, string) {
	project = strings.TrimSpace(project)
	u, err := url.Parse(project)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return base, project
	}
	path, _, _ := strings.Cut(u.Path+"/", "/-/")
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	if base == "" {
		return u.Scheme + "://" + u.Host, path
	}
	// Alt yolda çalışan sunucuda (ör. https://ornek.com/gitlab) ön ek atılır.
	if b, err := url.Parse(base); err == nil && strings.EqualFold(b.Host, u.Host) {
		if pre := strings.Trim(strings.TrimSuffix(b.Path, "/api/v4"), "/"); pre != "" {
			path = strings.TrimPrefix(path, pre+"/")
		}
		return base, path
	}
	return base, project // başka sunucunun adresi: geçersiz sayılır
}

func (gitlabPipelineChecker) Target(raw json.RawMessage) string {
	var c GitLabPipelineConfig
	json.Unmarshal(raw, &c)
	h := c.URL
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		h = u.Host
	}
	t := h + "/" + c.Project
	if c.Ref != "" {
		t += "@" + c.Ref
	}
	return t
}

type gitlabPipeline struct {
	ID        int       `json:"id"`
	IID       int       `json:"iid"`
	Status    string    `json:"status"`
	Ref       string    `json:"ref"`
	UpdatedAt time.Time `json:"updated_at"`
}

// gitlabPipelineVerdict biten boru hatlarını değerlendirir (saf; yeni önce).
func gitlabPipelineVerdict(ps []gitlabPipeline, c GitLabPipelineConfig, now time.Time) (bool, string) {
	for _, p := range ps {
		// Dal seçilmediyse çekme isteği (refs/merge-requests/..) ve GitLab'ın
		// kendi iş yükü (refs/workloads/..) boru hatları projenin durumu değildir.
		if c.Ref == "" && strings.HasPrefix(p.Ref, "refs/") {
			continue
		}
		st := strings.ToLower(p.Status)
		switch st {
		case "success", "failed":
		case "canceled", "cancelled":
			if !c.CanceledDown {
				continue
			}
		default: // skipped, manual, running ... (scope=finished dışı)
			continue
		}
		n := p.IID
		if n == 0 {
			n = p.ID
		}
		label := fmt.Sprintf("#%d", n)
		if p.Ref != "" {
			label += " (" + p.Ref + ")"
		}
		age := now.Sub(p.UpdatedAt)
		if age < 0 {
			age = 0
		}
		if st != "success" {
			return false, fmt.Sprintf("GitLab boru hattı %s başarısız: %s, %s önce", label, st, ghAgo(age))
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("GitLab boru hattı %s son çalışma %s önce, en fazla %d sa olmalı", label, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("GitLab boru hattı %s sonuç %s, %s önce", label, st, ghAgo(age))
	}
	if c.Ref != "" {
		return false, fmt.Sprintf("GitLab: %s için biten boru hattı yok", c.Ref)
	}
	return false, "GitLab: biten boru hattı yok"
}

func (gitlabPipelineChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c GitLabPipelineConfig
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
	q := url.Values{"scope": {"finished"}, "per_page": {"20"}, "order_by": {"id"}, "sort": {"desc"}}
	if c.Ref != "" {
		q.Set("ref", c.Ref)
	} else {
		q.Set("per_page", "100") // çekme istekleri pencereyi doldurabilir
	}
	u := c.URL + "/api/v4/projects/" + url.PathEscape(c.Project) + "/pipelines?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	if c.Token != "" {
		req.Header.Set("PRIVATE-TOKEN", c.Token)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return res(false, "GitLab: proje bulunamadı veya belirtecin erişimi yok")
	}
	if resp.StatusCode == http.StatusMovedPermanently && strings.Contains(resp.Header.Get("Location"), "/api/v4/projects/") {
		return res(false, "GitLab: proje taşınmış ya da adı değişmiş, yeni yolunu girin")
	}
	if resp.StatusCode != http.StatusOK {
		return res(false, gitlabRunnersStatus(resp.StatusCode, resp.Header.Get("Location"), b))
	}
	var v []gitlabPipeline
	if json.Unmarshal(b, &v) != nil {
		return res(false, "GitLab API yanıtı okunamadı: adres bir GitLab sunucusu değil olabilir")
	}
	up, msg := gitlabPipelineVerdict(v, c, time.Now())
	return res(up, msg)
}
