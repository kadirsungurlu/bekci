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

// Drone CI derleme sonucu izleyicisi. GET /api/repos/{sahip}/{ad}/builds ile
// deponun son derlemeleri okunur (yeni önce). Çekme isteği derlemeleri
// sayılmaz (dalın sonucu değildir); dal verilirse yalnız hedefi o dal olan
// derlemeler. Biten ilk derleme değerlendirilir: failure/error çalışmıyor;
// killed_down açıkken durdurulan (killed) de hata, kapalıyken geçilir.
// max_age_h > 0 ise son derleme o kadar saatten eskiyse bayat. Belirteç
// isteğe bağlı (herkese açık depo). Yalnız okunur; yönlendirme izlenmez.
// Woodpecker Drone'dan çatallandı ama API'si ayrıştı (depo kimliği,
// pipelines); ortak kod yok, değerlendirme kuralları aynı.

type DroneBuildConfig struct {
	URL        string `json:"url"`
	Repo       string `json:"repo"` // sahip/ad
	Branch     string `json:"branch,omitempty"`
	Token      string `json:"token,omitempty"`
	MaxAgeH    int    `json:"max_age_h"`
	KilledDown bool   `json:"killed_down"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

// CI sonuç listelerinde sayfa boyu ve en çok bakılan sayfa.
const (
	ciPageSize = 50
	ciMaxPages = 4
)

type droneBuildChecker struct{}

func init() { Register("drone_build", droneBuildChecker{}) }

var droneRepoRe = regexp.MustCompile(`^[A-Za-z0-9_.\-]{1,100}/[A-Za-z0-9_.\-]{1,100}$`)

func (droneBuildChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c DroneBuildConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Drone sunucu adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Drone sunucu adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Drone sunucu adresinde sorgu ya da kimlik olmamalı")
	}
	r := strings.TrimSpace(c.Repo)
	// Drone arayüzünden kopyalanan https://drone/sahip/ad[/12] adresi de
	// kabul edilir: yolun ilk iki parçası alınır.
	if strings.Contains(r, "://") {
		if ru, err := url.Parse(r); err == nil {
			r = ru.Path
		}
		parts := strings.Split(strings.Trim(r, "/"), "/")
		if len(parts) > 2 {
			parts = parts[:2]
		}
		r = strings.Join(parts, "/")
	}
	r = strings.Trim(strings.TrimSuffix(strings.Trim(r, "/"), ".git"), "/")
	if r == "" {
		return nil, invalid("Depo adı gerekli (sahip/ad)")
	}
	if !droneRepoRe.MatchString(r) || strings.Contains(r, "..") {
		return nil, invalid("Depo adı sahip/ad biçiminde olmalı")
	}
	c.Repo = r
	// Sunucu alanına yapıştırılan depo sayfası (https://drone/sahip/ad/12) köke iner.
	if i := strings.Index(u.Path+"/", "/"+r+"/"); i >= 0 {
		u.Path, u.RawPath = u.Path[:i], ""
		c.URL = strings.TrimRight(u.String(), "/")
	}
	c.Branch = strings.TrimSpace(c.Branch)
	if len(c.Branch) > 255 || strings.ContainsAny(c.Branch, " \r\n\t") {
		return nil, invalid("Dal adı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 1000 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Drone erişim belirteci geçersiz")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("En fazla yaş 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (droneBuildChecker) Target(raw json.RawMessage) string {
	var c DroneBuildConfig
	json.Unmarshal(raw, &c)
	h := c.URL
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		h = u.Host
	}
	return h + "/" + c.Repo
}

type droneBuild struct {
	Number   int64  `json:"number"`
	Status   string `json:"status"` // success, failure, error, killed, running, pending, blocked, declined, skipped, waiting_on_dependencies
	Event    string `json:"event"`
	Target   string `json:"target"` // push: dal; çekme isteği: hedef dal
	Finished int64  `json:"finished"`
	Message  string `json:"message"`
}

// droneBuildVerdict derlemeleri değerlendirir (saf; yeni önce).
func droneBuildVerdict(bs []droneBuild, c DroneBuildConfig, now time.Time) (bool, string) {
	up, msg, _ := droneBuildEval(bs, c, now)
	return up, msg
}

// droneBuildEval ayrıca biten bir kayıt bulunup bulunmadığını döndürür.
func droneBuildEval(bs []droneBuild, c DroneBuildConfig, now time.Time) (up bool, msg string, found bool) {
	name := c.Repo
	if c.Branch != "" {
		name += " (" + c.Branch + ")"
	}
	for _, b := range bs {
		if strings.HasPrefix(b.Event, "pull_request") {
			continue
		}
		if c.Branch != "" && b.Target != c.Branch {
			continue
		}
		st := strings.ToLower(b.Status)
		bad := false
		switch st {
		case "success":
		case "failure", "error":
			bad = true
		case "killed":
			if !c.KilledDown {
				continue
			}
			bad = true
		default: // süren, bekleyen, onay bekleyen, reddedilen, atlanan
			continue
		}
		var age time.Duration
		if b.Finished > 0 {
			if age = now.Sub(time.Unix(b.Finished, 0)); age < 0 {
				age = 0
			}
		}
		if bad {
			msg := strings.TrimSpace(strings.SplitN(b.Message, "\n", 2)[0])
			if len([]rune(msg)) > 100 {
				msg = string([]rune(msg)[:100]) + "..."
			}
			if msg == "" {
				return false, fmt.Sprintf("Drone: %s #%d başarısız: %s, %s önce", name, b.Number, st, ghAgo(age)), true
			}
			return false, fmt.Sprintf("Drone: %s #%d başarısız: %s, %s önce: %s", name, b.Number, st, ghAgo(age), msg), true
		}
		if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("Drone: %s #%d son derleme %s önce, en fazla %d sa olmalı", name, b.Number, ghAgo(age), c.MaxAgeH), true
		}
		return true, fmt.Sprintf("Drone: %s #%d sonuç %s, %s önce", name, b.Number, st, ghAgo(age)), true
	}
	return false, fmt.Sprintf("Drone: %s için biten derleme yok", name), false
}

func (droneBuildChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c DroneBuildConfig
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
	// İlk sayfa yalnız çekme isteği ya da süren işlerle doluysa eskilere bakılır.
	var all []droneBuild
	for page := 1; ; page++ {
		q := url.Values{"page": {strconv.Itoa(page)}, "per_page": {strconv.Itoa(ciPageSize)}}
		if c.Branch != "" {
			q.Set("branch", c.Branch)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/repos/"+c.Repo+"/builds?"+q.Encode(), nil)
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
		case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
			if c.Token == "" {
				return res(false, fmt.Sprintf("Drone yetki reddi (HTTP %d): depo özel, adı yanlış ya da Drone'da etkin değil (özelse erişim belirteci girin)", resp.StatusCode))
			}
			return res(false, fmt.Sprintf("Drone yetki reddi (HTTP %d): erişim belirtecini ve depo erişimini denetleyin", resp.StatusCode))
		case resp.StatusCode == http.StatusNotFound:
			// Drone gizli depoyu yetkisiz isteğe de 404 ile gizler.
			if c.Token == "" {
				return res(false, "Drone: depo bulunamadı, Drone'da etkin değil ya da özel (erişim belirteci girin)")
			}
			return res(false, "Drone: depo bulunamadı ya da Drone'da etkin değil")
		case resp.StatusCode >= 300 && resp.StatusCode < 400:
			return res(false, fmt.Sprintf("Drone yönlendirme döndürdü (HTTP %d): adresi denetleyin", resp.StatusCode))
		}
		var bs []droneBuild
		if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &bs) != nil {
			return res(false, fmt.Sprintf("Yanıt Drone API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
		}
		all = append(all, bs...)
		up, msg, found := droneBuildEval(all, c, time.Now())
		if found || len(bs) < ciPageSize || page == ciMaxPages {
			return res(up, msg)
		}
	}
}
