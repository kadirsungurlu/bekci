package api

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/brand"
	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Aylık uptime özeti (ÜRÜN-39, ücretsiz). KARAR: ücretsiz sürümde ayda bir,
// sabit içerikli özet yöneticilere (e-postası olan, etkin) sistem e-posta
// kanalıyla gider; Ayarlar > Genel'den açılır (varsayılan kapalı). Zamanlama,
// alıcı seçimi, müşteri kapsamı, PDF/CSV Pro zamanlanmış rapordadır.
//
// Gönderim ayın ilk 3 gününde, yerel saatle 08:00'den sonra, geçen ay için
// bir kez yapılır (settings anahtarı aylik_ozet_son = "YYYY-MM").
//
// Haftalık özet (ÜRÜN-71, ücretsiz): aynı içerik, geçen hafta (pazartesi-
// pazartesi, yerel saat) için pazartesi 08:00 ile çarşamba arasında bir kez
// (haftalik_ozet_son = haftanın pazartesisi "YYYY-MM-DD"). Aylıktan bağımsız açılır.
//
//	POST /api/settings/monthly-summary/test  geçen ayın özetini isteyen yöneticiye gönderir
//	  (?period=week: geçen haftanın özeti)

const (
	monthlyKey      = "aylik_ozet_son"
	monthlyEvery    = 30 * time.Minute
	monthlyLastDay  = 3
	monthlyHour     = 8
	monthlyWorstMax = 10
	weeklyKey       = "haftalik_ozet_son"
	weeklyLastDay   = 3 // pazartesi, salı, çarşamba
)

func init() {
	backgroundTasks = append(backgroundTasks, func(s *Server, ctx context.Context, _ string) { s.monthlyLoop(ctx) })
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("POST /api/settings/monthly-summary/test", s.admin(s.monthlySummaryTest))
	})
}

