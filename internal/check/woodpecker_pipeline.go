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
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Woodpecker boru hattı sonucu izleyicisi. Depo adı (sahip/ad)
// GET /api/repos/lookup/{sahip}/{ad} ile kimliğe çevrilir, sonra
// GET /api/repos/{kimlik}/pipelines ile son boru hatları okunur (yeni önce).
// Çekme isteği boru hatları sayılmaz (dalın sonucu değildir); dal verilirse
// yalnız o dal. Biten ilk boru hattı değerlendirilir: failure/error
// çalışmıyor; killed_down açıkken durdurulan (killed) de hata, kapalıyken
// geçilir. max_age_h > 0 ise son boru hattı o kadar saatten eskiyse bayat.
// Belirteç isteğe bağlı (herkese açık depo). Yalnız okunur; yönlendirme
// izlenmez.

type WoodpeckerPipelineConfig struct {
	URL        string `json:"url"`
	Repo       string `json:"repo"` // sahip/ad
	Branch     string `json:"branch,omitempty"`
	Token      string `json:"token,omitempty"`
	MaxAgeH    int    `json:"max_age_h"`
	KilledDown bool   `json:"killed_down"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type woodpeckerPipelineChecker struct{}

func init() { Register("woodpecker_pipeline", woodpeckerPipelineChecker{}) }

var wpRepoRe = regexp.MustCompile(`^[A-Za-z0-9_.\-]{1,100}(/[A-Za-z0-9_.\-]{1,100}){1,5}$`)

var (
	wpUIRepoRe  = regexp.MustCompile(`(?:^|/)repos/\d+(?:/|$)`)
	forgePageRe = regexp.MustCompile(`^([^/]+/[^/]+)/(?:src/(?:branch|commit|tag)|tree|blob|commits?|pulls?|issues)/`)
)

func (woodpeckerPipelineChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c WoodpeckerPipelineConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Woodpecker sunucu adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Woodpecker sunucu adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Woodpecker sunucu adresinde sorgu ya da kimlik olmamalı")
	}
	c.URL = woodpeckerRoot(c.URL)
	r := strings.TrimSpace(c.Repo)
	// sahip/ad ya da tam depo adresi (https://forge/sahip/ad) beklenir; depo
	// içindeki sayfanın (dal, kayıt, istek) adresi depoya indirilir. Woodpecker
	// arayüzündeki .../repos/<kimlik> adresinde ad yok: açık hata verilir.
	if strings.Contains(r, "://") {
		if ru, err := url.Parse(r); err == nil {
			r = ru.Path
		}
		if wpUIRepoRe.MatchString(r) {
			return nil, invalid("Woodpecker sayfa adresinde depo adı yok: depoyu sahip/ad olarak yazın")
		}
		r = strings.TrimLeft(r, "/")
		if i := strings.Index(r, "/-/"); i > 0 {
			r = r[:i]
		} else if m := forgePageRe.FindStringSubmatch(r); m != nil {
			r = m[1]
		}
	}
	r = strings.Trim(strings.TrimSuffix(strings.Trim(r, "/"), ".git"), "/")
	if r == "" {
		return nil, invalid("Depo adı gerekli (sahip/ad)")
	}
	if !wpRepoRe.MatchString(r) || strings.Contains(r, "..") {
		return nil, invalid("Depo adı sahip/ad biçiminde olmalı")
	}
	c.Repo = r
	c.Branch = strings.TrimSpace(c.Branch)
	if len(c.Branch) > 255 || strings.ContainsAny(c.Branch, " \r\n\t") {
		return nil, invalid("Dal adı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 1000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Woodpecker erişim belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (woodpeckerPipelineChecker) Target(raw json.RawMessage) string {
	var c WoodpeckerPipelineConfig
	json.Unmarshal(raw, &c)
	h := c.URL
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		h = u.Host
	}
	return h + "/" + c.Repo
}

type wpPipeline struct {
	Number   int64  `json:"number"`
	Status   string `json:"status"` // success, failure, error, killed, running, pending, blocked, declined, skipped
	Event    string `json:"event"`
	Branch   string `json:"branch"`
	Finished int64  `json:"finished"` // unix saniye
	Message  string `json:"message"`
	Cancel   struct {
		SupersededBy int64 `json:"superseded_by"` // yeni gönderim gelince sunucu kendisi durdurdu
	} `json:"cancel_info"`
}

// woodpeckerPipelineVerdict boru hatlarını değerlendirir (saf; yeni önce).
func woodpeckerPipelineVerdict(ps []wpPipeline, c WoodpeckerPipelineConfig, now time.Time) (bool, string) {
	up, msg, _ := woodpeckerPipelineEval(ps, c, now)
	return up, msg
}

// woodpeckerPipelineEval ayrıca biten bir kayıt bulunup bulunmadığını döndürür.
func woodpeckerPipelineEval(ps []wpPipeline, c WoodpeckerPipelineConfig, now time.Time) (up bool, msg string, found bool) {
	name := c.Repo
	if c.Branch != "" {
		name += " (" + c.Branch + ")"
	}
	for _, p := range ps {
		if strings.HasPrefix(p.Event, "pull_request") {
			continue
		}
		if c.Branch != "" && p.Branch != c.Branch {
			continue
		}
		st := strings.ToLower(p.Status)
		bad := false
		switch st {
		case "success":
		case "failure", "error":
			bad = true
		case "killed":
			if !c.KilledDown || p.Cancel.SupersededBy > 0 {
				continue
			}
			bad = true
		default: // süren, bekleyen, onay bekleyen, atlanan
			continue
		}
		var age time.Duration
		if p.Finished > 0 {
			if age = now.Sub(time.Unix(p.Finished, 0)); age < 0 {
				age = 0
			}
		}
		if bad {
			msg := strings.TrimSpace(strings.SplitN(p.Message, "\n", 2)[0])
			if len([]rune(msg)) > 100 {
				msg = string([]rune(msg)[:100]) + "..."
			}
			if msg == "" {
				return false, fmt.Sprintf("Woodpecker: %s #%d başarısız: %s, %s önce", name, p.Number, st, ghAgo(age)), true
			}
			return false, fmt.Sprintf("Woodpecker: %s #%d başarısız: %s, %s önce: %s", name, p.Number, st, ghAgo(age), msg), true
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Woodpecker: %s #%d son boru hattı %s önce, en fazla %d sa olmalı", name, p.Number, ghAgo(age), c.MaxAgeH), true
		}
		return true, fmt.Sprintf("Woodpecker: %s #%d sonuç %s, %s önce", name, p.Number, st, ghAgo(age)), true
	}
	return false, fmt.Sprintf("Woodpecker: %s için biten boru hattı yok", name), false
}

func (woodpeckerPipelineChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c WoodpeckerPipelineConfig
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
	get := func(path string, out any) (string, bool) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return describeErr(ctx, err), false
		}
		req.Header.Set("Accept", "application/json")
		if c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return describeErr(ctx, err), false
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		switch {
		case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
			if c.Token == "" {
				return fmt.Sprintf("Woodpecker yetki reddi (HTTP %d): depo özel, adı yanlış ya da Woodpecker'da etkin değil (özelse erişim belirteci girin)", resp.StatusCode), false
			}
			return fmt.Sprintf("Woodpecker yetki reddi (HTTP %d): erişim belirtecini ve depo erişimini denetleyin", resp.StatusCode), false
		case resp.StatusCode == http.StatusNotFound:
			return "Woodpecker: depo bulunamadı ya da Woodpecker'da etkin değil", false
		case resp.StatusCode >= 300 && resp.StatusCode < 400:
			return fmt.Sprintf("Woodpecker yönlendirme döndürdü (HTTP %d): adresi denetleyin", resp.StatusCode), false
		}
		if resp.StatusCode != http.StatusOK || json.Unmarshal(b, out) != nil {
			return fmt.Sprintf("Yanıt Woodpecker API'si gibi görünmüyor (HTTP %d)", resp.StatusCode), false
		}
		return "", true
	}
	var repo struct {
		ID *int64 `json:"id"`
	}
	if m, ok := get("/api/repos/lookup/"+c.Repo, &repo); !ok {
		return res(false, m)
	}
	if repo.ID == nil {
		return res(false, fmt.Sprintf("Yanıt Woodpecker API'si gibi görünmüyor (HTTP %d)", http.StatusOK))
	}
	// İlk sayfa yalnız çekme isteği ya da süren işlerle doluysa eskilere bakılır.
	var ps []wpPipeline
	for page := 1; ; page++ {
		q := url.Values{"page": {strconv.Itoa(page)}, "perPage": {strconv.Itoa(ciPageSize)}, "per_page": {strconv.Itoa(ciPageSize)}}
		if c.Branch != "" {
			q.Set("branch", c.Branch)
		}
		var part []wpPipeline
		if m, ok := get("/api/repos/"+strconv.FormatInt(*repo.ID, 10)+"/pipelines?"+q.Encode(), &part); !ok {
			return res(false, m)
		}
		ps = append(ps, part...)
		up, msg, found := woodpeckerPipelineEval(ps, c, time.Now())
		if found || len(part) < ciPageSize || page == ciMaxPages {
			return res(up, msg)
		}
	}
}
