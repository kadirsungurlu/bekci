// Package apns Apple Push Notification service istemcisi (HTTP/2 + JWT).
//
// Panel (doğrudan gönderim, APNS_KEY_FILE ayarlıysa) ve push rölesi (507)
// aynı istemciyi kullanır. Anahtar (.p8) yalnız dosyadan okunur; veritabanına
// ve depoya girmez. Sözleşme: docs/PUSH-ROLE.md.
package apns

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Apple uç adresleri.
const (
	HostProduction = "https://api.push.apple.com"
	HostSandbox    = "https://api.sandbox.push.apple.com"
	// DefaultTopic Bekci iOS uygulamasının paket kimliği.
	DefaultTopic = "app.kadir.bekci"
)

// ErrBadToken cihaz belirteci artık geçersiz (BadDeviceToken, Unregistered,
// DeviceTokenNotForTopic): çağıran belirteci silmeli.
var ErrBadToken = errors.New("apns: cihaz belirteci geçersiz")

// Error APNs'nin reddettiği istek (durum + neden).
type Error struct {
	Status int
	Reason string
}

func (e *Error) Error() string { return fmt.Sprintf("apns: %d %s", e.Status, e.Reason) }

// Is geçersiz belirteç nedenlerini ErrBadToken'a eşler.
func (e *Error) Is(target error) bool {
	return target == ErrBadToken && BadTokenReason(e.Status, e.Reason)
}

// BadTokenReason APNs yanıtı belirtecin silinmesini gerektiriyor mu.
func BadTokenReason(status int, reason string) bool {
	switch reason {
	case "BadDeviceToken", "Unregistered", "DeviceTokenNotForTopic":
		return true
	}
	return status == http.StatusGone
}

// Notification tek gönderim.
type Notification struct {
	Token      string          // onaltılık cihaz belirteci
	Env        string          // sandbox | production
	Topic      string          // boşsa istemcinin konusu
	Payload    json.RawMessage // {"aps":{...}, ...}
	CollapseID string          // aynı olayın bildirimleri üst üste (en çok 64 bayt)
	Priority   int             // 10 hemen, 5 enerji dostu; 0 = 10
	Expiration time.Time       // sıfırsa APNs yeniden denemez
	PushType   string          // alert (varsayılan) | background | liveactivity
}

// PushTypeLiveActivity Canlı Etkinlik gönderimi; konu paket kimliği +
// LiveActivitySuffix olur (Topic boşsa istemci ya da röle ekler).
const (
	PushTypeLiveActivity = "liveactivity"
	LiveActivitySuffix   = ".push-type.liveactivity"
)

// TopicFor gönderim türüne göre APNs konusu: liveactivity ise sonek eklenir.
func TopicFor(base, pushType string) string {
	if pushType == PushTypeLiveActivity && !strings.HasSuffix(base, LiveActivitySuffix) {
		return base + LiveActivitySuffix
	}
	return base
}

// Config doğrudan gönderim ayarı.
type Config struct {
	KeyFile string // .p8 (PKCS#8 PEM, ES256)
	KeyID   string // 10 karakter
	TeamID  string // 10 karakter
	Topic   string // paket kimliği; boşsa DefaultTopic
}

// ConfigFromEnv APNS_KEY_FILE, APNS_KEY_ID, APNS_TEAM_ID, APNS_TOPIC.
// APNS_KEY_FILE boşsa ok=false (doğrudan gönderim kapalı).
func ConfigFromEnv() (Config, bool) {
	c := Config{
		KeyFile: strings.TrimSpace(os.Getenv("APNS_KEY_FILE")),
		KeyID:   strings.TrimSpace(os.Getenv("APNS_KEY_ID")),
		TeamID:  strings.TrimSpace(os.Getenv("APNS_TEAM_ID")),
		Topic:   strings.TrimSpace(os.Getenv("APNS_TOPIC")),
	}
	return c, c.KeyFile != ""
}

var idRe = regexp.MustCompile(`^[A-Z0-9]{10}$`)

// Client APNs istemcisi; eşzamanlı kullanıma uygundur.
type Client struct {
	key    *ecdsa.PrivateKey
	keyID  string
	teamID string
	topic  string
	HTTP   *http.Client
	// Host ortam başına adres (testte sahte sunucu); boşsa Apple adresleri.
	Host func(env string) string
	Now  func() time.Time

	mu    sync.Mutex
	jwt   string
	jwtAt time.Time
}

// New anahtarı dosyadan okuyup istemci kurar.
func New(c Config) (*Client, error) {
	if !idRe.MatchString(c.KeyID) || !idRe.MatchString(c.TeamID) {
		return nil, errors.New("apns: APNS_KEY_ID ve APNS_TEAM_ID 10 karakterlik büyük harf/rakam olmalı")
	}
	raw, err := os.ReadFile(c.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("apns: anahtar dosyası okunamadı: %w", err)
	}
	if looseKeyPerm(c.KeyFile) {
		slog.Warn("apns: anahtar dosyası başka kullanıcılarca okunabilir; izni 600 yapın", "dosya", c.KeyFile)
	}
	key, err := ParseKey(raw)
	if err != nil {
		return nil, err
	}
	return NewWithKey(key, c.KeyID, c.TeamID, c.Topic), nil
}

