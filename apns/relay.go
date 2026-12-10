package apns

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Sender doğrudan istemci (Client) ve röle istemcisi (Relay) ortak arayüzü.
type Sender interface {
	Send(ctx context.Context, n Notification) error
}

// RelayRequest panelin röleye gönderdiği gövde (docs/PUSH-ROLE.md).
type RelayRequest struct {
	PanelID    string          `json:"panel_id"`
	Token      string          `json:"token"`
	Env        string          `json:"env"`
	Topic      string          `json:"topic,omitempty"`
	Payload    json.RawMessage `json:"payload"`
	CollapseID string          `json:"collapse_id,omitempty"`
	Priority   int             `json:"priority,omitempty"`
	Expiration int64           `json:"expiration,omitempty"`
	PushType   string          `json:"push_type,omitempty"` // boş = alert; liveactivity (545)
}

// RelayResponse rölenin yanıtı (hata durumunda reason dolu).
type RelayResponse struct {
	OK     bool   `json:"ok"`
	Reason string `json:"reason,omitempty"`
}

// RelayPath röle gönderim yolu.
const RelayPath = "/v1/push"

// RelayKeyMinLen röle anahtarının en kısa boyu; daha kısası reddedilir.
const RelayKeyMinLen = 32

// NewRelayKey 32 bayt rastgele röle anahtarı (brk_ öneki).
func NewRelayKey() string {
	b := make([]byte, 32)
	rand.Read(b)
	return "brk_" + base64.RawURLEncoding.EncodeToString(b)
}

// RelayID panelin röledeki kimliği: anahtardan türetilir (UUID biçiminde).
// Röle, kimliğin sunulan anahtara ait olduğunu aynı hesapla doğrular; kimlik
// tek başına hiçbir yetki vermez ve panelin herkese açık panel_id değeriyle
// ilgisi yoktur.
func RelayID(key string) string {
	h := sha256.Sum256([]byte("bekci-push-role/v1\x00" + key))
	x := hex.EncodeToString(h[:16])
	return x[:8] + "-" + x[8:12] + "-" + x[12:16] + "-" + x[16:20] + "-" + x[20:]
}

// Relay röle üzerinden gönderir; panelde APNs anahtarı yokken kullanılır.
type Relay struct {
	URL     string // ör. https://push.bekci.app
	PanelID string // RelayID(Key)
	Key     string // röle anahtarı (RELAY_KEY ya da panelin kendi ürettiği)
	HTTP    *http.Client
}

// NewRelay röle istemcisi; kimlik anahtardan türetilir.
func NewRelay(url, key string) *Relay {
	return &Relay{URL: strings.TrimRight(url, "/"), PanelID: RelayID(key), Key: key,
		HTTP: &http.Client{Timeout: 15 * time.Second}}
}

// Send röleye POST eder. 410 ya da geçersiz belirteç nedeni ErrBadToken olur.
func (r *Relay) Send(ctx context.Context, n Notification) error {
	if n.Token == "" || len(n.Payload) == 0 {
		return errors.New("röle: belirteç ya da yük boş")
	}
	if len(r.Key) < RelayKeyMinLen {
		return errors.New("röle: anahtar yok ya da çok kısa")
	}
	in := RelayRequest{PanelID: r.PanelID, Token: n.Token, Env: n.Env, Topic: n.Topic, Payload: n.Payload,
		CollapseID: n.CollapseID, Priority: n.Priority, PushType: n.PushType}
	if !n.Expiration.IsZero() {
		in.Expiration = n.Expiration.Unix()
	}
	b, _ := json.Marshal(in)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.URL+RelayPath, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Bekci-Panel", r.PanelID)
	req.Header.Set("Authorization", "Bearer "+r.Key)
	resp, err := r.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("röle: %w", err)
	}
	defer resp.Body.Close()
	var out RelayResponse
	json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&out)
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	return &Error{Status: resp.StatusCode, Reason: out.Reason}
}
