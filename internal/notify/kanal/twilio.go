package kanal

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// Test edilebilirlik için değiştirilebilir.
var twilioAPI = "https://api.twilio.com"

func init() { Register("twilio", twilio{}) }

type twilioConfig struct {
	AccountSID string `json:"account_sid"`
	AuthToken  string `json:"auth_token"`
	From       string `json:"from"`
	To         string `json:"to"` // virgülle ayrılmış
	// Mode: sms (varsayılan), call (sesli arama) ya da both.
	Mode string `json:"mode,omitempty"`
	// CallLoops sesli aramada iletinin kaç kez okunacağı (1-3, varsayılan 2).
	CallLoops int `json:"call_loops,omitempty"`
}

// twilioVoiceMax sesli okunacak metnin en çok uzunluğu (karakter).
const twilioVoiceMax = 400

var twilioPhone = regexp.MustCompile(`^\+[1-9]\d{6,14}$`)

type twilio struct{}

func (twilio) Secrets() []string { return []string{"auth_token"} }

func (twilio) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c twilioConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.AccountSID = strings.TrimSpace(c.AccountSID)
	if err := required("Account SID", c.AccountSID); err != nil {
		return nil, err
	}
	if err := required("Auth token", c.AuthToken); err != nil {
		return nil, err
	}
	c.From = strings.TrimSpace(c.From)
	if !twilioPhone.MatchString(c.From) {
		return nil, invalid("Gönderen numarası ülke koduyla \"+15551234567\" biçiminde olmalı")
	}
	toList, err := splitNonEmptyCSV("Alıcı numaralar", c.To)
	if err != nil {
		return nil, err
	}
	for _, to := range toList {
		if !twilioPhone.MatchString(to) {
			return nil, invalid("Alıcı numarası \"%s\" geçersiz; ülke koduyla \"+905551112233\" biçiminde olmalı", to)
		}
	}
	c.To = strings.Join(toList, ",")
	switch c.Mode {
	case "", "sms":
		c.Mode = ""
	case "call", "both":
	default:
		return nil, invalid("Gönderim biçimi sms, call ya da both olmalı")
	}
	if c.Mode == "" {
		c.CallLoops = 0
	} else if c.CallLoops == 0 {
		c.CallLoops = 2
	} else if c.CallLoops < 1 || c.CallLoops > 3 {
		return nil, invalid("Tekrar sayısı 1 ile 3 arasında olmalı")
	}
	return encode(c), nil
}

func (twilio) Send(ctx context.Context, raw json.RawMessage, ev Event) error {
	var c twilioConfig
	json.Unmarshal(raw, &c)
	auth := "Basic " + base64.StdEncoding.EncodeToString([]byte(c.AccountSID+":"+c.AuthToken))
	base := twilioAPI + "/2010-04-01/Accounts/" + url.PathEscape(c.AccountSID)
	hdr := map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Authorization": auth}

	var reqs []twilioReq
	if c.Mode != "call" {
		text := ev.Text()
		reqs = append(reqs, twilioReq{base + "/Messages.json", func(to string) url.Values {
			return url.Values{"From": {c.From}, "To": {to}, "Body": {text}}
		}})
	}
	if c.Mode == "call" || c.Mode == "both" {
		twiml := twilioTwiML(ev, c.CallLoops)
		reqs = append(reqs, twilioReq{base + "/Calls.json", func(to string) url.Values {
			return url.Values{"From": {c.From}, "To": {to}, "Twiml": {twiml}}
		}})
	}

	var errs []string
	for _, r := range reqs {
		for _, to := range strings.Split(c.To, ",") {
			if err := doRequest(ctx, http.MethodPost, r.u, strings.NewReader(r.form(to).Encode()), hdr); err != nil {
				errs = append(errs, to+": "+err.Error())
			}
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("twilio gönderim hatası: %s", strings.Join(errs, "; "))
	}
	return nil
}

// twilioReq tek bir Twilio uç noktası ve alıcıya göre form.
type twilioReq struct {
	u    string
	form func(to string) url.Values
}

// twilioVoiceText sesli okunacak kısa metin: başlık + notlar; adresler ve
// satır sonları okunmaz.
func twilioVoiceText(ev Event) string {
	parts := []string{strings.TrimSpace(ev.Title())}
	parts = append(parts, ev.Notes()...)
	var out []string
	for _, p := range parts {
		var words []string
		for _, w := range strings.Fields(p) {
			if strings.Contains(w, "://") {
				continue
			}
			words = append(words, w)
		}
		if len(words) > 0 {
			out = append(out, strings.TrimRight(strings.Join(words, " "), ".:"))
		}
	}
	text := strings.Join(out, ". ") + "."
	if r := []rune(text); len(r) > twilioVoiceMax {
		text = string(r[:twilioVoiceMax])
	}
	return text
}

// twilioTwiML aramada okunacak TwiML: dile göre Polly sesi, loop kez.
func twilioTwiML(ev Event, loops int) string {
	if loops < 1 {
		loops = 1
	}
	voice, lang := "Polly.Filiz", "tr-TR"
	if ev.Lang == "en" {
		voice, lang = "Polly.Joanna", "en-US"
	}
	var b strings.Builder
	xml.EscapeText(&b, []byte(twilioVoiceText(ev)))
	return fmt.Sprintf(`<Response><Say voice="%s" language="%s" loop="%d">%s</Say></Response>`, voice, lang, loops, b.String())
}