// NewWithKey hazır anahtarla istemci (test ve röle).
func NewWithKey(key *ecdsa.PrivateKey, keyID, teamID, topic string) *Client {
	if topic == "" {
		topic = DefaultTopic
	}
	return &Client{key: key, keyID: keyID, teamID: teamID, topic: topic,
		HTTP: &http.Client{Timeout: 15 * time.Second}, Now: time.Now}
}

// ParseKey .p8 (PKCS#8 PEM) içinden P-256 anahtarı.
func ParseKey(pemBytes []byte) (*ecdsa.PrivateKey, error) {
	b, _ := pem.Decode(pemBytes)
	if b == nil {
		return nil, errors.New("apns: anahtar PEM değil")
	}
	k, err := x509.ParsePKCS8PrivateKey(b.Bytes)
	if err != nil {
		if ek, err2 := x509.ParseECPrivateKey(b.Bytes); err2 == nil {
			return ek, nil
		}
		return nil, fmt.Errorf("apns: anahtar çözülemedi: %w", err)
	}
	ek, ok := k.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("apns: anahtar ECDSA (P-256) değil")
	}
	return ek, nil
}

// Topic istemcinin varsayılan konusu.
func (c *Client) Topic() string { return c.topic }

// token JWT'yi önbellekten verir; Apple 20-60 dk arası yenilemeyi ister.
func (c *Client) token() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.Now()
	if c.jwt != "" && now.Sub(c.jwtAt) < 40*time.Minute {
		return c.jwt, nil
	}
	t, err := SignJWT(c.key, c.keyID, c.teamID, now)
	if err != nil {
		return "", err
	}
	c.jwt, c.jwtAt = t, now
	return t, nil
}

// SignJWT APNs sağlayıcı belirteci (ES256).
func SignJWT(key *ecdsa.PrivateKey, keyID, teamID string, now time.Time) (string, error) {
	enc := base64.RawURLEncoding
	h, _ := json.Marshal(map[string]string{"alg": "ES256", "kid": keyID})
	p, _ := json.Marshal(map[string]any{"iss": teamID, "iat": now.Unix()})
	msg := enc.EncodeToString(h) + "." + enc.EncodeToString(p)
	sum := sha256.Sum256([]byte(msg))
	r, s, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return msg + "." + enc.EncodeToString(sig), nil
}

// VerifyJWT imzayı açık anahtarla doğrular (test yardımcısı).
func VerifyJWT(pub *ecdsa.PublicKey, tok string) bool {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return false
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		return false
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	return ecdsa.Verify(pub, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:]))
}

func (c *Client) host(env string) string {
	if c.Host != nil {
		return c.Host(env)
	}
	if env == "sandbox" {
		return HostSandbox
	}
	return HostProduction
}

// Send tek bildirimi gönderir. Geçersiz belirteçte errors.Is(err, ErrBadToken).
func (c *Client) Send(ctx context.Context, n Notification) error {
	if n.Token == "" || len(n.Payload) == 0 {
		return errors.New("apns: belirteç ya da yük boş")
	}
	if len(n.Payload) > 4096 {
		return errors.New("apns: yük 4 KB sınırını aşıyor")
	}
	jwt, err := c.token()
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.host(n.Env)+"/3/device/"+n.Token, bytes.NewReader(n.Payload))
	if err != nil {
		return err
	}
	topic := n.Topic
	if topic == "" {
		topic = TopicFor(c.topic, n.PushType)
	}
	pt := n.PushType
	if pt == "" {
		pt = "alert"
	}
	prio := n.Priority
	if prio == 0 {
		prio = 10
	}
	req.Header.Set("authorization", "bearer "+jwt)
	req.Header.Set("apns-topic", topic)
	req.Header.Set("apns-push-type", pt)
	req.Header.Set("apns-priority", strconv.Itoa(prio))
	req.Header.Set("content-type", "application/json")
	exp := "0"
	if !n.Expiration.IsZero() {
		exp = strconv.FormatInt(n.Expiration.Unix(), 10)
	}
	req.Header.Set("apns-expiration", exp)
	if n.CollapseID != "" && len(n.CollapseID) <= 64 {
		req.Header.Set("apns-collapse-id", n.CollapseID)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("apns: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil
	}
	var body struct {
		Reason string `json:"reason"`
	}
	json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&body)
	if body.Reason == "ExpiredProviderToken" || body.Reason == "InvalidProviderToken" {
		c.mu.Lock()
		c.jwt = "" // bir sonraki gönderimde yeniden imzala
		c.mu.Unlock()
	}
	return &Error{Status: resp.StatusCode, Reason: body.Reason}
}

// Alert bildirim metni.
type Alert struct {
	Title string `json:"title,omitempty"`
	Body  string `json:"body,omitempty"`
}

// Aps yükün aps bölümü.
type Aps struct {
	Alert             *Alert `json:"alert,omitempty"`
	Sound             string `json:"sound,omitempty"`
	Category          string `json:"category,omitempty"`
	ThreadID          string `json:"thread-id,omitempty"`
	InterruptionLevel string `json:"interruption-level,omitempty"`
	MutableContent    int    `json:"mutable-content,omitempty"`
}

// looseKeyPerm anahtar dosyasına grup ya da diğer kullanıcıların erişimi
// varsa true (Windows'ta izin bitleri anlamsız: false).
func looseKeyPerm(path string) bool {
	if runtime.GOOS == "windows" {
		return false
	}
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().Perm()&0o077 != 0
}
