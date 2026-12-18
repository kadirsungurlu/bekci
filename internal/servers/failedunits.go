package servers

import (
	"path"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Zaman çizelgesi: servis dışı systemd birimi (timer, mount, socket...)
// başarısız oldu / düzeldi (ÜRÜN-95). Servis birimleri envanterden
// service_failed/service_recovered olarak zaten yazılır; burada atlanır.
const (
	EventUnitFailed    = "unit_failed"
	EventUnitRecovered = "unit_recovered"
)

// UnitFilterValid kural süzgecinde kullanılabilen karakterler: systemd birim
// adı karakterleri, Windows hizmet adlarındaki $ (MSSQL$SQLEXPRESS) ile * ?
// kalıp işaretleri.
func UnitFilterValid(f string) bool {
	if f == "" || len([]rune(f)) > metrics.MaxText {
		return false
	}
	for _, r := range f {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("@._:-\\*?$", r):
		default:
			return false
		}
	}
	_, err := path.Match(f, "x")
	return err == nil
}

// unitMatches birim adının süzgece uyup uymadığı: boş süzgeç hepsi; * ya da
// ? içeren süzgeç kalıp; değilse tam ad ya da "<süzgeç>.service".
func unitMatches(filter, name string) bool {
	switch {
	case filter == "":
		return true
	case strings.ContainsAny(filter, "*?"):
		ok, _ := path.Match(filter, name)
		return ok
	}
	return name == filter || name == filter+".service"
}

func matchUnits(list []string, filter string) []string {
	if filter == "" {
		return list
	}
	var out []string
	for _, n := range list {
		if unitMatches(filter, n) {
			out = append(out, n)
		}
	}
	return out
}

// unitList olay ve bildirimde gösterilen birim listesi (MaxText sınırında).
func unitList(list []string) string {
	s := ""
	for i, n := range list {
		next := s
		if i > 0 {
			next += ", "
		}
		next += n
		if len([]rune(next)) > metrics.MaxText-4 {
			return s + ", ..."
		}
		s = next
	}
	return s
}

// unitChanges iki örnek arasındaki servis dışı birim değişiklikleri.
// Önceki örnek bilinmiyorsa (açılış, eski ajan) olay üretilmez.
func unitChanges(id int64, prev, next point, t int64) []store.TimelineEvent {
	if !prev.hasFailed || !next.hasFailed {
		return nil
	}
	was := map[string]bool{}
	for _, n := range prev.failed {
		was[n] = true
	}
	var out []store.TimelineEvent
	for _, n := range next.failed {
		if !was[n] && !strings.HasSuffix(n, ".service") {
			out = append(out, timelineEvent(id, t, EventUnitFailed, n, store.EventError, nil))
		}
		delete(was, n)
	}
	for n := range was {
		if !strings.HasSuffix(n, ".service") {
			out = append(out, timelineEvent(id, t, EventUnitRecovered, n, store.EventInfo, nil))
		}
	}
	return out
}
