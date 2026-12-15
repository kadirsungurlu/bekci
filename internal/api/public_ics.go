package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/kadirsungurlu/bekci/internal/maintenance"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Durum sayfasının planlı bakım takvimi (RFC 5545 iCalendar): sayfadaki
// monitörleri etkileyen etkin bakımların son 7 gün ve gelecek 1 yıl içindeki
// tekrarları, pencere başına en çok icsPerWindow tane. Tekrarlar RRULE ile
// değil açılmış olaylar olarak yazılır (cron/erken bitirme RRULE'a sığmaz).
// UID pencere + tekrar başlangıcından türer: takvim uygulaması güncellemeyi
// aynı olay olarak görür. Şifreli, yayında olmayan ya da bakım bloğu gizli
// sayfada 404.
const (
	icsPerWindow = 20
	icsPast      = 7 * 24 * time.Hour
	icsAhead     = 366 * 24 * time.Hour
)

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.HandleFunc("GET /api/public/pages/{slug}/bakim.ics", s.publicICS)
		mux.HandleFunc("GET /durum/{slug}/bakim.ics", s.publicICS)
	})
}

func (s *Server) publicICS(w http.ResponseWriter, r *http.Request) {
	e, err := s.publicEntry(r.Context(), strings.ToLower(r.PathValue("slug")))
	if err != nil {
		s.dbError(w, err)
		return
	}
	if e == nil || e.page.HasPassword || !e.page.Layout.Visible(store.BlockMaintenance) {
		http.Error(w, "Takvim bulunamadı", http.StatusNotFound)
		return
	}
	p := e.page
	ctx := r.Context()
	names, err := s.pageMonitorNames(ctx, p)
	if err != nil {
		s.dbError(w, err)
		return
	}
	windows, err := s.store.ListMaintenance(ctx)
	if err != nil {
		s.dbError(w, err)
		return
	}
	lang := i18n.Or(p.Lang)
	base := s.feedBase(r, p)
	pageURL := base + "/durum/" + p.Slug
	if p.CustomDomain != "" && strings.EqualFold(r.Host, p.CustomDomain) {
		pageURL = base + "/"
	}
	now := s.now()
	stamp := icsTime(now.Unix())

	var b strings.Builder
	line := func(name, value string) { icsLine(&b, name+":"+value) }
	text := func(name, value string) { icsLine(&b, name+":"+icsEscape(value)) }
	line("BEGIN", "VCALENDAR")
	line("VERSION", "2.0")
	line("PRODID", "-//Bekci//Durum sayfasi//"+strings.ToUpper(lang))
	line("CALSCALE", "GREGORIAN")
	line("METHOD", "PUBLISH")
	text("X-WR-CALNAME", p.Title+" - "+i18n.T(lang, "feed.category.maintenance"))
	line("X-PUBLISHED-TTL", "PT1H")
	line("REFRESH-INTERVAL;VALUE=DURATION", "PT1H")
	for _, m := range windows {
		if !m.Active {
			continue
		}
		var affected []string
		if !m.AllMonitors {
			for _, mid := range m.MonitorIDs {
				if name, ok := names[mid]; ok {
					affected = append(affected, name)
				}
			}
			if len(affected) == 0 {
				continue
			}
		}
		desc := m.Description
		if len(affected) > 0 {
			if desc != "" {
				desc += "\n\n"
			}
			desc += i18n.T(lang, "feed.incident.affected", strings.Join(affected, ", "))
		}
		for _, o := range maintenance.Occurrences(m, now.Add(-icsPast), now.Add(icsAhead), icsPerWindow) {
			line("BEGIN", "VEVENT")
			line("UID", "bakim-"+strconv.FormatInt(m.ID, 10)+"-"+strconv.FormatInt(o[0], 10)+"@"+p.Slug)
			line("DTSTAMP", stamp)
			line("DTSTART", icsTime(o[0]))
			line("DTEND", icsTime(o[1]))
			text("SUMMARY", m.Title)
			if desc != "" {
				text("DESCRIPTION", desc)
			}
			if pageURL != "" && strings.Contains(pageURL, "://") {
				line("URL", pageURL)
			}
			line("LAST-MODIFIED", icsTime(m.UpdatedAt))
			line("TRANSP", "TRANSPARENT")
			line("END", "VEVENT")
		}
	}
	line("END", "VCALENDAR")

	h := w.Header()
	h.Set("Content-Type", "text/calendar; charset=utf-8")
	h.Set("Content-Disposition", `inline; filename="`+p.Slug+`-bakim.ics"`)
	h.Set("Cache-Control", "public, max-age=300")
	w.Write([]byte(b.String()))
}

func icsTime(t int64) string { return time.Unix(t, 0).UTC().Format("20060102T150405Z") }

// icsEscape TEXT değer kaçışı (RFC 5545 3.3.11): \ ; , ve satır sonu.
func icsEscape(v string) string {
	v = strings.ReplaceAll(v, "\r\n", "\n")
	r := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\n", `\n`, "\r", `\n`)
	return r.Replace(v)
}

// icsLine satırı CRLF ile yazar; 75 sekizliden uzun satırı UTF-8 karakterini
// bölmeden katlar (devam satırı tek boşlukla başlar, RFC 5545 3.1).
func icsLine(b *strings.Builder, s string) {
	limit := 75
	for len(s) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		b.WriteString(s[:cut])
		b.WriteString("\r\n ")
		s = s[cut:]
		limit = 74 // devam satırındaki boşluk da sayılır
	}
	b.WriteString(s)
	b.WriteString("\r\n")
}
