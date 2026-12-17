package check

import (
	"bufio"
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Prometheus/OpenMetrics metrik eşiği (ÜRÜN-100): http türünde prom_metric
// doluysa yanıt gövdesi Prometheus metin biçimi olarak okunur; seçiciye uyan
// her örnek prom_op prom_value koşulunu sağlamalıdır. Uyan örnek yoksa ya da
// biri koşulu sağlamıyorsa izleyici kapalı sayılır.
//
// Seçici: ad ya da ad{etiket="değer",etiket2!="değer"} (yalnız = ve !=).
// Hedeften okunan gerçek değer iletiye YAZILMAZ (evalJSON ile aynı ilke).

// PromSelectorMax seçici metni için üst sınır.
const PromSelectorMax = 500

var promOps = map[string]bool{"==": true, "!=": true, ">": true, ">=": true, "<": true, "<=": true}

type promMatcher struct {
	name, value string
	neg         bool
}

type promSelector struct {
	name     string
	matchers []promMatcher
}

func isPromNameChar(c byte, first bool) bool {
	return c == '_' || c == ':' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (!first && c >= '0' && c <= '9')
}

func isLabelNameChar(c byte, first bool) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (!first && c >= '0' && c <= '9')
}

// readName s'nin başındaki adı okur.
func readName(s string, label bool) (string, string) {
	i := 0
	for i < len(s) {
		ok := isPromNameChar(s[i], i == 0)
		if label {
			ok = isLabelNameChar(s[i], i == 0)
		}
		if !ok {
			break
		}
		i++
	}
	return s[:i], s[i:]
}

// readQuoted s "..." ile başlıyorsa kaçışları çözüp kalanla döner.
func readQuoted(s string) (string, string, bool) {
	if s == "" || s[0] != '"' {
		return "", s, false
	}
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		switch c := s[i]; c {
		case '\\':
			if i+1 >= len(s) {
				return "", s, false
			}
			i++
			switch s[i] {
			case 'n':
				b.WriteByte('\n')
			default:
				b.WriteByte(s[i])
			}
		case '"':
			return b.String(), s[i+1:], true
		default:
			b.WriteByte(c)
		}
	}
	return "", s, false
}

// parseLabels "{...}" bloğunu okur (s '{' ile başlar). sel true ise != da kabul edilir.
func parseLabels(s string, sel bool) ([]promMatcher, string, bool) {
	s = strings.TrimLeft(s[1:], " \t")
	var out []promMatcher
	for {
		if strings.HasPrefix(s, "}") {
			return out, s[1:], true
		}
		var m promMatcher
		var name string
		name, s = readName(s, false)
		if name == "" {
			// OpenMetrics/2.x tırnaklı etiket adı
			var ok bool
			if name, s, ok = readQuoted(s); !ok || name == "" {
				return nil, s, false
			}
		}
		m.name = name
		s = strings.TrimLeft(s, " \t")
		switch {
		case sel && strings.HasPrefix(s, "!="):
			m.neg, s = true, s[2:]
		case strings.HasPrefix(s, "="):
			s = s[1:]
		default:
			return nil, s, false
		}
		s = strings.TrimLeft(s, " \t")
		v, rest, ok := readQuoted(s)
		if !ok {
			return nil, s, false
		}
		m.value = v
		out = append(out, m)
		s = strings.TrimLeft(rest, " \t")
		if strings.HasPrefix(s, ",") {
			s = strings.TrimLeft(s[1:], " \t")
		}
	}
}

func parsePromSelector(s string) (promSelector, bool) {
	s = strings.TrimSpace(s)
	name, rest := readName(s, false)
	if name == "" {
		return promSelector{}, false
	}
	sel := promSelector{name: name}
	rest = strings.TrimLeft(rest, " \t")
	if rest == "" {
		return sel, true
	}
	if rest[0] != '{' {
		return promSelector{}, false
	}
	ms, rest, ok := parseLabels(rest, true)
	if !ok || strings.TrimSpace(rest) != "" {
		return promSelector{}, false
	}
	sel.matchers = ms
	return sel, true
}