func (s *Server) monthlyLoop(ctx context.Context) {
	t := time.NewTicker(monthlyEvery)
	defer t.Stop()
	for {
		s.monthlyTick(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// prevMonth now'dan önceki takvim ayının [from, to) sınırları (yerel saat).
func prevMonth(now time.Time) (from, to time.Time) {
	to = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	return to.AddDate(0, -1, 0), to
}

// prevWeek now'dan önceki takvim haftasının (pazartesi başlar) [from, to) sınırları.
func prevWeek(now time.Time) (from, to time.Time) {
	off := (int(now.Weekday()) + 6) % 7 // pazartesi 0
	to = time.Date(now.Year(), now.Month(), now.Day()-off, 0, 0, 0, 0, now.Location())
	return to.AddDate(0, 0, -7), to
}

// weeklyDue haftalık gönderim zamanı mı ve hangi hafta için?
func weeklyDue(now time.Time, last string) (string, bool) {
	off := (int(now.Weekday()) + 6) % 7
	if off >= weeklyLastDay || (off == 0 && now.Hour() < monthlyHour) {
		return "", false
	}
	from, _ := prevWeek(now)
	period := from.Format("2006-01-02")
	return period, period != last
}

// monthlyDue gönderim zamanı mı ve hangi dönem için?
func monthlyDue(now time.Time, last string) (string, bool) {
	if now.Day() > monthlyLastDay || (now.Day() == 1 && now.Hour() < monthlyHour) {
		return "", false
	}
	from, _ := prevMonth(now)
	period := from.Format("2006-01")
	return period, period != last
}

func (s *Server) monthlyTick(ctx context.Context, now time.Time) {
	st, err := s.store.LoadSettings(ctx)
	if err != nil || (!st.MonthlySummary && !st.WeeklySummary) {
		return
	}
	if st.MonthlySummary {
		s.summaryTick(ctx, st, now, false)
	}
	if st.WeeklySummary {
		s.summaryTick(ctx, st, now, true)
	}
}

func (s *Server) summaryTick(ctx context.Context, st store.AppSettings, now time.Time, weekly bool) {
	key, due, prev := monthlyKey, monthlyDue, prevMonth
	if weekly {
		key, due, prev = weeklyKey, weeklyDue, prevWeek
	}
	last, _, err := s.store.GetSetting(ctx, key)
	if err != nil {
		return
	}
	period, ok := due(now, last)
	if !ok {
		return
	}
	ch, ok := s.systemMailer(ctx)
	if !ok {
		return // kanal seçilince aynı pencerede yeniden denenir
	}
	users, err := s.store.ListUsers(ctx)
	if err != nil {
		return
	}
	from, to := prev(now)
	sent := 0
	for _, u := range users {
		if u.Role != store.RoleAdmin || u.Disabled || u.Email == "" {
			continue
		}
		lang := monthlyLang(u, st)
		subject, text, html, err := s.monthlyMail(ctx, lang, from, to, weekly)
		if err != nil {
			s.log.Error("uptime özeti hazırlanamadı", "hata", err)
			return
		}
		sctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err = s.mailer(sctx, ch.Config, u.Email, subject, text, html)
		cancel()
		if err != nil {
			s.log.Error("uptime özeti gönderilemedi", "kullanıcı", u.Username, "hata", notify.SanitizeSendError("email", ch.Config, err))
			continue
		}
		sent++
	}
	// Alıcıya ulaşılamasa da dönem kapanır: aynı dönem için tekrar tekrar deneme yok.
	if err := s.store.SetSettings(ctx, map[string]string{key: period}); err != nil {
		s.log.Warn("uptime özeti durumu kaydedilemedi", "hata", err)
	}
	s.log.Info("uptime özeti", "dönem", period, "haftalık", weekly, "alıcı", sent)
}

func monthlyLang(u store.User, st store.AppSettings) string {
	if u.Lang != "" {
		return i18n.Or(u.Lang)
	}
	return i18n.Or(st.NotifyLang)
}

// monthlySummaryTest geçen ayın özetini isteyen yöneticinin e-postasına gönderir.
func (s *Server) monthlySummaryTest(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	ch, ok := s.systemMailer(r.Context())
	if !ok {
		writeError(w, http.StatusBadRequest, "Önce Ayarlar > Giriş'te sistem e-postası kanalı seçin")
		return
	}
	if u.Email == "" {
		writeError(w, http.StatusBadRequest, "Hesabınızda e-posta adresi yok (Hesap sekmesi)")
		return
	}
	st, err := s.store.LoadSettings(r.Context())
	if err != nil {
		s.dbError(w, err)
		return
	}
	weekly := r.URL.Query().Get("period") == "week"
	from, to := prevMonth(time.Now())
	if weekly {
		from, to = prevWeek(time.Now())
	}
	subject, text, html, err := s.monthlyMail(r.Context(), monthlyLang(u, st), from, to, weekly)
	if err != nil {
		s.dbError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.mailer(ctx, ch.Config, u.Email, subject, text, html); err != nil {
		writeError(w, http.StatusBadGateway, "Gönderilemedi: "+notify.SanitizeSendError("email", ch.Config, err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"to": u.Email})
}

var monthNames = map[string][12]string{
	"tr": {"Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"},
	"en": {"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
}

func monthLabel(lang string, t time.Time) string {
	n, ok := monthNames[lang]
	if !ok {
		n = monthNames["tr"]
	}
	return fmt.Sprintf("%s %d", n[t.Month()-1], t.Year())
}

// weekLabel "8-14 Aralık 2026" / "8-14 December 2026"; ay ya da yıl aşınca iki uç da tam.
func weekLabel(lang string, from, to time.Time) string {
	n, ok := monthNames[lang]
	if !ok {
		n = monthNames["tr"]
	}
	last := to.AddDate(0, 0, -1)
	switch {
	case from.Year() != last.Year():
		return fmt.Sprintf("%d %s %d - %d %s %d", from.Day(), n[from.Month()-1], from.Year(), last.Day(), n[last.Month()-1], last.Year())
	case from.Month() != last.Month():
		return fmt.Sprintf("%d %s - %d %s %d", from.Day(), n[from.Month()-1], last.Day(), n[last.Month()-1], last.Year())
	}
	return fmt.Sprintf("%d-%d %s %d", from.Day(), last.Day(), n[last.Month()-1], last.Year())
}

func pctText(lang string, p float64) string {
	v := fmt.Sprintf("%.3f", p)
	v = strings.TrimRight(strings.TrimRight(v, "0"), ".")
	if lang == "tr" {
		return "%" + strings.Replace(v, ".", ",", 1)
	}
	return v + "%"
}

// monthlyMail dönemin özet e-postası: genel uptime (tüm kontrollerin oranı),
// kesinti sayısı ve süresi, en düşük uptime'lı en çok 10 izleyici.
// weekly: haftalık özet (başlık, "bu hafta" metni, kapatma notu farklı).
func (s *Server) monthlyMail(ctx context.Context, lang string, from, to time.Time, weekly bool) (subject, text, html string, err error) {
	mons, err := s.store.ListMonitors(ctx)
	if err != nil {
		return
	}
	stats, err := s.store.MonthlyStats(ctx, from.Unix(), to.Unix())
	if err != nil {
		return
	}
	type line struct {
		name string
		pct  float64
		st   *store.MonthStat
	}
	var lines []line
	var up, down, downSec int64
	inc := 0
	for _, m := range mons {
		if m.Type == "group" {
			continue
		}
		st := stats[m.ID]
		if st == nil || st.Up+st.Down == 0 {
			continue
		}
		up += st.Up
		down += st.Down
		inc += st.Incidents
		downSec += st.DownSec
		lines = append(lines, line{m.Name, 100 * float64(st.Up) / float64(st.Up+st.Down), st})
	}
	label, kind := monthLabel(lang, from), "mail.monthly."
	if weekly {
		label, kind = weekLabel(lang, from, to), "mail.weekly."
	}
	subject = i18n.T(lang, "mail.monthly.subject", brand.Name, label)
	heading := i18n.T(lang, "mail.monthly.heading", label)
	var notes []string
	var rows []notify.Row
	if up+down == 0 {
		notes = append(notes, i18n.T(lang, "mail.monthly.nodata"))
	} else {
		notes = append(notes, i18n.T(lang, "mail.monthly.overall", pctText(lang, 100*float64(up)/float64(up+down)), len(lines)))
		if inc == 0 && downSec == 0 {
			notes = append(notes, i18n.T(lang, kind+"clean"))
		} else {
			notes = append(notes, i18n.T(lang, "mail.monthly.incidents", inc, i18n.Duration(lang, time.Duration(downSec)*time.Second)))
		}
		sort.SliceStable(lines, func(i, j int) bool { return lines[i].pct < lines[j].pct })
		for i, l := range lines {
			if i >= monthlyWorstMax || l.pct >= 100 {
				break
			}
			rows = append(rows, notify.Row{Label: l.name, Value: i18n.T(lang, "mail.monthly.row",
				pctText(lang, l.pct), l.st.Incidents, i18n.Duration(lang, time.Duration(l.st.DownSec)*time.Second))})
		}
	}
	notes = append(notes, i18n.T(lang, kind+"off"))
	link := s.backgroundBase(ctx)
	var b strings.Builder
	b.WriteString(heading + "\n\n")
	for _, n := range notes[:len(notes)-1] {
		b.WriteString(n + "\n")
	}
	if len(rows) > 0 {
		b.WriteString("\n" + i18n.T(lang, "mail.monthly.worst") + ":\n")
		for _, r := range rows {
			b.WriteString("- " + r.Label + ": " + r.Value + "\n")
		}
	}
	if link != "" {
		b.WriteString("\n" + link + "\n")
	}
	b.WriteString("\n" + notes[len(notes)-1] + "\n")
	open := ""
	if link != "" {
		open = i18n.T(lang, "mail.monthly.open")
	}
	html = notify.RenderMail(lang, i18n.T(lang, kind+"status"), heading, notes, rows, link, open)
	return subject, b.String(), html, nil
}

// backgroundBase istek dışında (arka plan) e-posta bağlantısı kökü: BASE_URL,
// yoksa öğrenilmiş ilk adres (https önce); yoksa boş (bağlantısız e-posta).
func (s *Server) backgroundBase(ctx context.Context) string {
	if s.BaseURL != "" {
		return strings.TrimRight(s.BaseURL, "/")
	}
	k := &s.origins
	k.mu.Lock()
	defer k.mu.Unlock()
	k.load(ctx, s)
	for _, o := range k.list {
		if strings.HasPrefix(o, "https://") {
			return o
		}
	}
	if len(k.list) > 0 {
		return k.list[0]
	}
	return ""
}
