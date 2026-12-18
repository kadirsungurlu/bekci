package kanal

import (
	"bytes"
	"html/template"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/brand"
	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/kadirsungurlu/bekci/internal/mesh"
)

// E-posta HTML gövdesi: e-posta istemcileri için tablo düzeni ve satır içi
// stil (çoğu istemci <style> ve modern CSS'i yok sayar). Düz metin sürümü
// (Text) aynı iletide alternatif olarak gider.

type mailTone struct{ Accent, Soft, Ink string }

var (
	toneDown = mailTone{"#dc2626", "#fef2f2", "#991b1b"}
	toneUp   = mailTone{"#059669", "#ecfdf5", "#065f46"}
	toneWarn = mailTone{"#d97706", "#fffbeb", "#92400e"}
	toneInfo = mailTone{"#475569", "#f1f5f9", "#334155"}
)

type mailView struct {
	Lang, Brand, Status, Heading, Link, Open, Footer string
	// Ack/AckText onay/ertele sayfası bağlantısı (ÜRÜN-67; boş: yok).
	Ack, AckText string
	// Unsub/UnsubText abonelikten çıkma bağlantısı (durum sayfası aboneleri; boş: yok).
	Unsub, UnsubText string
	// Prefs/PrefsText bildirim tercihleri bağlantısı (abonenin grup seçimi; boş: yok).
	Prefs, PrefsText string
	Tone             mailTone
	Notes            []string
	Rows             []Row
	// ImageAlt/ImageW satır içi mesh şeması (cid:mesh) alt metni ve genişliği; boş: görüntü yok.
	ImageAlt string
	ImageW   int
}

func (e Event) mailStatus() (string, mailTone) {
	key, tone := "test", toneInfo
	switch e.Kind {
	case KindDown:
		key, tone = "down", toneDown
	case KindUp:
		key, tone = "up", toneUp
	case KindReminder:
		key, tone = "reminder", toneDown
	case KindCert:
		key, tone = "cert", toneWarn
	case KindContentChange:
		key, tone = "content", toneWarn
		if e.CertChanged {
			key = "cert"
		}
	case KindDomain:
		key, tone = "domain", toneWarn
		if e.DomainIsCritical() {
			tone = toneDown
		}
	case KindServerAlert:
		key, tone = "alert", toneDown
		if e.IsWarning() {
			key, tone = "warning", toneWarn
		}
	case KindServerResolved:
		key, tone = "resolved", toneUp
	case KindServerReboot:
		key, tone = "reboot", toneWarn
	case KindLocationDown:
		key, tone = "location", toneWarn
	case KindLocationUp:
		key, tone = "resolved", toneUp
	case KindSlow:
		key, tone = "slow", toneWarn
	case KindSlowResolved:
		key, tone = "resolved", toneUp
	case KindProbeOffline:
		key, tone = "alert", toneDown
	case KindProbeOnline, KindMeshResolved:
		key, tone = "resolved", toneUp
	case KindMesh:
		key, tone = "alert", toneDown
	case KindUplinkFailover:
		key, tone = "alert", toneWarn
	case KindUplinkRestored:
		key, tone = "resolved", toneUp
	case KindIncoming:
		key, tone = "alert", toneDown
		if e.IsWarning() {
			key, tone = "warning", toneWarn
		}
	case KindIncomingResolved:
		key, tone = "resolved", toneUp
	case KindAcked:
		key, tone = "acked", toneInfo
	}
	return i18n.T(e.Lang, "notify.mail.status."+key), tone
}

// plainTitle başlığın kırpılmış hali (HTML'de durum rozeti var).
func plainTitle(s string) string {
	return strings.TrimSpace(s)
}

// RenderMail genel HTML e-posta (sistem iletileri: şifre sıfırlama).
// heading başlık, status rozet metni, notes paragraflar, rows etiket/değer
// satırları, link düğmenin adresi (boş: düğme yok), open düğme metni.
func RenderMail(lang, status, heading string, notes []string, rows []Row, link, open string) string {
	v := mailView{Lang: i18n.Or(lang), Brand: brand.Name, Status: status, Heading: heading, Link: link, Open: open,
		Footer: i18n.T(lang, "notify.mail.footer", brand.Name), Tone: toneInfo, Notes: notes, Rows: rows}
	var b bytes.Buffer
	if err := mailTmpl.Execute(&b, v); err != nil {
		return ""
	}
	return b.String()
}

// RenderSubscriberMail durum sayfası abone e-postası: RenderMail ile aynı
// tasarım; tone "down" | "up" | "warn" | "info", alt kısımda abonelikten çıkma
// bağlantısı (unsub, unsubText).
func RenderSubscriberMail(lang, tone, status, heading string, notes []string, rows []Row, link, open, unsub, unsubText, prefs, prefsText string) string {
	t := toneInfo
	switch tone {
	case "down":
		t = toneDown
	case "up":
		t = toneUp
	case "warn":
		t = toneWarn
	}
	v := mailView{Lang: i18n.Or(lang), Brand: brand.Name, Status: status, Heading: heading, Link: link, Open: open,
		Footer: i18n.T(lang, "notify.mail.footer", brand.Name), Tone: t, Notes: notes, Rows: rows, Unsub: unsub, UnsubText: unsubText,
		Prefs: prefs, PrefsText: prefsText}
	var b bytes.Buffer
	if err := mailTmpl.Execute(&b, v); err != nil {
		return ""
	}
	return b.String()
}

