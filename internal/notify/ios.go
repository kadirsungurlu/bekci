package notify

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

func init() { Register("ios", iosProvider{}) }

// iOS kanalı: Bekci iOS uygulamasının kayıtlı cihazlarına (mobile_devices
// push_token) APNs bildirimi. Gönderim veritabanı ve APNs/röle ayarı ister,
// api paketinde yaşar (SetIOSSender). Panelde APNs anahtarı varsa doğrudan,
// yoksa RELAY_URL ile röle üzerinden gider; ikisi de yoksa kanal
// "yapılandırılmamış" hatası verir. Kural hattı diğer kanallarla aynıdır.
type iosConfig struct {
	// Users virgülle ayrılmış kullanıcı adları; boş = cihaz kaydetmiş herkes.
	Users string `json:"users"`
}

// IOSSender kanalın gerçek göndericisi (api paketi kurar).
type IOSSender interface {
	SendIOS(ctx context.Context, users []string, ev Event) error
}

var iosSender IOSSender

// SetIOSSender iOS göndericisini bağlar (uygulama açılışında).
func SetIOSSender(s IOSSender) { iosSender = s }

// ErrIOSNotConfigured panelde ne APNs anahtarı ne röle adresi var.
var ErrIOSNotConfigured = errors.New("iOS bildirimi yapılandırılmamış: APNS_KEY_FILE (+ APNS_KEY_ID, APNS_TEAM_ID) ya da RELAY_URL ayarlayın")

type iosProvider struct{}

func (iosProvider) Secrets() []string { return nil }

func (iosProvider) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c iosConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	users := WebPushUsers(c.Users)
	for _, u := range users {
		if !usernameRe.MatchString(u) {
			return nil, invalid("Kullanıcı adı geçersiz: %s", u)
		}
	}
	c.Users = strings.Join(users, ", ")
	return encode(c), nil
}

func (iosProvider) Send(ctx context.Context, raw json.RawMessage, ev Event) error {
	if iosSender == nil {
		return ErrIOSNotConfigured
	}
	var c iosConfig
	json.Unmarshal(raw, &c)
	return iosSender.SendIOS(ctx, WebPushUsers(c.Users), ev)
}
