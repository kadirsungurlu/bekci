package api

// E-postadan oturumsuz olay onayı (ÜRÜN-67).
//
//	GET  /onay/{token}   olay özeti + Onayla / 1 sa ertele formu (işlem yapmaz)
//	POST /onay/{token}   action=ack|snooze: belirteci tüketir, olayı onaylar/erteler
//
// Bağlantıyı ack_links açık e-posta ya da Slack (ÜRÜN-37a, url düğmesi) kanalı taşır (notify withAckLink). Belirteç
// tek kullanımlık ve 24 saatlik; DB'de SHA-256 özeti. GET bir şey değiştirmez:
// e-posta tarayıcıları bağlantıyı önceden açsa da olay onaylanmaz. İşlem
// kaydına kanal adıyla "E-posta bağlantısı" kaynağı yazılır.

import (
	"bytes"
	"errors"
	"html/template"
	"net/http"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

const ackLinkSnoozeMin = 60

var ackLinkLimiter = newIPLimiter(30)

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.HandleFunc("GET /onay/{token}", s.ackLinkPage)
		mux.HandleFunc("POST /onay/{token}", s.ackLinkPage)
	})
}

type ackLinkView struct {
	Lang, Title, Heading, Text, Cause, Started, Ack, Snooze, Open, OpenURL string
	Form                                                                   bool
}

func ackT(lang, tr, en string) string {
	if lang == "en" {
		return en
	}
	return tr
}

func (s *Server) ackLinkPage(w http.ResponseWriter, r *http.Request) {
	lang := responseLang(w)
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex")
	if _, ok := s.domainPageFor(r); ok {
		http.NotFound(w, r)
		return
	}
	now := s.now()
	if ok, _ := ackLinkLimiter.allow(clientIP(r), now); !ok {
		s.ackLinkRender(w, http.StatusTooManyRequests, ackLinkView{Lang: lang,
			Heading: ackT(lang, "Çok fazla istek", "Too many requests"),
			Text:    ackT(lang, "Bir dakika sonra yeniden deneyin.", "Try again in a minute.")})
		return
	}
	token := r.PathValue("token")
	invalid := ackLinkView{Lang: lang, Heading: ackT(lang, "Bağlantı geçersiz", "Invalid link"),
		Text: ackT(lang, "Bağlantının süresi dolmuş ya da hatalı. Olayı panelden onaylayabilirsiniz.",
			"The link has expired or is wrong. You can acknowledge the incident in the panel.")}
	link, err := s.store.GetAckLink(r.Context(), token)
	if errors.Is(err, store.ErrNotFound) || (err == nil && link.UsedAt == 0 && link.ExpiresAt <= now.Unix()) {
		s.ackLinkRender(w, http.StatusNotFound, invalid)
		return
	}
	if err != nil {
		s.dbError(w, err)
		return
	}
	inc, err := s.store.GetIncident(r.Context(), link.IncidentID)
	if err != nil {
		s.ackLinkRender(w, http.StatusNotFound, invalid)
		return
	}
	v := ackLinkView{Lang: lang, Title: incidentLabel(inc), Cause: incidentCause(lang, inc),
		Started: time.Unix(inc.StartedAt, 0).UTC().Format("2006-01-02 15:04 UTC"),
		OpenURL: s.engine.IncidentURL(inc.ID), Open: ackT(lang, "Panelde aç", "Open in panel")}
	code := http.StatusOK
	switch {
	case link.UsedAt != 0:
		if r.Method == http.MethodPost {
			code = http.StatusConflict
		}
		v.Heading = ackT(lang, "Bağlantı kullanıldı", "Link already used")
		v.Text = ackT(lang, "Bu bağlantıyla olay zaten onaylandı.", "The incident was already acknowledged with this link.")
		if link.UsedAction == "snooze" {
			v.Text = ackT(lang, "Bu bağlantıyla olay zaten ertelendi.", "The incident was already snoozed with this link.")
		}
	case inc.ResolvedAt != 0:
		v.Heading = ackT(lang, "Olay kapanmış", "Incident resolved")
		v.Text = ackT(lang, "Olay düzelmiş; onay gerekmiyor.", "The incident has recovered; no acknowledgement needed.")
	case r.Method == http.MethodGet:
		v.Heading = ackT(lang, "Olayı onayla", "Acknowledge incident")
		v.Text = ackT(lang, "Onaylanan olay için hatırlatma ve yükseltme gitmez; erteleme bunları 1 saat durdurur.",
			"Acknowledged incidents get no reminders or escalation; snoozing pauses them for 1 hour.")
		v.Form, v.Ack, v.Snooze = true, ackT(lang, "Onayla", "Acknowledge"), ackT(lang, "1 saat ertele", "Snooze 1 hour")
	default:
		s.ackLinkAct(w, r, token, link, inc, v)
		return
	}
	s.ackLinkRender(w, code, v)
}

