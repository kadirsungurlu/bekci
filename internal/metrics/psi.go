package metrics

import (
	"strconv"
	"strings"
)

// parsePSI /proc/pressure/* içeriğinden "some" satırının avg60 değerini
// okur (ÜRÜN-117): "some avg10=0.12 avg60=3.40 avg300=1.00 total=123".
func parsePSI(b []byte) (float64, bool) {
	for _, ln := range strings.Split(string(b), "\n") {
		f := strings.Fields(ln)
		if len(f) == 0 || f[0] != "some" {
			continue
		}
		for _, kv := range f[1:] {
			if v, ok := strings.CutPrefix(kv, "avg60="); ok {
				x, err := strconv.ParseFloat(v, 64)
				if err != nil || x < 0 {
					return 0, false
				}
				return min(x, 100), true
			}
		}
	}
	return 0, false
}
