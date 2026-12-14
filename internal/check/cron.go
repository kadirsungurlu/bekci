package check

import (
	"fmt"
	"strings"
	"time"
	_ "time/tzdata" // imajda tzdata olmasa da saat dilimleri çalışsın

	"github.com/robfig/cron/v3"
)

// CronParser 5 alanlı cron ifadesi (dakika saat ayın-günü ay haftanın-günü)
// ve @daily gibi kısaltmalar. Bakım pencereleri ve push monitörü ortak kullanır.
var CronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

// DefaultTimezone saat dilimi boş bırakılırsa kullanılır.
const DefaultTimezone = "Europe/Istanbul"

// Cron alanlarının adları ve izin verilen değerleri (hata mesajı için).
var (
	cronFieldNames  = [5]string{"dakika", "saat", "ayın günü", "ay", "haftanın günü"}
	cronFieldRanges = [5]string{"0-59", "0-23", "1-31", "1-12 veya JAN-DEC", "0-6 veya SUN-SAT"}
)

// CronProblem geçersiz cron ifadesinin kullanıcıya gösterilecek açıklaması.
// Kütüphanenin İngilizce hatası (ör. "expected exactly 5 fields, found 2")
// gösterilmez; alan sayısı yanlışsa beklenen biçim, değilse hatalı alan ve
// izin verilen değerler söylenir. Metinler i18n hata kataloğunda çevrilir.
func CronProblem(expr string) string {
	if strings.HasPrefix(expr, "@") {
		return "Bilinmeyen cron kısaltması: @yearly, @monthly, @weekly, @daily veya @hourly kullanılabilir"
	}
	f := strings.Fields(expr)
	if len(f) != 5 {
		return fmt.Sprintf("Cron ifadesi 5 alandan oluşmalı (dakika saat ayın-günü ay haftanın-günü); %d alan girildi", len(f))
	}
	for i := range f {
		probe := []string{"*", "*", "*", "*", "*"}
		probe[i] = f[i]
		if _, err := CronParser.Parse(strings.Join(probe, " ")); err != nil {
			return fmt.Sprintf("Cron ifadesinin %s alanı geçersiz: %s (izin verilen: %s)", cronFieldNames[i], f[i], cronFieldRanges[i])
		}
	}
	return "Cron ifadesi geçersiz"
}

// LoadLocation saat dilimini yükler; "Local" (sunucunun yerel saati) kabul edilmez.
func LoadLocation(name string) (*time.Location, error) {
	if name == "Local" {
		return nil, invalid("Geçersiz saat dilimi: %s", name)
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, invalid("Geçersiz saat dilimi: %s", name)
	}
	return loc, nil
}

// CompileCron ifadeyi saat dilimiyle derler (tz boşsa DefaultTimezone).
func CompileCron(expr, tz string) (cron.Schedule, error) {
	if tz == "" {
		tz = DefaultTimezone
	}
	loc, err := LoadLocation(tz)
	if err != nil {
		return nil, err
	}
	expr = strings.TrimSpace(expr)
	if strings.HasPrefix(expr, "TZ=") || strings.HasPrefix(expr, "CRON_TZ=") {
		return nil, invalid("Saat dilimini ifadeye değil saat dilimi alanına yazın")
	}
	s, err := CronParser.Parse(expr)
	if err != nil {
		return nil, ValidationError(CronProblem(expr))
	}
	if spec, ok := s.(*cron.SpecSchedule); ok {
		spec.Location = loc
	}
	return s, nil
}

// CronNext t'den sonraki n beklenen zaman (sonsuz döngüye karşı sıfır zamanda durur).
func CronNext(s cron.Schedule, t time.Time, n int) []time.Time {
	out := make([]time.Time, 0, n)
	for range n {
		t = s.Next(t)
		if t.IsZero() {
			break
		}
		out = append(out, t)
	}
	return out
}
