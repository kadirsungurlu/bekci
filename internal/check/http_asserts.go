package check

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

// HeaderAssert tek yanıt başlığı doğrulaması (ÜRÜN-5).
//   - exists: başlık var olmalı (değer bakılmaz)
//   - equals: değerlerden biri birebir eşit (büyük/küçük harf duyarlı)
//   - contains: değerlerden biri metni içerir
//   - regex: değerlerden biri düzenli ifadeye uyar (Go RE2)
type HeaderAssert struct {
	Name  string `json:"name"`
	Op    string `json:"op"`
	Value string `json:"value,omitempty"`
}

const (
	maxHeaderAsserts   = 10
	maxHeaderAssertLen = 500
)

var headerAssertOps = map[string]bool{"exists": true, "equals": true, "contains": true, "regex": true}

// headerNameRe RFC 9110 token karakterleri.
var headerNameRe = regexp.MustCompile("^[!#$%&'*+\\-.^_`|~0-9A-Za-z]+$")

func normalizeHeaderAsserts(c *HTTPConfig) error {
	if len(c.HeaderAsserts) > maxHeaderAsserts {
		return invalid("En fazla %d başlık doğrulaması eklenebilir", maxHeaderAsserts)
	}
	out := c.HeaderAsserts[:0]
	for _, a := range c.HeaderAsserts {
		a.Name = strings.TrimSpace(a.Name)
		if a.Name == "" && strings.TrimSpace(a.Value) == "" {
			continue // boş satır
		}
		if !headerNameRe.MatchString(a.Name) || len(a.Name) > 100 {
			return invalid("Geçersiz başlık adı: %q", a.Name)
		}
		if a.Op == "" {
			a.Op = "exists"
		}
		if !headerAssertOps[a.Op] {
			return invalid("Geçersiz başlık karşılaştırması: %s", a.Op)
		}
		if len(a.Value) > maxHeaderAssertLen {
			return invalid("Başlık değeri en fazla %d karakter olabilir", maxHeaderAssertLen)
		}
		switch a.Op {
		case "exists":
			a.Value = ""
		case "regex":
			if _, err := regexp.Compile(a.Value); err != nil {
				return invalid("Geçersiz düzenli ifade (%s): %s", a.Name, err.Error())
			}
			fallthrough
		default:
			if a.Value == "" {
				return invalid("Başlık için beklenen değeri girin: %s", a.Name)
			}
		}
		out = append(out, a)
	}
	if len(out) == 0 {
		out = nil
	}
	c.HeaderAsserts = out
	return nil
}

// checkHeaderAsserts ilk başarısız doğrulamanın iletisini döndürür ("" = tümü geçti).
// Gerçek başlık değeri iletiye yazılmaz (Set-Cookie gibi gizli değerler olay
// metnine sızmasın); izinli başlıklar olay ayrıntısında zaten görünür.
func checkHeaderAsserts(h http.Header, asserts []HeaderAssert) string {
	for _, a := range asserts {
		vals := h.Values(a.Name)
		if len(vals) == 0 {
			return fmt.Sprintf("Yanıt başlığı yok: %s", a.Name)
		}
		if headerAssertOK(vals, a) {
			continue
		}
		switch a.Op {
		case "equals":
			return fmt.Sprintf("Yanıt başlığı beklenen değere eşit değil: %s = %q", a.Name, a.Value)
		case "contains":
			return fmt.Sprintf("Yanıt başlığı beklenen metni içermiyor: %s ~ %q", a.Name, a.Value)
		case "regex":
			return fmt.Sprintf("Yanıt başlığı düzenli ifadeye uymuyor: %s ~ %q", a.Name, a.Value)
		}
	}
	return ""
}

func headerAssertOK(vals []string, a HeaderAssert) bool {
	var re *regexp.Regexp
	if a.Op == "regex" {
		var err error
		if re, err = regexp.Compile(a.Value); err != nil {
			return false
		}
	}
	for _, v := range vals {
		switch a.Op {
		case "exists":
			return true
		case "equals":
			if strings.TrimSpace(v) == a.Value {
				return true
			}
		case "contains":
			if strings.Contains(v, a.Value) {
				return true
			}
		case "regex":
			if re.MatchString(v) {
				return true
			}
		}
	}
	return false
}
