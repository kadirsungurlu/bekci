package metrics

import "strings"

// ÜRÜN-134: dosya sistemi salt okunura düştü. Çekirdek G/Ç ya da dosya
// sistemi hatasında (ext4 errors=remount-ro, XFS kapanması) bölümü salt
// okunura çevirir; uygulamalar yazamaz ama disk dolu görünmez.

// roFS doğası gereği salt okunur dosya sistemleri: hiç sayılmaz.
var roFS = map[string]bool{"iso9660": true, "squashfs": true, "erofs": true, "cramfs": true, "udf": true, "romfs": true}

// firstOpt virgüllü seçenek dizisinin ilki ("ro,relatime" -> "ro").
func firstOpt(s string) string {
	o, _, _ := strings.Cut(s, ",")
	return o
}

// parseFstabRW fstab'da yazılabilir tanımlı bağlama noktaları (seçeneklerde
// "ro" yok, takas ve noauto değil).
func parseFstabRW(data string) map[string]bool {
	out := map[string]bool{}
	for line := range strings.SplitSeq(data, "\n") {
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		f := strings.Fields(line)
		if len(f) < 3 || f[1] == "none" || f[2] == "swap" || roFS[f[2]] {
			continue
		}
		opts := "defaults"
		if len(f) > 3 {
			opts = f[3]
		}
		rw := true
		for o := range strings.SplitSeq(opts, ",") {
			if o == "ro" || o == "noauto" {
				rw = false
			}
		}
		if rw {
			out[unescapeMount(f[1])] = true
		}
	}
	return out
}

// roMounts yazılabilir olması beklenirken salt okunur bağlı bölümler:
// bu ajan çalışırken rw görülmüş ya da fstab'da rw tanımlı. Kasıtlı salt
// okunur bağlamalar (ro ile açılmış yedek diski, ISO) böylece sayılmaz. c.mu Collect'te tutulur;
// burada yeniden kilitlenmez (kilitlenirse ajan ilk örnekte sonsuza dek takılır).
func (c *Collector) roMounts(disks []Disk, fstab map[string]bool) []string {
	if c.seenRW == nil {
		c.seenRW = map[string]bool{}
	}
	out := []string{}
	for _, d := range disks {
		switch {
		case roFS[d.FS]:
		case !d.ReadOnly:
			c.seenRW[d.Mount] = true
		case c.seenRW[d.Mount] || fstab[d.Mount]:
			out = append(out, d.Mount)
		}
	}
	return out
}