// HTML e-posta gövdesi.
func (e Event) HTML() string {
	status, tone := e.mailStatus()
	v := mailView{
		Lang: e.Lang, Brand: brand.Name, Status: status, Heading: plainTitle(e.Title()),
		Link: e.DetailURL(), Open: i18n.T(e.Lang, "notify.mail.open"),
		Footer: i18n.T(e.Lang, "notify.mail.footer", brand.Name), Tone: tone, Notes: e.Notes(),
	}
	if e.AckURL != "" {
		v.Ack, v.AckText = e.AckURL, i18n.T(e.Lang, "notify.mail.ack")
	}
	if len(e.Image) > 0 && e.Mesh != nil {
		t := mesh.BuildTopology(e.Mesh.Verdict)
		v.ImageAlt = i18n.T(e.Lang, "mesh.topo.alt", mesh.TopologySummary(e.Lang, t))
		v.ImageW = min(t.Width, 510)
	}
	for _, r := range e.Rows() {
		if r.Key != "link" {
			v.Rows = append(v.Rows, r)
		}
	}
	if v.Lang == "" {
		v.Lang = "tr"
	}
	var b bytes.Buffer
	if err := mailTmpl.Execute(&b, v); err != nil {
		return ""
	}
	return b.String()
}

var mailTmpl = template.Must(template.New("mail").Parse(`<!DOCTYPE html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="color-scheme" content="light"><title>{{.Heading}}</title></head>
<body style="margin:0;padding:0;background:#f3f4f6;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;color:#111827">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#f3f4f6"><tr><td align="center" style="padding:28px 12px">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:560px">
<tr><td style="padding:0 4px 12px;font-size:15px;font-weight:700;color:#111827"><span style="display:inline-block;width:10px;height:10px;border-radius:5px;background:#10b981;margin-right:7px;vertical-align:1px"></span>{{.Brand}}</td></tr>
<tr><td style="background:#ffffff;border:1px solid #e5e7eb;border-top:4px solid {{.Tone.Accent}};border-radius:10px;padding:24px 24px 22px">
<span style="display:inline-block;padding:3px 10px;border-radius:999px;background:{{.Tone.Soft}};color:{{.Tone.Ink}};font-size:12px;font-weight:700;letter-spacing:.02em">{{.Status}}</span>
<h1 style="margin:12px 0 0;font-size:20px;line-height:1.35;font-weight:700;color:#111827">{{.Heading}}</h1>
{{range .Notes}}<p style="margin:10px 0 0;font-size:14px;line-height:1.5;color:#4b5563">{{.}}</p>{{end}}
{{if .ImageAlt}}<img src="cid:mesh" alt="{{.ImageAlt}}" width="{{.ImageW}}" style="display:block;width:100%;max-width:{{.ImageW}}px;height:auto;margin-top:16px;border:1px solid #e5e7eb;border-radius:8px">{{end}}
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="margin-top:18px;border-top:1px solid #f1f5f9">
{{range .Rows}}<tr>
<td valign="top" style="padding:10px 12px 10px 0;width:104px;font-size:13px;color:#6b7280;border-bottom:1px solid #f1f5f9">{{.Label}}</td>
<td valign="top" style="padding:10px 0;font-size:14px;line-height:1.5;color:#111827;border-bottom:1px solid #f1f5f9;word-break:break-word">{{if .Locations}}{{range .Locations}}<div style="padding:3px 0 5px"><div><span style="display:inline-block;width:8px;height:8px;border-radius:4px;background:{{if .NoData}}#9ca3af{{else if .OK}}#16a34a{{else}}#dc2626{{end}};margin-right:8px;vertical-align:1px"></span><b style="font-weight:600">{{.Name}}</b></div>{{if .Message}}<div style="padding-left:16px;font-size:13px;color:{{if .NoData}}#6b7280{{else}}#4b5563{{end}}">{{.Message}}</div>{{end}}</div>{{end}}{{else}}{{.Value}}{{end}}</td>
</tr>{{end}}
</table>
{{if .Link}}<table role="presentation" cellpadding="0" cellspacing="0" style="margin-top:22px"><tr><td style="border-radius:8px;background:#10b981"><a href="{{.Link}}" style="display:inline-block;padding:11px 20px;font-size:14px;font-weight:700;color:#022c22;text-decoration:none">{{.Open}}</a></td>{{if .Ack}}<td style="width:10px"></td><td style="border-radius:8px;border:1px solid #d1d5db;background:#ffffff"><a href="{{.Ack}}" style="display:inline-block;padding:10px 18px;font-size:14px;font-weight:700;color:#111827;text-decoration:none">{{.AckText}}</a></td>{{end}}</tr></table>{{end}}
</td></tr>
<tr><td style="padding:14px 4px 0;font-size:12px;line-height:1.5;color:#9ca3af">{{.Footer}}{{if .Link}}<br><a href="{{.Link}}" style="color:#9ca3af">{{.Link}}</a>{{end}}{{if .Unsub}}<br><a href="{{.Unsub}}" style="color:#6b7280">{{.UnsubText}}</a>{{end}}{{if .Prefs}}<br><a href="{{.Prefs}}" style="color:#6b7280">{{.PrefsText}}</a>{{end}}</td></tr>
</table></td></tr></table></body></html>`))
