package check

import (
	"context"
	"crypto/md5"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// UrBackup izleyicisi. Web arayüzünün JSON ucu (<adres>/x?a=...) kullanılır:
// önce kimliksiz a=login denenir (anonim erişim açıksa yeter), olmazsa
// a=salt ile oturum + tuz alınır, parola özeti (md5(rnd + md5(tuz+parola)),
// pbkdf2_rounds varsa araya PBKDF2-SHA256) a=login ile gönderilir. Sonra
// a=status istemci listesi okunur: son dosya yedeği (lastbackup) max_age_h
// saatten eski ya da hiç yoksa bayat, file_ok false ise hatalı; check_images
// açıksa görüntü yedeği (lastbackup_image, image_ok) de aynı ölçüyle bakılır.
// Silinmeyi bekleyen istemci sayılmaz. Sorunlu istemci sayısı max_stale
// sınırını aşarsa down, ilk 5 ad iletide. clients (virgülle, sonda * önek)
// istemci adına süzer. Yalnız okuma; yönlendirme izlenmez, parola iletiye
// girmez.

type UrBackupConfig struct {
	URL         string `json:"url"`
	Username    string `json:"username,omitempty"`
	Password    string `json:"password,omitempty"`
	Clients     string `json:"clients,omitempty"`
	MaxAgeH     int    `json:"max_age_h"`
	MaxStale    int    `json:"max_stale"`
	CheckImages bool   `json:"check_images,omitempty"`
	IgnoreTLS   bool   `json:"ignore_tls"`
}

type urbackupChecker struct{}

func init() { Register("urbackup", urbackupChecker{}) }

// urbackupNow testte sabitlenir.
var urbackupNow = time.Now

func (urbackupChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c UrBackupConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("UrBackup adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("UrBackup adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	path := strings.TrimRight(u.Path, "/")
	for _, s := range []string{"/x", "/index.htm", "/index.html"} {
		path = strings.TrimRight(strings.TrimSuffix(path, s), "/")
	}
	u.Path, u.RawPath = path, ""
	c.URL = u.String()
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 200 || strings.ContainsAny(c.Username, "\r\n") {
		return nil, invalid("UrBackup kullanıcı adı geçersiz")
	}
	if len(c.Password) > 1024 || strings.ContainsAny(c.Password, "\r\n") {
		return nil, invalid("UrBackup parolası geçersiz")
	}
	parts := argocdList(c.Clients)
	if len(parts) > 100 || len(strings.Join(parts, ",")) > 4000 {
		return nil, invalid("UrBackup istemci süzgeci çok uzun")
	}
	c.Clients = strings.Join(parts, ",")
	if c.MaxAgeH == 0 {
		c.MaxAgeH = 26
	}
	if c.MaxAgeH < 1 || c.MaxAgeH > 8760 {
		return nil, invalid("En çok yaş 1-8760 saat olmalı")
	}
	if c.MaxStale < 0 || c.MaxStale > 100000 {
		return nil, invalid("En çok sorunlu istemci 0-100000 olmalı")
	}
	return encode(c), nil
}

func (urbackupChecker) Target(raw json.RawMessage) string {
	var c UrBackupConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

const urbackupUnreadable = "UrBackup yanıtı okunamadı: adres UrBackup sunucusu değil olabilir"

// urbackupHash parola özetini UrBackup web arayüzünün yaptığı gibi üretir.
func urbackupHash(salt, rnd, password string, rounds int) string {
	sum := md5.Sum([]byte(salt + password))
	h := hex.EncodeToString(sum[:])
	if rounds > 0 {
		if k, err := pbkdf2.Key(sha256.New, string(sum[:]), []byte(salt), rounds, 32); err == nil {
			h = hex.EncodeToString(k)
		}
	}
	final := md5.Sum([]byte(rnd + h))
	return hex.EncodeToString(final[:])
}

// urbackupBool UrBackup'ın bool alanlarını (true/false ya da 0/1) okur.
type urbackupBool bool

func (b *urbackupBool) UnmarshalJSON(d []byte) error {
	s := strings.Trim(string(d), `"`)
	*b = urbackupBool(s == "true" || s == "1")
	return nil
}

type urbackupClient struct {
	Name            string          `json:"name"`
	LastBackup      float64         `json:"lastbackup"`
	LastBackupImage float64         `json:"lastbackup_image"`
	FileOK          urbackupBool    `json:"file_ok"`
	ImageOK         urbackupBool    `json:"image_ok"`
	DeletePending   json.RawMessage `json:"delete_pending"`
}

// urbackupVerdict istemci listesini değerlendirir (saf).
func urbackupVerdict(c UrBackupConfig, now time.Time, list []urbackupClient) (ok bool, total, stale, failed int, msg string) {
	var names []string
	if c.Clients != "" {
		names = strings.Split(c.Clients, ",")
	}
	var bad []string
	limit := now.Add(-time.Duration(c.MaxAgeH) * time.Hour).Unix()
	old := func(ts float64) bool { return ts <= 0 || int64(ts) < limit }
	for _, cl := range list {
		if dp := strings.Trim(string(cl.DeletePending), `"`); dp == "1" || dp == "true" {
			continue
		}
		if names != nil && !netbirdMatch(names, cl.Name) {
			continue
		}
		total++
		switch {
		case old(cl.LastBackup) || (c.CheckImages && old(cl.LastBackupImage)):
			stale++
			bad = append(bad, truncate(cl.Name, 80))
		case !bool(cl.FileOK) || (c.CheckImages && !bool(cl.ImageOK)):
			failed++
			bad = append(bad, truncate(cl.Name, 80))
		}
	}
	if total == 0 {
		if c.Clients != "" {
			return false, 0, 0, 0, "UrBackup: süzgece uyan istemci yok"
		}
		return false, 0, 0, 0, "UrBackup: izlenen istemci yok"
	}
	if len(bad) > c.MaxStale {
		if len(bad) > 5 {
			bad = bad[:5]
		}
		return false, total, stale, failed, fmt.Sprintf("UrBackup: %d istemci bayat, %d istemci hatalı: %s", stale, failed, strings.Join(bad, ", "))
	}
	return true, total, stale, failed, ""
}

func (urbackupChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c UrBackupConfig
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
	ses := ""
	// call a=<action> ucuna form gövdesiyle POST atar, JSON'u out'a çözer.
	call := func(action string, form url.Values, out any) string {
		if ses != "" {
			form.Set("ses", ses)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/x?a="+action, strings.NewReader(form.Encode()))
		if err != nil {
			return describeErr(ctx, err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", "application/json")
		r, err := client.Do(req)
		if err != nil {
			return describeErr(ctx, err)
		}
		defer r.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(r.Body, 16<<20))
		if r.StatusCode >= 300 && r.StatusCode < 400 {
			return fmt.Sprintf("UrBackup yönlendirdi (HTTP %d): adresi denetleyin", r.StatusCode)
		}
		if r.StatusCode != http.StatusOK {
			return fmt.Sprintf("UrBackup yanıtı HTTP %d", r.StatusCode)
		}
		if json.Unmarshal(body, out) != nil {
			return urbackupUnreadable
		}
		return ""
	}
	start := time.Now()
	fail := func(m string) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: m}
	}
	var login struct {
		Success bool   `json:"success"`
		Session string `json:"session"`
	}
	if m := call("login", url.Values{}, &login); m != "" {
		return fail(m)
	}
	if login.Success {
		ses = login.Session
	} else {
		if c.Username == "" {
			return fail("UrBackup anonim erişime kapalı: kullanıcı adı ve parola girin")
		}
		var salt struct {
			Ses    string `json:"ses"`
			Salt   string `json:"salt"`
			Rnd    string `json:"rnd"`
			Rounds int    `json:"pbkdf2_rounds"`
			Error  int    `json:"error"`
		}
		if m := call("salt", url.Values{"username": {c.Username}}, &salt); m != "" {
			return fail(m)
		}
		if salt.Ses == "" || salt.Salt == "" {
			return fail("UrBackup kullanıcıyı tanımadı: kullanıcı adını denetleyin")
		}
		ses = salt.Ses
		form := url.Values{"username": {c.Username}, "password": {urbackupHash(salt.Salt, salt.Rnd, c.Password, salt.Rounds)}}
		if m := call("login", form, &login); m != "" {
			return fail(m)
		}
		if !login.Success {
			return fail("UrBackup girişi reddetti: kullanıcı adı ya da parola yanlış")
		}
	}
	var st struct {
		Status []urbackupClient `json:"status"`
	}
	if m := call("status", url.Values{}, &st); m != "" {
		return fail(m)
	}
	ping := time.Since(start).Milliseconds()
	if st.Status == nil {
		return Result{Up: false, PingMs: ping, Message: "UrBackup durum listesi okunamadı: kullanıcının durum görme yetkisi olmayabilir"}
	}
	ok, total, stale, failed, m := urbackupVerdict(c, urbackupNow(), st.Status)
	if !ok {
		return Result{Up: false, PingMs: ping, Message: m}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("UrBackup: %d istemci, %d bayat, %d hatalı", total, stale, failed)}
}
