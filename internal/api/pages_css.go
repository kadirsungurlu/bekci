package api

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Durum sayfası özel CSS denetimi (ÜRÜN-8). CSP zaten dış kaynağı engeller
// (img/font/connect 'self'); bu süzgeç ikinci kat: HTML'e kaçış, @import ve
// dış adresli url() hiç kaydedilmez.

const maxCustomCSS = 20 * 1024

var (
	cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssEscape  = regexp.MustCompile(`\\([0-9a-fA-F]{1,6})\s?|\\(.)`)
	cssURL     = regexp.MustCompile(`(?i)\b(?:url|image-set|image|src)\(\s*(['"]?)\s*([^'")\s]*)`)
	cssBanned  = []string{"@import", "expression(", "javascript:", "vbscript:", "-moz-binding", "behavior:", "@namespace"}
)

// normCSS yorumları atar ve CSS kaçışlarını çözer (ör. @\69mport -> @import).
func normCSS(s string) string {
	s = cssComment.ReplaceAllString(s, "")
	s = cssEscape.ReplaceAllStringFunc(s, func(m string) string {
		sub := cssEscape.FindStringSubmatch(m)
		if sub[1] != "" {
			n, err := strconv.ParseUint(sub[1], 16, 32)
			if err != nil || n == 0 || n > utf8.MaxRune {
				return "�"
			}
			return string(rune(n))
		}
		return sub[2]
	})
	return strings.ToLower(s)
}

func cleanCustomCSS(in string) (string, error) {
	css := strings.TrimSpace(in)
	if css == "" {
		return "", nil
	}
	if len(css) > maxCustomCSS {
		return "", badInput("Özel CSS en fazla 20 KB olabilir")
	}
	if !utf8.ValidString(css) || strings.ContainsRune(css, 0) {
		return "", badInput("Özel CSS geçersiz karakter içeriyor")
	}
	n := normCSS(css)
	if strings.Contains(n, "<") {
		return "", badInput("Özel CSS içinde < karakteri ve HTML etiketi kullanılamaz")
	}
	for _, b := range cssBanned {
		if strings.Contains(n, b) {
			return "", badInput("Özel CSS içinde @import, expression() ve betik adresleri kullanılamaz")
		}
	}
	for _, m := range cssURL.FindAllStringSubmatch(n, -1) {
		u := m[2]
		if strings.HasPrefix(u, "data:") || u == "" && m[1] == "" {
			continue
		}
		if strings.HasPrefix(u, "/") && !strings.HasPrefix(u, "//") {
			continue
		}
		if strings.HasPrefix(u, "#") {
			continue
		}
		return "", badInput("Özel CSS içinde dış adres kullanılamaz (yalnız data: ya da / ile başlayan yerel yol)")
	}
	return css, nil
}