func normalizePrometheus(c *HTTPConfig) error {
	c.PromMetric = strings.TrimSpace(c.PromMetric)
	c.PromValue = strings.TrimSpace(c.PromValue)
	if c.PromMetric == "" {
		c.PromOp, c.PromValue = "", ""
		return nil
	}
	if len(c.PromMetric) > PromSelectorMax {
		return invalid("Prometheus seçicisi en fazla %d karakter olabilir", PromSelectorMax)
	}
	if _, ok := parsePromSelector(c.PromMetric); !ok {
		return invalid("Prometheus seçicisi geçersiz (ör. up{job=\"api\"})")
	}
	if c.PromOp == "" {
		c.PromOp = "=="
	}
	if !promOps[c.PromOp] {
		return invalid("Geçersiz Prometheus karşılaştırması: %s", c.PromOp)
	}
	if _, err := parsePromFloat(c.PromValue); err != nil {
		return invalid("Prometheus eşik değeri sayı olmalı")
	}
	return nil
}

func parsePromFloat(s string) (float64, error) {
	switch s {
	case "+Inf", "Inf":
		return math.Inf(1), nil
	case "-Inf":
		return math.Inf(-1), nil
	case "NaN":
		return math.NaN(), nil
	}
	return strconv.ParseFloat(s, 64)
}

func promCompare(op string, got, exp float64) bool {
	switch op {
	case "==":
		return got == exp
	case "!=":
		return got != exp
	case ">":
		return got > exp
	case ">=":
		return got >= exp
	case "<":
		return got < exp
	case "<=":
		return got <= exp
	}
	return false
}

// promSample bir örnek satırını ayrıştırır: ad{etiketler} değer [zaman].
func promSample(line string) (string, []promMatcher, float64, bool) {
	name, rest := readName(line, false)
	var labels []promMatcher
	if strings.HasPrefix(rest, "{") {
		var ok bool
		if labels, rest, ok = parseLabels(rest, false); !ok {
			return "", nil, 0, false
		}
		if name == "" {
			// 2.x biçimi: {"ad", etiket="..."} - ad tırnaklı ilk öğe; desteklenmez.
			return "", nil, 0, false
		}
	}
	if name == "" {
		return "", nil, 0, false
	}
	f := strings.Fields(rest)
	if len(f) == 0 {
		return "", nil, 0, false
	}
	v, err := parsePromFloat(f[0])
	if err != nil {
		return "", nil, 0, false
	}
	return name, labels, v, true
}

func (s promSelector) match(name string, labels []promMatcher) bool {
	if name != s.name {
		return false
	}
	for _, m := range s.matchers {
		val := ""
		for _, l := range labels {
			if l.name == m.name {
				val = l.value
				break
			}
		}
		if (val == m.value) == m.neg {
			return false
		}
	}
	return true
}

// evalProm gövdeyi denetler; sorun yoksa (true, "").
func evalProm(body []byte, selector, op, expected string) (bool, string) {
	sel, ok := parsePromSelector(selector)
	if !ok {
		return false, "Prometheus seçicisi geçersiz (ör. up{job=\"api\"})"
	}
	exp, err := parsePromFloat(strings.TrimSpace(expected))
	if err != nil {
		return false, "Prometheus eşik değeri sayı olmalı"
	}
	sc := bufio.NewScanner(bytes.NewReader(body))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	total, bad := 0, 0
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		name, labels, v, ok := promSample(line)
		if !ok || !sel.match(name, labels) {
			continue
		}
		total++
		if !promCompare(op, v, exp) {
			bad++
		}
	}
	if total == 0 {
		return false, fmt.Sprintf("Prometheus: %s metriği bulunamadı", selector)
	}
	if bad > 0 {
		return false, fmt.Sprintf("Prometheus: %s koşulu sağlamadı, %d/%d seri (beklenen: %s %s)", selector, bad, total, op, expected)
	}
	return true, ""
}
