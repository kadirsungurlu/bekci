package check

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Azure Pipelines derleme sonucu izleyicisi. Boru hattı adı verilirse önce
// GET {url}/{proje}/_apis/build/definitions?name= ile kimliği bulunur, sonra
// GET .../_apis/build/builds?definitions={id}&statusFilter=completed
// &queryOrder=finishTimeDescending&$top=20 (dal verilirse branchName) ile
// biten son derlemeler okunur (yeni önce). failed çalışmıyor sayılır;
// partiallySucceeded partial_down açıksa, canceled canceled_down açıksa hata
// sayılır, kapalıyken canceled ve none geçilir. max_age_h > 0 ise biten son
// derleme o kadar saatten eskiyse bayat sayılır. Kimlik: PAT ("Build: Read"),
// Basic ":"+PAT; herkese açık projede boş kalabilir. Dal boşsa çekme isteği
// derlemeleri (refs/pull/..) sayılmaz. Yalnız okunur; yönlendirme izlenmez.

type AzurePipelineConfig struct {
	URL          string `json:"url"`
	Project      string `json:"project"`
	Pipeline     string `json:"pipeline"` // ad, klasör\ad ya da sayısal kimlik
	Branch       string `json:"branch,omitempty"`
	Token        string `json:"token,omitempty"`
	MaxAgeH      int    `json:"max_age_h"`
	PartialDown  bool   `json:"partial_down"`
	CanceledDown bool   `json:"canceled_down"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type azurePipelineChecker struct{}

func init() { Register("azure_pipeline", azurePipelineChecker{}) }

func (azurePipelineChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c AzurePipelineConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Azure DevOps kuruluş adresi gerekli")
	}
	c.Project = strings.TrimSpace(c.Project)
	c.URL = azureKurulus(c.URL, c.Project)
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Azure DevOps adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if strings.EqualFold(u.Host, "dev.azure.com") && strings.Trim(u.Path, "/") == "" {
		return nil, invalid("Azure DevOps kuruluş adresi gerekli")
	}
	if c.Project == "" || len(c.Project) > 64 || strings.ContainsAny(c.Project, "/\\?#%\r\n\t") || c.Project == "." || c.Project == ".." {
		return nil, invalid("Azure DevOps proje adı gerekli")
	}
	c.Pipeline = strings.Trim(strings.TrimSpace(c.Pipeline), "\\")
	if pu, err := url.Parse(c.Pipeline); err == nil && pu.Host != "" {
		if id := pu.Query().Get("definitionId"); id != "" {
			c.Pipeline = id
		}
	}
	if c.Pipeline == "" || len(c.Pipeline) > 260 || strings.ContainsAny(c.Pipeline, "\r\n\t") {
		return nil, invalid("Azure Pipelines boru hattı adı ya da kimliği gerekli")
	}
	c.Branch = strings.TrimPrefix(strings.TrimSpace(c.Branch), "refs/heads/")
	if len(c.Branch) > 250 || strings.ContainsAny(c.Branch, " \t\r\n") {
		return nil, invalid("Dal adı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 300 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Azure DevOps erişim belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

// azureKurulus yapıştırılan proje ya da boru hattı sayfasının adresini
// (https://dev.azure.com/kurulus/proje/_build?definitionId=1) kuruluş adresine
// indirir. dev.azure.com'da ilk parça kuruluştur; kendi sunucusunda koleksiyon
// yolu korunur, yalnız /_... sonrası ve sondaki proje adı atılır.
func azureKurulus(s, project string) string {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.User != nil {
		return s
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i, p := range parts {
		if strings.HasPrefix(p, "_") {
			parts = parts[:i]
			u.RawQuery, u.Fragment = "", ""
			break
		}
	}
	if strings.EqualFold(u.Host, "dev.azure.com") {
		if len(parts) > 1 {
			parts = parts[:1]
		}
	} else if n := len(parts); n > 0 && project != "" && strings.EqualFold(parts[n-1], project) &&
		(n > 1 || strings.HasSuffix(strings.ToLower(u.Host), ".visualstudio.com")) {
		parts = parts[:n-1]
	}
	u.Path, u.RawPath = "/"+strings.Join(parts, "/"), ""
	return strings.TrimRight(u.String(), "/")
}

func (azurePipelineChecker) Target(raw json.RawMessage) string {
	var c AzurePipelineConfig
	json.Unmarshal(raw, &c)
	org := c.URL
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		org = u.Host + u.Path
		if strings.EqualFold(u.Host, "dev.azure.com") {
			org = strings.TrimPrefix(u.Path, "/")
		}
	}
	t := org + "/" + c.Project + " / " + c.Pipeline
	if c.Branch != "" {
		t += " @" + c.Branch
	}
	return t
}

type azureBuild struct {
	ID           int    `json:"id"`
	BuildNumber  string `json:"buildNumber"`
	Status       string `json:"status"`
	Result       string `json:"result"`
	FinishTime   string `json:"finishTime"`
	SourceBranch string `json:"sourceBranch"`
}

// azurePipelineVerdict biten derlemeleri değerlendirir (saf; yeni önce).
func azurePipelineVerdict(bs []azureBuild, c AzurePipelineConfig, now time.Time) (bool, string) {
	name := c.Pipeline
	for _, b := range bs {
		if b.Status != "" && !strings.EqualFold(b.Status, "completed") {
			continue
		}
		if c.Branch == "" && strings.HasPrefix(b.SourceBranch, "refs/pull/") {
			continue // çekme isteği denemesi projenin durumu değildir
		}
		res := b.Result
		bad := false
		switch strings.ToLower(res) {
		case "succeeded":
		case "failed":
			bad = true
		case "partiallysucceeded":
			bad = c.PartialDown
		case "canceled":
			if !c.CanceledDown {
				continue
			}
			bad = true
		default: // none ve bilinmeyenler
			continue
		}
		num := b.BuildNumber
		if num == "" {
			num = strconv.Itoa(b.ID)
		}
		ago := "?"
		var age time.Duration
		if t, err := time.Parse(time.RFC3339Nano, b.FinishTime); err == nil {
			if age = now.Sub(t); age < 0 {
				age = 0
			}
			ago = ghAgo(age)
		}
		if bad {
			return false, fmt.Sprintf("Azure Pipelines: %s %s başarısız: %s, %s önce", name, num, res, ago)
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Azure Pipelines: %s %s son derleme %s önce, en fazla %d sa olmalı", name, num, ago, c.MaxAgeH)
		}
		return true, fmt.Sprintf("Azure Pipelines: %s %s sonuç %s, %s önce", name, num, res, ago)
	}
	return false, fmt.Sprintf("Azure Pipelines: %s için biten derleme yok", name)
}

func (azurePipelineChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c AzurePipelineConfig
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
	const notAzure = "Azure DevOps yanıtı okunamadı: adres bir Azure DevOps kuruluşu değil olabilir"
	const needAuth = "Azure DevOps oturum açma istiyor: proje yok ya da özel, erişim belirteci girin"
	auth := "Basic " + base64.StdEncoding.EncodeToString([]byte(":"+c.Token))
	base := c.URL + "/" + url.PathEscape(c.Project) + "/_apis/build"
	get := func(path string, q url.Values, out any) string {
		q.Set("api-version", azureAPIVersion)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path+"?"+q.Encode(), nil)
		if err != nil {
			return describeErr(ctx, err)
		}
		if c.Token != "" {
			req.Header.Set("Authorization", auth)
		}
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return describeErr(ctx, err)
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound {
			return "Azure DevOps: kuruluş ya da proje bulunamadı"
		}
		if c.Token == "" && (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusNonAuthoritativeInfo ||
			resp.StatusCode == http.StatusFound && strings.Contains(strings.ToLower(resp.Header.Get("Location")), "signin")) {
			return needAuth
		}
		if resp.StatusCode != http.StatusOK {
			return azureStatus(resp.StatusCode, resp.Header.Get("Location"), b)
		}
		if json.Unmarshal(b, out) != nil {
			return notAzure
		}
		return ""
	}
	type list[T any] struct {
		Count *int `json:"count"`
		Value []T  `json:"value"`
	}
	defID, err := strconv.Atoi(c.Pipeline)
	if err != nil || defID <= 0 {
		name, folder := c.Pipeline, ""
		if i := strings.LastIndex(name, "\\"); i >= 0 {
			folder, name = "\\"+name[:i], name[i+1:]
		}
		var defs list[struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
			Path string `json:"path"`
		}]
		q := url.Values{"name": {name}}
		if folder != "" {
			q.Set("path", folder)
		}
		if m := get("/definitions", q, &defs); m != "" {
			return res(false, m)
		}
		if defs.Count == nil {
			return res(false, notAzure)
		}
		defID = 0
		for _, d := range defs.Value {
			if strings.EqualFold(d.Name, name) {
				defID = d.ID
				break
			}
		}
		if defID == 0 {
			return res(false, fmt.Sprintf("Azure Pipelines: boru hattı bulunamadı: %s", truncate(c.Pipeline, 100)))
		}
	}
	q := url.Values{
		"definitions":  {strconv.Itoa(defID)},
		"statusFilter": {"completed"},
		"queryOrder":   {"finishTimeDescending"},
		"$top":         {"20"},
	}
	if c.Branch != "" {
		ref := c.Branch
		if !strings.HasPrefix(ref, "refs/") {
			ref = "refs/heads/" + ref
		}
		q.Set("branchName", ref)
	} else {
		// Yoğun depoda ilk 20 derlemenin hepsi çekme isteği olabilir. Azure
		// tanımadığı değerde süzgecin tamamını yok sayar ("triggered" böyle).
		q.Set("reasonFilter", "manual,individualCI,batchedCI,schedule,buildCompletion,resourceTrigger,userCreated")
	}
	var builds list[azureBuild]
	if m := get("/builds", q, &builds); m != "" {
		return res(false, m)
	}
	if builds.Count == nil {
		return res(false, notAzure)
	}
	up, msg := azurePipelineVerdict(builds.Value, c, time.Now())
	return res(up, msg)
}
