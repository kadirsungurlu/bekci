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

// Concourse iş sonucu izleyicisi. İş adı verilirse
// GET /api/v1/teams/<takım>/pipelines/<boru hattı>/jobs/<iş>/builds?limit=20
// ile son derlemeler okunur (yeni önce); süren (pending/started) geçilir,
// biten ilk derlemenin sonucu alınır: failed/errored çalışmıyor, aborted
// aborted_down kapalıyken geçilir. İş adı boşsa .../jobs listesinde her işin
// finished_build'ine bakılır; başarısız işler (ilk 5) iletide. max_age_h > 0
// ise biten son derleme o kadar saatten eskiyse bayat. Kimlik: kullanıcı adı
// + parola verilirse /sky/issuer/token (fly istemcisi, parola akışı) ile
// erişim belirteci alınır; yalnız belirteç verilirse Bearer; herkese açık boru
// hattında boş. Yalnız okunur; yönlendirme izlenmez.

type ConcourseJobConfig struct {
	URL         string `json:"url"`
	Team        string `json:"team"`
	Pipeline    string `json:"pipeline"`
	Job         string `json:"job,omitempty"`
	Username    string `json:"username,omitempty"`
	Token       string `json:"token,omitempty"`
	MaxAgeH     int    `json:"max_age_h"`
	AbortedDown bool   `json:"aborted_down"`
	IgnoreTLS   bool   `json:"ignore_tls"`
}

type concourseJobChecker struct{}

func init() { Register("concourse_job", concourseJobChecker{}) }

var concourseNameRe = regexp.MustCompile(`^[A-Za-z0-9_.\-]{1,255}$`)

func (concourseJobChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ConcourseJobConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Concourse adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Concourse adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Concourse adresinde sorgu ya da kimlik olmamalı")
	}
	// Tarayıcıdan yapıştırılan .../teams/main/pipelines/p/jobs/j adresi
	// sunucu köküne indirilir.
	p := u.Path
	if i := strings.Index(p+"/", "/teams/"); i >= 0 {
		p = p[:i]
	}
	u.Path = strings.TrimRight(p, "/")
	c.URL = u.String()
	c.Team = strings.TrimSpace(c.Team)
	if c.Team == "" {
		c.Team = "main"
	}
	c.Pipeline = strings.TrimSpace(c.Pipeline)
	c.Job = strings.TrimSpace(c.Job)
	if !concourseNameRe.MatchString(c.Team) {
		return nil, invalid("Concourse takım adı yalnız harf, rakam, nokta, tire ve alt çizgi içerebilir")
	}
	if c.Pipeline == "" {
		return nil, invalid("Concourse boru hattı adı gerekli")
	}
	if !concourseNameRe.MatchString(c.Pipeline) || (c.Job != "" && !concourseNameRe.MatchString(c.Job)) {
		return nil, invalid("Concourse boru hattı ve iş adı yalnız harf, rakam, nokta, tire ve alt çizgi içerebilir")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, "\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 4000 || strings.ContainsAny(c.Token, "\r\n") || (c.Username == "" && strings.ContainsAny(c.Token, " \t")) {
		return nil, invalid("Concourse parolası ya da erişim belirteci geçersiz")
	}
	if c.Username != "" && c.Token == "" {
		return nil, invalid("Kullanıcı adı girildiyse parola da gerekli")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (concourseJobChecker) Target(raw json.RawMessage) string {
	var c ConcourseJobConfig
	json.Unmarshal(raw, &c)
	t := c.URL + "/teams/" + c.Team + "/pipelines/" + c.Pipeline
	if c.Job != "" {
		t += "/jobs/" + c.Job
	}
	return t
}

type concourseBuild struct {
	Name    string `json:"name"`
	Status  string `json:"status"` // succeeded, failed, errored, aborted, pending, started
	EndTime int64  `json:"end_time"`
}

func concourseAge(b concourseBuild, now time.Time) time.Duration {
	if b.EndTime <= 0 {
		return 0
	}
	if d := now.Sub(time.Unix(b.EndTime, 0)); d > 0 {
		return d
	}
	return 0
}

// concourseBuildVerdict tek işin derlemelerini değerlendirir (saf; yeni önce).
func concourseBuildVerdict(builds []concourseBuild, c ConcourseJobConfig, now time.Time) (bool, string) {
	name := c.Pipeline + "/" + c.Job
	for _, b := range builds {
		st := strings.ToLower(b.Status)
		if st == "aborted" && !c.AbortedDown {
			continue
		}
		age := concourseAge(b, now)
		switch st {
		case "succeeded":
			if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
				return false, fmt.Sprintf("Concourse: %s #%s son derleme %s önce, en fazla %d sa olmalı", name, b.Name, ghAgo(age), c.MaxAgeH)
			}
			return true, fmt.Sprintf("Concourse: %s #%s başarılı, %s önce", name, b.Name, ghAgo(age))
		case "failed":
			return false, fmt.Sprintf("Concourse: %s #%s başarısız, %s önce", name, b.Name, ghAgo(age))
		case "errored":
			return false, fmt.Sprintf("Concourse: %s #%s hata verdi, %s önce", name, b.Name, ghAgo(age))
		case "aborted":
			return false, fmt.Sprintf("Concourse: %s #%s durduruldu, %s önce", name, b.Name, ghAgo(age))
		}
	}
	return false, fmt.Sprintf("Concourse: %s için biten derleme yok", name)
}

