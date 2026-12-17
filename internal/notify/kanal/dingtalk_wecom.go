package kanal

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// DingTalk ve WeCom (WeChat Work) grup robotları: ikisi de hata durumunda
// HTTP 200 ile {"errcode":N,"errmsg":"..."} döner; errcode 0 değilse hata.

func init() {
	Register("dingtalk", dingtalk{})
	Register("wecom", wecom{})
}

type robotReply struct {
	ErrCode *int   `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
}

func (r robotReply) err() error {
	if r.ErrCode == nil || *r.ErrCode == 0 {
		return nil
	}
	msg := r.ErrMsg
	if len(msg) > 200 {
		msg = msg[:200]
	}
	return fmt.Errorf("robot hata kodu %d: %s", *r.ErrCode, msg)
}

// cutBytes metni en çok n bayta UTF-8 sınırında keser.
func cutBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n-len("…")]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s + "…"
}

func robotMarkdown(ev Event) string {
	md := "**" + ev.Title() + "**\n\n" + ev.Body()
	if u := ev.DetailURL(); u != "" {
		md += "\n\n" + u
	}
	return md
}

// DingTalk ---------------------------------------------------------------------

type dingtalkConfig struct {
	WebhookURL string `json:"webhook_url"`
	Secret     string `json:"secret,omitempty"`
}

type dingtalk struct{}

func (dingtalk) Secrets() []string { return []string{"webhook_url", "secret"} }

func (dingtalk) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c dingtalkConfig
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

// dingtalkSign DingTalk "加签" imzası: base64(HMAC-SHA256(secret, ts+"\n"+secret)).
func dingtalkSign(secret string, tsMillis int64) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(strconv.FormatInt(tsMillis, 10) + "\n" + secret))
	return base64.StdEncoding.EncodeToString(m.Sum(nil))
}

func (dingtalk) Send(ctx context.Context, raw json.RawMessage, ev Event) error {
	var c dingtalkConfig
	json.Unmarshal(raw, &c)
	u := c.WebhookURL
	if c.Secret != "" {
		ts := time.Now().UnixMilli()
		sep := "?"
		if strings.Contains(u, "?") {
			sep = "&"
		}
		u += sep + "timestamp=" + strconv.FormatInt(ts, 10) + "&sign=" + url.QueryEscape(dingtalkSign(c.Secret, ts))
	}
	body := map[string]any{"msgtype": "markdown", "markdown": map[string]any{
		"title": cutBytes(ev.Title(), 200),
		"text":  cutBytes(robotMarkdown(ev), 18000),
	}}
	var r robotReply
	if err := postJSONOut(ctx, u, body, &r); err != nil {
		return err
	}
	return r.err()
}

// WeCom ------------------------------------------------------------------------

type wecom struct{}

func (wecom) Secrets() []string { return []string{"webhook_url"} }

func (wecom) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	return normalizeWebhookURL(raw)
}

func (wecom) Send(ctx context.Context, raw json.RawMessage, ev Event) error {
	var c webhookURLConfig
	json.Unmarshal(raw, &c)
	// markdown.content en çok 4096 bayt.
	body := map[string]any{"msgtype": "markdown", "markdown": map[string]any{"content": cutBytes(robotMarkdown(ev), 4000)}}
	var r robotReply
	if err := postJSONOut(ctx, c.WebhookURL, body, &r); err != nil {
		return err
	}
	return r.err()
}

func postJSONOut(ctx context.Context, u string, payload any, out any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return doRequestOut(ctx, "POST", u, strings.NewReader(string(b)), map[string]string{"Content-Type": "application/json"}, out)
}
