package kanal

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/brand"
)

func init() {
	Register("feishu", feishu{})
	Register("threema", threema{})
	Register("pagertree", pagertree{})
}

// Feishu / Lark özel robotu --------------------------------------------------
// Hata durumunda da HTTP 200 ile {"code":N,"msg":"..."} döner (eski sürüm
// StatusCode alanı); 0 dışı kod hatadır.

type feishuConfig struct {
	WebhookURL string `json:"webhook_url"`
	Secret     string `json:"secret,omitempty"`
}

type feishu struct{}

func (feishu) Secrets() []string { return []string{"webhook_url", "secret"} }

func (feishu) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c feishuConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.WebhookURL = strings.TrimSpace(c.WebhookURL)
	c.Secret = strings.TrimSpace(c.Secret)
	if err := validURL("Webhook adresi", c.WebhookURL); err != nil {
		return nil, err
	}
	if strings.ContainsAny(c.Secret, " \r\n") || len(c.Secret) > 200 {
		return nil, invalid("İmza anahtarı geçersiz")
	}
	return encode(c), nil
}

// feishuSign Feishu imzası: anahtar ts+"\n"+secret olan HMAC-SHA256'nın boş
// ileti üzerindeki base64 değeri (Feishu belgesindeki tanım).
func feishuSign(secret string, ts int64) string {
	m := hmac.New(sha256.New, []byte(strconv.FormatInt(ts, 10)+"\n"+secret))
	return base64.StdEncoding.EncodeToString(m.Sum(nil))
}

type feishuReply struct {
	Code       *int   `json:"code"`
	Msg        string `json:"msg"`
	StatusCode *int   `json:"StatusCode"`
}

func (r feishuReply) err() error {
	code := r.Code
	if code == nil {
		code = r.StatusCode
	}
	if code == nil || *code == 0 {
		return nil
	}
	msg := r.Msg
	if len(msg) > 200 {
		msg = msg[:200]
	}
	return fmt.Errorf("robot hata kodu %d: %s", *code, msg)
}

func (feishu) Send(ctx context.Context, raw json.RawMessage, ev Event) error {
	var c feishuConfig
	json.Unmarshal(raw, &c)
	text := ev.Text()
	if u := ev.DetailURL(); u != "" {
		text += "\n\n" + u
	}
	body := map[string]any{"msg_type": "text", "content": map[string]any{"text": cutBytes(text, 15000)}}
	if c.Secret != "" {
		ts := time.Now().Unix()
		body["timestamp"] = strconv.FormatInt(ts, 10)
		body["sign"] = feishuSign(c.Secret, ts)
	}
	var r feishuReply
	if err := postJSONOut(ctx, c.WebhookURL, body, &r); err != nil {
		return err
	}
	return r.err()
}

// Threema Gateway (temel kip, send_simple) ----------------------------------

var threemaAPI = "https://msgapi.threema.ch/send_simple"

var threemaIDRe = regexp.MustCompile(`^[A-Z0-9*]{8}$`)

type threemaConfig struct {
	GatewayID     string `json:"gateway_id"`
	Secret        string `json:"secret"`
	RecipientType string `json:"recipient_type"` // identity | phone | email
	Recipient     string `json:"recipient"`
}

type threema struct{}

func (threema) Secrets() []string { return []string{"secret"} }

