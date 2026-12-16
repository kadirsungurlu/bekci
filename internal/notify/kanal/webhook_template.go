package kanal

import (
	"encoding/json"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"time"
)

// Webhook özel gövde şablonu (ÜRÜN-30). Go text/template KULLANILMAZ: kullanıcı
// yalnız adlandırılmış yer tutucular yazabilir ({{monitor}}, {{status}} ...),
// döngü/çağrı/kod yoktur. Değerler içerik türüne göre kaçışlanır (JSON dizesi
// içi, form, XML); {{raw:ad}} kaçışsız yazar.

// webhookTemplateMax şablonun en fazla uzunluğu (bayt).
const webhookTemplateMax = 8192

// WebhookContentTypes izin verilen içerik türleri; ilki varsayılan.
var WebhookContentTypes = []string{
	"application/json",
	"text/plain",
	"application/x-www-form-urlencoded",
	"application/xml",
}

// WebhookTemplateVars şablonda kullanılabilen yer tutucular (sıra belgeyle aynı).
var WebhookTemplateVars = []string{
	"event", "status", "title", "text", "message", "monitor", "monitor_id",
	"type", "target", "url", "time", "unix", "incident_id", "incident_url", "downtime_seconds",
	"note", "runbook",
}

var webhookVarRe = regexp.MustCompile(`\{\{\s*(raw:)?([a-zA-Z_]+)\s*\}\}`)

func webhookVarKnown(name string) bool {
	for _, v := range WebhookTemplateVars {
		if v == name {
			return true
		}
	}
	return false
}

// webhookVars olaydan yer tutucu değerleri.
func webhookVars(ev Event) map[string]string {
	status := "up"
	if ev.IsProblem() {
		status = "down"
	}
	inc := ""
	if ev.IncidentID != 0 {
		inc = strconv.FormatInt(ev.IncidentID, 10)
	}
	t := ev.Time
	if t.IsZero() {
		t = time.Now()
	}
	return map[string]string{
		"event":            ev.Kind,
		"status":           status,
		"title":            ev.Title(),
		"text":             ev.Text(),
		"message":          ev.LocalMessage(),
		"monitor":          ev.MonitorName,
		"note":             ev.Note,
		"runbook":          ev.Runbook,
		"monitor_id":       strconv.FormatInt(ev.MonitorID, 10),
		"type":             ev.MonitorType,
		"target":           ev.Target,
		"url":              ev.DetailURL(),
		"time":             t.Format(time.RFC3339),
		"unix":             strconv.FormatInt(t.Unix(), 10),
		"incident_id":      inc,
		"incident_url":     ev.IncidentURL,
		"downtime_seconds": strconv.FormatInt(int64(ev.Downtime.Seconds()), 10),
	}
}

// webhookEscape değeri içerik türüne göre kaçışlar.
func webhookEscape(ctype, v string) string {
	switch ctype {
	case "application/json":
		b, _ := json.Marshal(v)
		return string(b[1 : len(b)-1]) // tırnaklar şablonda
	case "application/x-www-form-urlencoded":
		return url.QueryEscape(v)
	case "application/xml":
		return html.EscapeString(v)
	}
	return v
}

// RenderWebhookTemplate şablonu olayla doldurur.
func RenderWebhookTemplate(tpl, ctype string, ev Event) string {
	vars := webhookVars(ev)
	return webhookVarRe.ReplaceAllStringFunc(tpl, func(m string) string {
		sm := webhookVarRe.FindStringSubmatch(m)
		v, ok := vars[sm[2]]
		if !ok {
			return m
		}
		if sm[1] != "" {
			return v
		}
		return webhookEscape(ctype, v)
	})
}

// validateWebhookTemplate bilinmeyen yer tutucu, boyut ve JSON geçerliliğini
// denetler (JSON türünde örnek olayla doldurulup ayrıştırılır).
func validateWebhookTemplate(tpl, ctype string) error {
	if len(tpl) > webhookTemplateMax {
		return invalid("Gövde şablonu en fazla %d bayt olabilir", webhookTemplateMax)
	}
	for _, m := range webhookVarRe.FindAllStringSubmatch(tpl, -1) {
		if !webhookVarKnown(m[2]) {
			return invalid("Bilinmeyen yer tutucu: %s", m[0])
		}
	}
	if ctype == "application/json" {
		ev := Event{Kind: KindDown, MonitorName: "Örnek \"site\"", MonitorID: 1, Target: "https://example.com",
			Message: "zaman aşımı\nsatır", Time: time.Unix(0, 0).UTC(), IncidentID: 1}
		if !json.Valid([]byte(RenderWebhookTemplate(tpl, ctype, ev))) {
			return invalid("Gövde şablonu geçerli JSON üretmiyor")
		}
	}
	return nil
}
