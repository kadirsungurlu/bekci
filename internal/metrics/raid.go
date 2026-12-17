package metrics

import (
	"regexp"
	"sort"
	"strings"
)

// RAID dizisi durumları (ÜRÜN-116). Bozuk sayılanlar: degraded, recovering,
// failed; resync/check (eşleme, denetim) sağlıklı dizide olağan bakımdır.
const (
	RaidOK         = "ok"
	RaidDegraded   = "degraded"
	RaidRecovering = "recovering"
	RaidResync     = "resync"
	RaidFailed     = "failed"
)

// MaxRaid örnekte taşınan en çok dizi/havuz.
const MaxRaid = 32

// RaidArray bir Linux md dizisi ya da ZFS havuzunun sağlığı.
type RaidArray struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`             // md | zfs
	State  string `json:"state"`            // ok | degraded | recovering | resync | failed
	Detail string `json:"detail,omitempty"` // ör. "raid1 [2/1] [U_] recovery 12.6%" ya da ZFS sağlığı
}

// Bad dizinin dikkat isteyip istemediği (kural ve rozet).
func (r RaidArray) Bad() bool {
	return r.State == RaidDegraded || r.State == RaidRecovering || r.State == RaidFailed
}

var (
	mdHead     = regexp.MustCompile(`^(md[\w/-]*)\s*:\s*(\S+)\s*(.*)$`)
	mdCount    = regexp.MustCompile(`\[(\d+)/(\d+)\]\s*\[([U_]+)\]`)
	mdProgress = regexp.MustCompile(`\b(recovery|resync|reshape|check|repair)\s*=\s*([\d.]+%)`)
	mdDelayed  = regexp.MustCompile(`\b(recovery|resync)\s*=\s*(DELAYED|PENDING)`)
)

// parseMdstat /proc/mdstat içeriğinden dizileri çıkarır.
func parseMdstat(s string) []RaidArray {
	var out []RaidArray
	var cur *RaidArray
	var degraded, recovering bool
	var progress string
	flush := func() {
		if cur == nil {
			return
		}
		switch {
		case cur.State == RaidFailed:
		case recovering:
			cur.State = RaidRecovering
		case degraded:
			cur.State = RaidDegraded
		case progress != "":
			cur.State = RaidResync
		}
		if progress != "" {
			cur.Detail = strings.TrimSpace(cur.Detail + " " + progress)
		}
		out = append(out, *cur)
		cur = nil
	}
	for _, line := range strings.Split(s, "\n") {
		if m := mdHead.FindStringSubmatch(line); m != nil && !strings.HasPrefix(line, " ") {
			flush()
			cur = &RaidArray{Name: m[1], Kind: "md", State: RaidOK}
			degraded, recovering, progress = false, false, ""
			f := strings.Fields(m[3])
			if m[2] == "inactive" {
				cur.State = RaidFailed
				cur.Detail = "inactive"
			} else if len(f) > 0 {
				i := 0
				if f[0] == "(auto-read-only)" || f[0] == "(read-only)" {
					i++
				}
				if i < len(f) && !strings.Contains(f[i], "[") {
					cur.Detail = f[i] // seviye: raid1, raid5...
				}
			}
			if strings.Contains(m[3], "(F)") {
				degraded = true
			}
			continue
		}
		if cur == nil {
			continue
		}
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		if c := mdCount.FindStringSubmatch(line); c != nil {
			cur.Detail = strings.TrimSpace(cur.Detail + " [" + c[1] + "/" + c[2] + "] [" + c[3] + "]")
			if c[1] != c[2] || strings.Contains(c[3], "_") {
				degraded = true
			}
		}
		if p := mdProgress.FindStringSubmatch(line); p != nil {
			progress = p[1] + " " + p[2]
			if p[1] == "recovery" {
				recovering = true
			}
		} else if p := mdDelayed.FindStringSubmatch(line); p != nil {
			progress = p[1] + " " + strings.ToLower(p[2])
			if p[1] == "recovery" {
				recovering = true
			}
		}
	}
	flush()
	return out
}

// parseZpool "zpool list -H -o name,health" çıktısı (sekmeyle ayrılmış).
func parseZpool(s string) []RaidArray {
	var out []RaidArray
	for _, line := range strings.Split(s, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		h := strings.ToUpper(f[1])
		st := RaidFailed // FAULTED, UNAVAIL, SUSPENDED, OFFLINE, REMOVED
		switch h {
		case "ONLINE":
			st = RaidOK
		case "DEGRADED":
			st = RaidDegraded
		}
		out = append(out, RaidArray{Name: f[0], Kind: "zfs", State: st, Detail: h})
	}
	return out
}

// sortRaid ada göre sıralar ve sınırlar.
func sortRaid(list []RaidArray) []RaidArray {
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Kind != list[j].Kind {
			return list[i].Kind < list[j].Kind
		}
		return list[i].Name < list[j].Name
	})
	if len(list) > MaxRaid {
		list = list[:MaxRaid]
	}
	return list
}
