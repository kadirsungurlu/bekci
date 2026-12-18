package kanal

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

func init() { Register("nextcloudtalk", nextcloudTalk{}) }

type nextcloudTalkConfig struct {
	ServerURL string `json:"server_url"`
	Room      string `json:"room"`
	Secret    string `json:"secret"`
}

var nextcloudRoom = regexp.MustCompile(`^[A-Za-z0-9]{4,64}$`)

type nextcloudTalk struct{}

func (nextcloudTalk) Secrets() []string { return []string{"secret"} }

func (nextcloudTalk) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c nextcloudTalkConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.ServerURL = strings.TrimRight(strings.TrimSpace(c.ServerURL), "/")
	c.Room = strings.TrimSpace(c.Room)
	// Sohbet bağlantısı (https://bulut/call/<oda>) yapıştırılırsa sunucu ve oda ondan alınır.
	if u, err := url.Parse(c.ServerURL); err == nil {
		if i := strings.Index(u.Path, "/call/"); i >= 0 {
			if c.Room == "" {
				c.Room = strings.Trim(u.Path[i+len("/call/"):], "/")
			}
			u.Path = strings.TrimSuffix(strings.TrimSuffix(u.Path[:i], "/index.php"), "/")
			u.RawQuery, u.Fragment = "", ""
			c.ServerURL = u.String()
		}
	}
	if err := validURL("Nextcloud adresi", c.ServerURL); err != nil {
		return nil, err
	}
	if !nextcloudRoom.MatchString(c.Room) {
		return nil, invalid("Oda belirteci geçersiz (sohbet bağlantısındaki /call/ sonrası)")
	}
	c.Secret = strings.TrimSpace(c.Secret)
	if len(c.Secret) < 40 || len(c.Secret) > 128 {
		return nil, invalid("Bot sırrı 40-128 karakter olmalı")
	}
	return encode(c), nil
}

// nextcloudSign Talk bot imzası: HMAC-SHA256(sır, rastgele + ileti), onaltılık.
func nextcloudSign(secret, random, message string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(random + message))
	return hex.EncodeToString(m.Sum(nil))
}

func (nextcloudTalk) Send(ctx context.Context, raw json.RawMessage, ev Event) error {
	var c nextcloudTalkConfig
	json.Unmarshal(raw, &c)
	msg := ev.Text()
	if r := []rune(msg); len(r) > 32000 {
		msg = string(r[:32000])
	}
	ref := sha256.Sum256([]byte(ev.AlertKey() + "|" + string(ev.Kind) + "|" + ev.Time.UTC().Format(time.RFC3339Nano)))
	b, err := json.Marshal(map[string]any{"message": msg, "referenceId": hex.EncodeToString(ref[:])})
	if err != nil {
		return err
	}
	rb := make([]byte, 32)
	rand.Read(rb)
	random := hex.EncodeToString(rb)
	headers := map[string]string{
		"Content-Type":                   "application/json",
		"Accept":                         "application/json",
		"OCS-APIRequest":                 "true",
		"X-Nextcloud-Talk-Bot-Random":    random,
		"X-Nextcloud-Talk-Bot-Signature": nextcloudSign(c.Secret, random, msg),
	}
	u := c.ServerURL + "/ocs/v2.php/apps/spreed/api/v1/bot/" + url.PathEscape(c.Room) + "/message"
	return doRequest(ctx, http.MethodPost, u, bytes.NewReader(b), headers)
}
