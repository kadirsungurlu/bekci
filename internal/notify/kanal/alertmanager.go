package kanal

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/brand"
)

// Alertmanager çıkış kanalı (ÜRÜN-121): POST <adres>/api/v2/alerts.
// Uyarı kimliği etiket kümesidir; başlangıç ve düzelme aynı etiketleri taşır
// (alertname + alertkey + severity + kullanıcı etiketleri), düzelmede endsAt
// şimdiye ayarlanır. Alertmanager endsAt'i geçen uyarıyı kendiliğinden çözdüğü
// için sorun olaylarında endsAt ileri bir zamandır; hatırlatmalar yeniler.
func init() { Register("alertmanager", alertmanager{}) }

// amOpenFor sorun olayında endsAt'in ne kadar ileride olduğu. Düzelme
// gönderilemezse uyarı en geç bu sürede kendiliğinden çözülür.
const amOpenFor = 24 * time.Hour

var amLabelName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

type alertmanagerConfig struct {
	URL       string `json:"url"`
	Username  string `json:"username"`
	Password  string `json:"password"`
	AlertName string `json:"alertname"`
	Severity  string `json:"severity"`
	Labels    string `json:"labels"` // "ekip=ops, ortam=canli"
}

type alertmanager struct{}

func (alertmanager) Secrets() []string { return []string{"password"} }

// amLabels "a=b, c=d" biçimini ayrıştırır.
func amLabels(s string) (map[string]string, error) {
	out := map[string]string{}
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '\n' }) {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		k, v, ok := strings.Cut(p, "=")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if !ok || !amLabelName.MatchString(k) || strings.HasPrefix(k, "__") || v == "" {
			return nil, invalid("Etiket geçersiz: %s (ad=değer biçiminde olmalı)", p)
		}
		switch k {
		case "alertname", "alertkey", "severity":
			return nil, invalid("Etiket adı ayrılmış: %s", k)
		}
		out[k] = v
	}
	if len(out) > 20 {
		return nil, invalid("En çok 20 etiket eklenebilir")
	}
	return out, nil
}

func (alertmanager) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c alertmanagerConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimSuffix(c.URL, "/api/v2/alerts")
	c.URL = strings.TrimRight(c.URL, "/")
	if err := required("Alertmanager adresi", c.URL); err != nil {
		return nil, err
	}
	if err := validURL("Alertmanager adresi", c.URL); err != nil {
		return nil, err
	}
	if u, _ := url.Parse(c.URL); u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, invalid("Alertmanager adresinde kullanıcı, sorgu ya da # olmamalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	if c.Password != "" && c.Username == "" {
		return nil, invalid("Parola için kullanıcı adı gerekli")
	}
	c.AlertName = strings.TrimSpace(c.AlertName)
	if c.AlertName == "" {
		c.AlertName = brand.Name
	}
	if len(c.AlertName) > 100 {
		return nil, invalid("Uyarı adı en çok 100 karakter olmalı")
	}
	c.Severity = strings.TrimSpace(c.Severity)
	if c.Severity == "" {
		c.Severity = "critical"
	}
	if len(c.Severity) > 30 {
		return nil, invalid("Önem düzeyi en çok 30 karakter olmalı")
	}
	if _, err := amLabels(c.Labels); err != nil {
		return nil, err
	}
	c.Labels = strings.TrimSpace(c.Labels)
	return encode(c), nil
}

func (alertmanager) Send(ctx context.Context, raw json.RawMessage, ev Event) error {
	var c alertmanagerConfig
	json.Unmarshal(raw, &c)
	labels, _ := amLabels(c.Labels)
	labels["alertname"] = c.AlertName
	labels["alertkey"] = ev.AlertKey()
	labels["severity"] = c.Severity

	start := ev.Time
	if start.IsZero() {
		start = time.Now()
	}
	now := time.Now().UTC()
	end := now.Add(amOpenFor)
	switch {
	case ev.IsRecovery():
		end = now
	case ev.Kind == KindTest || ev.Kind == KindRateLimit || !ev.IsProblem():
		// Tek seferlik bilgi: kısa süre görünür, kendiliğinden çözülür.
		end = now.Add(5 * time.Minute)
	}
	if end.Before(start) {
		start = end
	}
	ann := map[string]string{
		"summary":     ev.Title(),
		"description": ev.Body(),
	}
	if ev.MonitorName != "" {
		ann["monitor"] = ev.MonitorName
	}
	if ev.Target != "" {
		ann["target"] = ev.Target
	}
	alert := map[string]any{
		"labels":      labels,
		"annotations": ann,
		"endsAt":      end.Format(time.RFC3339),
	}
	// Düzelmede startsAt gönderilmez: Alertmanager var olan uyarının
	// başlangıcını korur, endsAt ile kapatır.
	if !ev.IsRecovery() {
		alert["startsAt"] = start.UTC().Format(time.RFC3339)
	}
	if u := ev.DetailURL(); u != "" {
		alert["generatorURL"] = u
	}
	var h map[string]string
	if c.Username != "" {
		h = map[string]string{"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte(c.Username+":"+c.Password))}
	}
	return postJSON(ctx, c.URL+"/api/v2/alerts", []any{alert}, h)
}
