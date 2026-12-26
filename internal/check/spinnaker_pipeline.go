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

// Spinnaker boru hattı yürütmesi izleyicisi. Gate API'sinden
// GET /applications/<uygulama>/pipelines?limit=20&statuses=<biten durumlar>
// ile uygulamanın biten yürütmeleri okunur (limit her boru hattı için
// ayrıdır). Boru hattı adı verilirse yalnız onun en yeni biten yürütmesine,
// verilmezse her boru hattının en yeni biten yürütmesine bakılır.
// TERMINAL ve FAILED_CONTINUE çalışmıyor; CANCELED/STOPPED canceled_down
// kapalıyken geçilir (önceki yürütmeye bakılır). Süren (RUNNING, NOT_STARTED,
// PAUSED, SUSPENDED, BUFFERED) yürütmeler istenmez. max_age_h > 0 ise en yeni
// biten yürütme o kadar saatten eskiyse bayat. Kimlik: kullanıcı adı + parola
// (Basic) ya da erişim belirteci (Bearer); kimliksiz Gate için boş. Yalnız
// okunur; yönlendirme izlenmez (oturum açma sayfasına yönlendirme = kimlik).

type SpinnakerPipelineConfig struct {
	URL          string `json:"url"`
	Application  string `json:"application"`
	Pipeline     string `json:"pipeline,omitempty"`
	Username     string `json:"username,omitempty"`
	Token        string `json:"token,omitempty"`
	MaxAgeH      int    `json:"max_age_h"`
	CanceledDown bool   `json:"canceled_down"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type spinnakerPipelineChecker struct{}

func init() { Register("spinnaker_pipeline", spinnakerPipelineChecker{}) }

var (
	spinnakerAppRe  = regexp.MustCompile(`^[A-Za-z0-9_.\-]{1,255}$`)
	spinnakerDeckRe = regexp.MustCompile(`^/?applications/([^/?]+)`)
)

func (spinnakerPipelineChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c SpinnakerPipelineConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimSpace(c.URL)
	if c.URL == "" {
		return nil, invalid("Spinnaker Gate adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Spinnaker Gate adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.User != nil {
		return nil, invalid("Spinnaker Gate adresinde sorgu ya da kimlik olmamalı")
	}
	// Deck'ten yapıştırılan .../#/applications/<uygulama>/executions adresi:
	// uygulama adı alınır, parça atılır.
	if u.Fragment != "" {
		m := spinnakerDeckRe.FindStringSubmatch(u.Fragment)
		if m == nil {
			return nil, invalid("Spinnaker Gate adresinde sorgu ya da kimlik olmamalı")
		}
		if strings.TrimSpace(c.Application) == "" {
			c.Application = m[1]
		}
		u.Fragment = ""
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	c.URL = u.String()
	c.Application = strings.TrimSpace(c.Application)
	if c.Application == "" {
		return nil, invalid("Spinnaker uygulama adı gerekli")
	}
	if !spinnakerAppRe.MatchString(c.Application) {
		return nil, invalid("Spinnaker uygulama adı yalnız harf, rakam, nokta, tire ve alt çizgi içerebilir")
	}
	c.Pipeline = strings.TrimSpace(c.Pipeline)
	if len(c.Pipeline) > 255 || strings.ContainsAny(c.Pipeline, "\r\n\t") {
		return nil, invalid("Spinnaker boru hattı adı geçersiz")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 4000 || strings.ContainsAny(c.Token, "\r\n") || (c.Username == "" && strings.ContainsAny(c.Token, " \t")) {
		return nil, invalid("Spinnaker parolası ya da erişim belirteci geçersiz")
	}
	if c.Username != "" && c.Token == "" {
		return nil, invalid("Kullanıcı adı girildiyse parola da gerekli")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (spinnakerPipelineChecker) Target(raw json.RawMessage) string {
	var c SpinnakerPipelineConfig
	json.Unmarshal(raw, &c)
	t := c.URL + "/applications/" + c.Application
	if c.Pipeline != "" {
		t += " (" + c.Pipeline + ")"
	}
	return t
}

type spinnakerExec struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	BuildTime int64  `json:"buildTime"`
	StartTime int64  `json:"startTime"`
	EndTime   int64  `json:"endTime"`
	Stages    []struct {
		Name    string `json:"name"`
		Status  string `json:"status"`
		Context struct {
			Exception struct {
				Details struct {
					Error  string   `json:"error"`
					Errors []string `json:"errors"`
				} `json:"details"`
			} `json:"exception"`
			// Check Preconditions aşamasının tutmayan koşul iletisi
			// (Gate 2025.4.0: context.context.failureMessage).
			Context struct {
				FailureMessage string `json:"failureMessage"`
			} `json:"context"`
		} `json:"context"`
	} `json:"stages"`
}

func (e spinnakerExec) when() int64 {
	for _, t := range []int64{e.EndTime, e.StartTime, e.BuildTime} {
		if t > 0 {
			return t
		}
	}
	return 0
}

// cause başarısız ilk aşamanın adı ve varsa hata iletisinin ilk satırı.
func (e spinnakerExec) cause() string {
	for _, s := range e.Stages {
		if st := strings.ToUpper(s.Status); st != "TERMINAL" && st != "FAILED_CONTINUE" {
			continue
		}
		d := s.Context.Exception.Details
		msg := d.Error
		if len(d.Errors) > 0 && strings.TrimSpace(d.Errors[0]) != "" {
			msg = d.Errors[0]
		}
		if strings.TrimSpace(msg) == "" {
			msg = s.Context.Context.FailureMessage
		}
		msg = strings.TrimSpace(strings.SplitN(strings.TrimSpace(msg), "\n", 2)[0])
		if msg == "" {
			return s.Name
		}
		return s.Name + ": " + truncate(msg, 160)
	}
	return ""
}

const spinnakerStatuses = "SUCCEEDED,TERMINAL,FAILED_CONTINUE,CANCELED,STOPPED"

// spinnakerVerdict yürütmeleri değerlendirir (saf). Sıra önemsiz: zamana göre
// yeni önce sıralanır. detail nil değilse iletiye girecek başarısız yürütmenin
// ayrıntısını getirir: liste ucu expand=false ile aşama bağlamını boş döndürür
// (Gate 2025.4.0 ile ölçüldü), hata iletisi yalnız tek yürütme ucunda var.
func spinnakerVerdict(execs []spinnakerExec, c SpinnakerPipelineConfig, now time.Time, detail func(spinnakerExec) spinnakerExec) (bool, string) {
	// Boru hattı başına yürütmeler, yeni önce.
	by := map[string][]spinnakerExec{}
	var order []string
	for _, e := range execs {
		if c.Pipeline != "" && e.Name != c.Pipeline {
			continue
		}
		if _, ok := by[e.Name]; !ok {
			order = append(order, e.Name)
		}
		by[e.Name] = append(by[e.Name], e)
	}
	ago := func(ms int64) string {
		if ms <= 0 {
			return ghAgo(0)
		}
		d := now.Sub(time.UnixMilli(ms))
		if d < 0 {
			d = 0
		}
		return ghAgo(d)
	}
	var newest int64
	var newestName string
	var bad []string
	var firstBad string
	seen := 0
	for _, name := range order {
		list := by[name]
		// yeni önce (ekleme sıralaması küçük listede yeterli)
		for i := 1; i < len(list); i++ {
			for j := i; j > 0 && list[j].when() > list[j-1].when(); j-- {
				list[j], list[j-1] = list[j-1], list[j]
			}
		}
		for _, e := range list {
			st := strings.ToUpper(e.Status)
			if (st == "CANCELED" || st == "STOPPED") && !c.CanceledDown {
				continue
			}
			if st != "SUCCEEDED" && st != "TERMINAL" && st != "FAILED_CONTINUE" && st != "CANCELED" && st != "STOPPED" {
				continue
			}
			seen++
			if e.when() > newest {
				newest, newestName = e.when(), name
			}
			if st == "SUCCEEDED" {
				break
			}
			if firstBad == "" {
				// Kontrol başına en çok bir ek istek: yalnız ilk başarısız yürütme.
				if detail != nil && st != "CANCELED" && st != "STOPPED" {
					e = detail(e)
				}
				switch {
				case st == "CANCELED" || st == "STOPPED":
					firstBad = fmt.Sprintf("Spinnaker: %s iptal edildi, %s önce", name, ago(e.when()))
				case e.cause() != "":
					firstBad = fmt.Sprintf("Spinnaker: %s başarısız (%s), %s önce", name, e.cause(), ago(e.when()))
				default:
					firstBad = fmt.Sprintf("Spinnaker: %s başarısız, %s önce", name, ago(e.when()))
				}
			}
			bad = append(bad, name)
			break
		}
	}
	if seen == 0 {
		if c.Pipeline != "" {
			return false, fmt.Sprintf("Spinnaker: %s için biten yürütme yok", c.Pipeline)
		}
		return false, fmt.Sprintf("Spinnaker: %s uygulamasında biten yürütme yok", c.Application)
	}
	if len(bad) == 1 {
		return false, firstBad
	}
	if len(bad) > 1 {
		shown := bad
		if len(shown) > 5 {
			shown = shown[:5]
		}
		return false, fmt.Sprintf("Spinnaker: %d boru hattı başarısız: %s", len(bad), strings.Join(shown, ", "))
	}
	if c.MaxAgeH > 0 && newest > 0 && now.Sub(time.UnixMilli(newest)) > time.Duration(c.MaxAgeH)*time.Hour {
		return false, fmt.Sprintf("Spinnaker: %s son yürütme %s önce, en fazla %d sa olmalı", newestName, ago(newest), c.MaxAgeH)
	}
	if c.Pipeline != "" {
		return true, fmt.Sprintf("Spinnaker: %s başarılı, %s önce", c.Pipeline, ago(newest))
	}
	return true, fmt.Sprintf("Spinnaker: %d boru hattı başarılı, en yenisi %s önce", len(order), ago(newest))
}

func (spinnakerPipelineChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c SpinnakerPipelineConfig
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
	q := url.Values{"limit": {"20"}, "statuses": {spinnakerStatuses}, "expand": {"false"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/applications/"+url.PathEscape(c.Application)+"/pipelines?"+q.Encode(), nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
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
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		if c.Token == "" {
			return res(false, fmt.Sprintf("Spinnaker yetki reddi (HTTP %d): kullanıcı adı ve parola ya da erişim belirteci girin", resp.StatusCode))
		}
		return res(false, fmt.Sprintf("Spinnaker yetki reddi (HTTP %d): kimlik bilgisini ve uygulamayı görme iznini denetleyin", resp.StatusCode))
	case resp.StatusCode == http.StatusNotFound:
		return res(false, fmt.Sprintf("Spinnaker: %s uygulaması ya da Gate adresi bulunamadı", c.Application))
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return res(false, fmt.Sprintf("Spinnaker yönlendirme döndürdü (HTTP %d): Deck değil Gate adresini girin, kimlik bilgisini denetleyin", resp.StatusCode))
	}
	var execs []spinnakerExec
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(strings.TrimSpace(string(b)), "[") || json.Unmarshal(b, &execs) != nil {
		return res(false, fmt.Sprintf("Yanıt Spinnaker Gate API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
	}
	detail := func(e spinnakerExec) spinnakerExec {
		if e.ID == "" || strings.ContainsAny(e.ID, "/?#%") {
			return e
		}
		dreq, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/pipelines/"+url.PathEscape(e.ID), nil)
		if err != nil {
			return e
		}
		dreq.Header = req.Header.Clone()
		dresp, err := client.Do(dreq)
		if err != nil {
			return e
		}
		db, _ := io.ReadAll(io.LimitReader(dresp.Body, 16<<20))
		dresp.Body.Close()
		var full spinnakerExec
		if dresp.StatusCode != http.StatusOK || json.Unmarshal(db, &full) != nil || len(full.Stages) == 0 {
			return e
		}
		e.Stages = full.Stages
		return e
	}
	up, msg := spinnakerVerdict(execs, c, time.Now(), detail)
	return res(up, msg)
}
