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

// TeamCity derleme sonucu izleyicisi. GET /app/rest/builds?locator=
// buildType:(id:<kimlik>),state:finished,count:20 ile derleme yapılandırmasının
// biten son derlemeleri okunur (yeni önce). Dal verilmezse TeamCity'nin
// varsayılan süzgeci gibi yalnız varsayılan dal. İlk derlemenin sonucu
// değerlendirilir: FAILURE/ERROR çalışmıyor; canceled_down açıkken iptal
// edilen derlemeler de listeye alınır ve hata sayılır. max_age_h > 0 ise son
// derleme o kadar saatten eskiyse bayat. Belirteç verilmezse misafir erişimi
// (/guestAuth) kullanılır. Yalnız okunur; yönlendirme izlenmez.

type TeamCityBuildConfig struct {
	URL          string `json:"url"`
	BuildType    string `json:"build_type"` // derleme yapılandırması kimliği, ör. Proje_Derle
	Branch       string `json:"branch,omitempty"`
	Token        string `json:"token,omitempty"`
	MaxAgeH      int    `json:"max_age_h"`
	CanceledDown bool   `json:"canceled_down"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type teamcityBuildChecker struct{}

func init() { Register("teamcity_build", teamcityBuildChecker{}) }

var tcBuildTypeRe = regexp.MustCompile(`^[A-Za-z0-9_]{1,225}$`)

func (teamcityBuildChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c TeamCityBuildConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = teamcityRoot(c.URL)
	if c.URL == "" {
		return nil, invalid("TeamCity sunucu adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("TeamCity sunucu adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("TeamCity sunucu adresinde sorgu ya da kimlik olmamalı")
	}
	c.BuildType = strings.TrimSpace(c.BuildType)
	// Tarayıcıdan kopyalanan .../buildConfiguration/<kimlik> ya da ?buildTypeId= biçimi.
	if i := strings.LastIndex(c.BuildType, "buildConfiguration/"); i >= 0 {
		c.BuildType = strings.SplitN(c.BuildType[i+len("buildConfiguration/"):], "/", 2)[0]
	} else if i := strings.Index(c.BuildType, "buildTypeId="); i >= 0 {
		c.BuildType = strings.SplitN(c.BuildType[i+len("buildTypeId="):], "&", 2)[0]
	}
	c.BuildType = strings.SplitN(strings.SplitN(c.BuildType, "?", 2)[0], "#", 2)[0]
	if c.BuildType == "" {
		return nil, invalid("Derleme yapılandırması kimliği gerekli")
	}
	if !tcBuildTypeRe.MatchString(c.BuildType) {
		return nil, invalid("Derleme yapılandırması kimliği yalnız harf, rakam ve _ içerebilir")
	}
	c.Branch = strings.TrimSpace(c.Branch)
	if len(c.Branch) > 255 || strings.ContainsAny(c.Branch, "(),\r\n\t") {
		return nil, invalid("Dal adı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 500 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("TeamCity erişim belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (teamcityBuildChecker) Target(raw json.RawMessage) string {
	var c TeamCityBuildConfig
	json.Unmarshal(raw, &c)
	h := c.URL
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		h = u.Host
	}
	return h + "/" + c.BuildType
}

type tcBuild struct {
	Number     string `json:"number"`
	Status     string `json:"status"` // SUCCESS, FAILURE, ERROR, UNKNOWN (iptal)
	State      string `json:"state"`
	BranchName string `json:"branchName"`
	FinishDate string `json:"finishDate"` // 20261222T083000+0300
	StatusText string `json:"statusText"`
	Canceled   *struct {
		Text string `json:"text"`
	} `json:"canceledInfo"`
}

// teamcityBuildVerdict derlemeleri değerlendirir (saf; yeni önce).
func teamcityBuildVerdict(bs []tcBuild, c TeamCityBuildConfig, now time.Time) (bool, string) {
	name := c.BuildType
	if c.Branch != "" {
		name += " (" + c.Branch + ")"
	}
	for _, b := range bs {
		if b.State != "" && b.State != "finished" {
			continue
		}
		st := strings.ToUpper(b.Status)
		canceled := b.Canceled != nil || st == "UNKNOWN"
		if canceled && !c.CanceledDown {
			continue
		}
		bad := canceled
		switch {
		case canceled:
			st = "CANCELED"
		case st == "SUCCESS":
		case st == "FAILURE" || st == "ERROR":
			bad = true
		default:
			continue
		}
		var age time.Duration
		if t, err := time.Parse("20060102T150405-0700", b.FinishDate); err == nil {
			if age = now.Sub(t); age < 0 {
				age = 0
			}
		}
		if bad {
			txt := strings.TrimSpace(b.StatusText)
			if len([]rune(txt)) > 120 {
				txt = string([]rune(txt)[:120]) + "..."
			}
			if txt == "" {
				return false, fmt.Sprintf("TeamCity: %s #%s başarısız: %s, %s önce", name, b.Number, st, ghAgo(age))
			}
			return false, fmt.Sprintf("TeamCity: %s #%s başarısız: %s, %s önce: %s", name, b.Number, st, ghAgo(age), txt)
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("TeamCity: %s #%s son derleme %s önce, en fazla %d sa olmalı", name, b.Number, ghAgo(age), c.MaxAgeH)
		}
		return true, fmt.Sprintf("TeamCity: %s #%s sonuç %s, %s önce", name, b.Number, st, ghAgo(age))
	}
	return false, fmt.Sprintf("TeamCity: %s için biten derleme yok", name)
}

func (teamcityBuildChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c TeamCityBuildConfig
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
	// TeamCity başlayamayan derlemeleri (ör. depo okunamadı) istenmedikçe
	// listelemez; o zaman eski bir başarı son sonuç sanılırdı.
	loc := "buildType:(id:" + c.BuildType + "),state:finished,failedToStart:any,count:20"
	if c.Branch != "" {
		loc += ",branch:(name:" + c.Branch + ")"
	}
	if c.CanceledDown {
		loc += ",canceled:any"
	}
	prefix := ""
	if c.Token == "" {
		prefix = "/guestAuth"
	}
	u := c.URL + prefix + "/app/rest/builds?locator=" + url.QueryEscape(loc) +
		"&fields=" + url.QueryEscape("build(number,status,state,branchName,finishDate,statusText,canceledInfo(text))")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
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
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized && c.Token == "":
		return res(false, "TeamCity misafir erişimi kapalı (HTTP 401): erişim belirteci girin")
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return res(false, fmt.Sprintf("TeamCity yetki reddi (HTTP %d): erişim belirtecini ve proje görme iznini denetleyin", resp.StatusCode))
	case resp.StatusCode == http.StatusNotFound:
		return res(false, "TeamCity: derleme yapılandırması bulunamadı veya görme izni yok")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("TeamCity yönlendirme döndürdü (HTTP %d): adresi denetleyin", resp.StatusCode))
	}
	var v struct {
		Builds *[]tcBuild `json:"build"`
		Count  *int       `json:"count"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &v) != nil || (v.Builds == nil && v.Count == nil) {
		return res(false, fmt.Sprintf("Yanıt TeamCity API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	var bs []tcBuild
	if v.Builds != nil {
		bs = *v.Builds
	}
	up, msg := teamcityBuildVerdict(bs, c, time.Now())
	return res(up, msg)
}
