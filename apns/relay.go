package apns

import (
	"bytes"
	"context"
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

// Relay röle üzerinden gönderir; panelde APNs anahtarı yokken kullanılır.
type Relay struct {
	URL     string // ör. https://push.bekci.app
	PanelID string
	Key     string // isteğe bağlı paylaşılan anahtar (RELAY_KEY)
	HTTP    *http.Client
}

// NewRelay röle istemcisi.
func NewRelay(url, panelID, key string) *Relay {
	return &Relay{URL: strings.TrimRight(url, "/"), PanelID: panelID, Key: key,
		HTTP: &http.Client{Timeout: 15 * time.Second}}
}

// Send röleye POST eder. 410 ya da geçersiz belirteç nedeni ErrBadToken olur.
func (r *Relay) Send(ctx context.Context, n Notification) error {
	if n.Token == "" || len(n.Payload) == 0 {
		return errors.New("röle: belirteç ya da yük boş")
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
	if r.Key != "" {
		req.Header.Set("Authorization", "Bearer "+r.Key)
	}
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