type concourseJob struct {
	Name          string          `json:"name"`
	FinishedBuild *concourseBuild `json:"finished_build"`
}

// concourseJobsVerdict boru hattındaki her işin biten son derlemesine bakar.
func concourseJobsVerdict(jobs []concourseJob, c ConcourseJobConfig, now time.Time) (bool, string) {
	var bad []string
	n, newest := 0, time.Duration(-1)
	for _, j := range jobs {
		b := j.FinishedBuild
		if b == nil {
			continue
		}
		st := strings.ToLower(b.Status)
		if st == "aborted" && !c.AbortedDown {
			continue
		}
		n++
		if a := concourseAge(*b, now); newest < 0 || a < newest {
			newest = a
		}
		if st == "failed" || st == "errored" || st == "aborted" {
			bad = append(bad, j.Name+" ("+st+")")
		}
	}
	if n == 0 {
		return false, fmt.Sprintf("Concourse: %s için biten derleme yok", c.Pipeline)
	}
	if len(bad) > 0 {
		more, nb := "", len(bad)
		if nb > 5 {
			more = fmt.Sprintf(" (+%d)", len(bad)-5)
			bad = bad[:5]
		}
		return false, fmt.Sprintf("Concourse: %s içinde %d/%d iş başarısız: %s%s", c.Pipeline, nb, n, strings.Join(bad, ", "), more)
	}
	if c.MaxAgeH > 0 && newest > time.Duration(c.MaxAgeH)*time.Hour {
		return false, fmt.Sprintf("Concourse: %s son derleme %s önce, en fazla %d sa olmalı", c.Pipeline, ghAgo(newest), c.MaxAgeH)
	}
	return true, fmt.Sprintf("Concourse: %s içinde %d iş başarılı, son derleme %s önce", c.Pipeline, n, ghAgo(newest))
}

func (concourseJobChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ConcourseJobConfig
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
	bearer := c.Token
	if c.Username != "" {
		form := url.Values{
			"grant_type": {"password"},
			"username":   {c.Username},
			"password":   {c.Token},
			"scope":      {"openid profile email federated:id groups"},
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/sky/issuer/token", strings.NewReader(form.Encode()))
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.SetBasicAuth("fly", "Zmx5")
		resp, err := client.Do(req)
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		var tok struct {
			AccessToken string `json:"access_token"`
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusBadRequest {
			return res(false, fmt.Sprintf("Concourse girişi reddedildi (HTTP %d): kullanıcı adı ve parolayı denetleyin", resp.StatusCode))
		}
		if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &tok) != nil || tok.AccessToken == "" {
			return res(false, fmt.Sprintf("Concourse belirteç alınamadı (HTTP %d)", resp.StatusCode))
		}
		bearer = tok.AccessToken
	}
	path := c.URL + "/api/v1/teams/" + url.PathEscape(c.Team) + "/pipelines/" + url.PathEscape(c.Pipeline) + "/jobs"
	if c.Job != "" {
		path += "/" + url.PathEscape(c.Job) + "/builds?limit=20"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	what := c.Pipeline
	if c.Job != "" {
		what += "/" + c.Job
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		if bearer == "" {
			return res(false, fmt.Sprintf("Concourse yetki reddi (HTTP %d): boru hattı herkese açık değil, kullanıcı adı ve parola ya da belirteç girin", resp.StatusCode))
		}
		return res(false, fmt.Sprintf("Concourse yetki reddi (HTTP %d): kimlik bilgisini ve takım üyeliğini denetleyin", resp.StatusCode))
	case resp.StatusCode == http.StatusNotFound && strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "html"):
		// Concourse kendi 404'ünü gövdesiz verir; HTML sayfa başka bir servis
		// (SAĞLAM-40b: Nexus'ta "boru hattı bulunamadı" deniyordu).
		return res(false, fmt.Sprintf("Yanıt Concourse API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	case resp.StatusCode == http.StatusNotFound:
		return res(false, fmt.Sprintf("Concourse: %s takımında %s bulunamadı", c.Team, what))
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Concourse yönlendirme döndürdü (HTTP %d): adresi ve kimlik bilgisini denetleyin", resp.StatusCode))
	}
	bad := func() Result {
		return res(false, fmt.Sprintf("Yanıt Concourse API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	if resp.StatusCode != http.StatusOK {
		return bad()
	}
	now := time.Now()
	if c.Job != "" {
		var builds *[]concourseBuild
		if json.Unmarshal(b, &builds) != nil || builds == nil {
			return bad()
		}
		up, msg := concourseBuildVerdict(*builds, c, now)
		return res(up, msg)
	}
	var jobs *[]concourseJob
	if json.Unmarshal(b, &jobs) != nil || jobs == nil {
		return bad()
	}
	up, msg := concourseJobsVerdict(*jobs, c, now)
	return res(up, msg)
}