// ackLinkAct POST: belirteci tüketir ve işlemi uygular.
func (s *Server) ackLinkAct(w http.ResponseWriter, r *http.Request, token string, link store.AckLink, inc store.Incident, v ackLinkView) {
	lang, ctx, now := v.Lang, r.Context(), s.now()
	snooze := r.FormValue("action") == "snooze"
	action := "ack"
	if snooze {
		action = "snooze"
	}
	ok, err := s.store.UseAckLink(ctx, token, action, now.Unix())
	if err != nil {
		s.dbError(w, err)
		return
	}
	if !ok {
		v.Heading = ackT(lang, "Bağlantı kullanıldı", "Link already used")
		v.Text = ackT(lang, "Bu bağlantı daha önce kullanılmış ya da süresi dolmuş.", "This link was already used or has expired.")
		s.ackLinkRender(w, http.StatusConflict, v)
		return
	}
	src, user := "E-posta", "e-posta"
	if link.Via == "slack" {
		src, user = "Slack", "slack"
	}
	by := src + " (" + link.Channel + ")"
	if snooze {
		err = s.store.SnoozeIncident(ctx, inc.ID, now.Add(ackLinkSnoozeMin*time.Minute).Unix(), by, now.Unix())
	} else {
		err = s.store.AckIncident(ctx, inc.ID, by, "", now.Unix())
	}
	if errors.Is(err, store.ErrIncidentClosed) {
		v.Heading = ackT(lang, "Olay kapanmış", "Incident resolved")
		v.Text = ackT(lang, "Olay düzelmiş; onay gerekmiyor.", "The incident has recovered; no acknowledgement needed.")
		s.ackLinkRender(w, http.StatusOK, v)
		return
	}
	if err != nil {
		s.dbError(w, err)
		return
	}
	auditAction, detail := "incident.ack", src+" bağlantısı: "+link.Channel
	if snooze {
		auditAction, detail = "incident.snooze", "60 dk; "+detail
	}
	s.store.AddAudit(ctx, store.AuditEntry{Username: user, Action: auditAction, TargetType: "incident",
		TargetID: inc.ID, TargetName: incidentLabel(inc), Detail: detail, IP: clientIP(r)})
	if !snooze {
		s.notifyAcked(ctx, inc, by, "", now)
	}
	s.liveActivityAsync(inc.ID, false)
	if fresh, err := s.store.GetIncident(ctx, inc.ID); err == nil {
		s.publishIncident(ctx, fresh, nil, false)
	}
	v.Heading = ackT(lang, "Olay onaylandı", "Incident acknowledged")
	v.Text = ackT(lang, "Hatırlatma ve yükseltme bildirimleri durdu. Olay düzelince bildirim yine gelir.",
		"Reminders and escalation are stopped. You will still be notified when it recovers.")
	if snooze {
		v.Heading = ackT(lang, "Olay 1 saat ertelendi", "Incident snoozed for 1 hour")
		v.Text = ackT(lang, "Hatırlatma ve yükseltme 1 saat sonra yeniden başlar.", "Reminders and escalation resume in 1 hour.")
	}
	s.ackLinkRender(w, http.StatusOK, v)
}

func (s *Server) ackLinkRender(w http.ResponseWriter, code int, v ackLinkView) {
	var b bytes.Buffer
	if err := ackLinkTmpl.Execute(&b, v); err != nil {
		writeError(w, http.StatusInternalServerError, "Sayfa oluşturulamadı")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	w.Write(b.Bytes())
}

var ackLinkTmpl = template.Must(template.New("ack").Parse(`<!DOCTYPE html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex"><title>{{.Heading}}</title>
<style>
body{margin:0;background:#f3f4f6;font:15px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,Helvetica,Arial,sans-serif;color:#111827}
main{max-width:480px;margin:48px auto;padding:0 16px}
.card{background:#fff;border:1px solid #e5e7eb;border-radius:12px;padding:24px}
h1{margin:0 0 8px;font-size:20px}
p{margin:0 0 12px;color:#4b5563}
dl{margin:16px 0;padding:12px 0;border-top:1px solid #f1f5f9;border-bottom:1px solid #f1f5f9}
dt{font-size:13px;color:#6b7280}dd{margin:0 0 8px;word-break:break-word}
.row{display:flex;gap:10px;flex-wrap:wrap;margin-top:16px}
button,.btn{min-height:44px;padding:0 18px;border-radius:8px;border:1px solid #d1d5db;background:#fff;color:#111827;font:inherit;font-weight:700;cursor:pointer;text-decoration:none;display:inline-flex;align-items:center}
button.primary{background:#10b981;border-color:#10b981;color:#022c22}
button:focus-visible,.btn:focus-visible{outline:2px solid #111827;outline-offset:2px}
</style></head>
<body><main><div class="card">
<h1>{{.Heading}}</h1>
<p>{{.Text}}</p>
{{if .Title}}<dl><dt>{{if eq .Lang "en"}}Incident{{else}}Olay{{end}}</dt><dd>{{.Title}}</dd>{{if .Cause}}<dt>{{if eq .Lang "en"}}Cause{{else}}Neden{{end}}</dt><dd>{{.Cause}}</dd>{{end}}<dt>{{if eq .Lang "en"}}Started{{else}}Başladı{{end}}</dt><dd>{{.Started}}</dd></dl>{{end}}
{{if .Form}}<form method="post" class="row"><button class="primary" name="action" value="ack">{{.Ack}}</button><button name="action" value="snooze">{{.Snooze}}</button></form>{{end}}
{{if and .OpenURL (not .Form)}}<div class="row"><a class="btn" href="{{.OpenURL}}">{{.Open}}</a></div>{{end}}
</div></main></body></html>`))
