package metrics

import (
	"regexp"
	"slices"
	"strings"
	"time"
)

// Çekirdek günlüğündeki hata satırı türleri (HostEvent.Kind).
const (
	HostEventIOError  = "io_error"  // blok aygıtında G/Ç hatası (konu: aygıt)
	HostEventFSError  = "fs_error"  // dosya sistemi hatası / bozulma (konu: aygıt)
	HostEventHungTask = "hung_task" // süreç D durumunda takıldı (konu: süreç)
	HostEventMCE      = "mce"       // donanım (Machine Check) hatası
	HostEventSegfault = "segfault"  // süreç bellek hatasıyla çöktü (konu: süreç)
)

// KernelEventKinds ajanın /dev/kmsg'den çıkardığı hata türleri.
var KernelEventKinds = []string{HostEventIOError, HostEventFSError, HostEventHungTask, HostEventMCE, HostEventSegfault}

// Sıra önemli: dosya sistemi satırları "I/O error" da içerebilir, önce bakılır.
var kmsgRules = []struct {
	kind string
	re   *regexp.Regexp
}{
	{HostEventFSError, regexp.MustCompile(`EXT[234]-fs error \(device ([^)]+)\)`)},
	{HostEventFSError, regexp.MustCompile(`XFS \(([^)]+)\): (?:Corruption|metadata I/O error|Metadata corruption|log I/O error)`)},
	{HostEventFSError, regexp.MustCompile(`BTRFS (?:error|critical) \(device ([^)]+?)(?:: state [A-Z]+)?\)`)},
	{HostEventIOError, regexp.MustCompile(`(?:I/O error|critical medium error|critical target error), dev ([^\s,]+)`)},
	{HostEventIOError, regexp.MustCompile(`Buffer I/O error on (?:dev|device) ([^\s,]+)`)},
	{HostEventHungTask, regexp.MustCompile(`task (\S+?):\d+ blocked for more than \d+ seconds`)},
	{HostEventMCE, regexp.MustCompile(`(?:Machine check events logged|\[Hardware Error\]|Machine Check Exception)()`)},
	{HostEventSegfault, regexp.MustCompile(`^(\S+?)\[\d+\]: segfault at`)},
}

type kernelHit struct {
	kind, subject, text string
}

// parseKernelLine /dev/kmsg kaydını ("öncelik,sıra,zaman,bayrak;ileti\n devam")
// hata türüne çevirir; tanınmayan satırda ok=false.
func parseKernelLine(rec string) (kernelHit, bool) {
	if i := strings.IndexByte(rec, ';'); i >= 0 {
		rec = rec[i+1:]
	}
	if i := strings.IndexByte(rec, '\n'); i >= 0 {
		rec = rec[:i] // devam satırları (SUBSYSTEM= vb.) alınmaz
	}
	rec = strings.TrimSpace(rec)
	for _, r := range kmsgRules {
		if m := r.re.FindStringSubmatch(rec); m != nil {
			return kernelHit{kind: r.kind, subject: m[1], text: clip(rec)}, true
		}
	}
	return kernelHit{}, false
}

// kernelEvents aynı (tür, konu) satırlarını tek olayda sayar; metin ilk satırdır.
func kernelEvents(hits []kernelHit, now time.Time) []HostEvent {
	var out []HostEvent
	for _, h := range hits {
		if i := slices.IndexFunc(out, func(e HostEvent) bool { return e.Kind == h.kind && e.Subject == h.subject }); i >= 0 {
			out[i].Count++
			continue
		}
		out = append(out, HostEvent{Time: now.Unix(), Kind: h.kind, Subject: h.subject, Count: 1, Text: h.text})
	}
	return out
}