func (threema) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c threemaConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.GatewayID = strings.ToUpper(strings.TrimSpace(c.GatewayID))
	c.Secret = strings.TrimSpace(c.Secret)
	c.Recipient = strings.TrimSpace(c.Recipient)
	if c.RecipientType == "" {
		c.RecipientType = "identity"
	}
	if !strings.HasPrefix(c.GatewayID, "*") || !threemaIDRe.MatchString(c.GatewayID) {
		return nil, invalid("Gateway kimliği * ile başlayan 8 karakter olmalı")
	}
	if err := required("Gateway anahtarı", c.Secret); err != nil {
		return nil, err
	}
	if strings.ContainsAny(c.Secret, " \r\n") || len(c.Secret) > 100 {
		return nil, invalid("Gateway anahtarı geçersiz")
	}
	switch c.RecipientType {
	case "identity":
		c.Recipient = strings.ToUpper(c.Recipient)
		if !threemaIDRe.MatchString(c.Recipient) {
			return nil, invalid("Threema kimliği 8 karakter olmalı")
		}
	case "phone":
		c.Recipient = strings.TrimPrefix(strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(c.Recipient), "+")
		if len(c.Recipient) < 8 || len(c.Recipient) > 15 || strings.Trim(c.Recipient, "0123456789") != "" {
			return nil, invalid("Telefon numarası ülke koduyla, yalnız rakam olmalı")
		}
	case "email":
		if len(c.Recipient) > 254 || !strings.Contains(c.Recipient, "@") || strings.ContainsAny(c.Recipient, " \r\n") {
			return nil, invalid("E-posta adresi geçersiz")
		}
	default:
		return nil, invalid("Alıcı türü identity, phone ya da email olmalı")
	}
	return encode(c), nil
}

func (threema) Send(ctx context.Context, raw json.RawMessage, ev Event) error {
	var c threemaConfig
	json.Unmarshal(raw, &c)
	text := ev.Text()
	if u := ev.DetailURL(); u != "" {
		text += "\n\n" + u
	}
	f := url.Values{"from": {c.GatewayID}, "secret": {c.Secret}, "text": {cutBytes(text, 3500)}}
	key := map[string]string{"identity": "to", "phone": "phone", "email": "email"}[c.RecipientType]
	if key == "" {
		key = "to"
	}
	f.Set(key, c.Recipient)
	err := doRequest(ctx, http.MethodPost, threemaAPI, strings.NewReader(f.Encode()),
		map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Accept": "*/*"})
	if err != nil && strings.HasPrefix(err.Error(), "HTTP 402") {
		return fmt.Errorf("HTTP 402 (Threema kredisi bitmiş)")
	}
	if err != nil && strings.HasPrefix(err.Error(), "HTTP 404") {
		return fmt.Errorf("HTTP 404 (alıcı Threema'da bulunamadı)")
	}
	return err
}

// PagerTree ------------------------------------------------------------------

type pagertreeConfig struct {
	IntegrationURL string `json:"integration_url"`
	Urgency        string `json:"urgency,omitempty"`
	KeepOpen       bool   `json:"keep_open,omitempty"`
}

type pagertree struct{}

func (pagertree) Secrets() []string { return []string{"integration_url"} }

func (pagertree) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c pagertreeConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.IntegrationURL = strings.TrimSpace(c.IntegrationURL)
	if err := validURL("Entegrasyon adresi", c.IntegrationURL); err != nil {
		return nil, err
	}
	switch c.Urgency {
	case "":
		c.Urgency = "high"
	case "silent", "low", "medium", "high", "critical":
	default:
		return nil, invalid("Aciliyet silent, low, medium, high ya da critical olmalı")
	}
	return encode(c), nil
}

func (pagertree) Send(ctx context.Context, raw json.RawMessage, ev Event) error {
	var c pagertreeConfig
	json.Unmarshal(raw, &c)
	if ev.IsRecovery() {
		if c.KeepOpen {
			return nil
		}
		return postJSON(ctx, c.IntegrationURL, map[string]any{"event_type": "resolve", "id": ev.AlertKey()}, nil)
	}
	urgency := c.Urgency
	if ev.IsWarning() && (urgency == "high" || urgency == "critical") {
		urgency = "medium"
	}
	desc := ev.Body()
	if u := ev.DetailURL(); u != "" {
		desc += "\n\n" + u
	}
	payload := map[string]any{
		"event_type":  "create",
		"id":          ev.AlertKey(),
		"title":       cutBytes(ev.Title(), 250),
		"description": cutBytes(desc, 10000),
		"urgency":     urgency,
		"tags":        []string{strings.ToLower(brand.Name)},
	}
	if ev.Target != "" {
		payload["meta"] = map[string]any{"target": ev.Target}
	}
	return postJSON(ctx, c.IntegrationURL, payload, nil)
}
