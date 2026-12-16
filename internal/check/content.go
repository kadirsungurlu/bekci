package check

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Sayfa içeriği değişti (ÜRÜN-26) -------------------------------------------------------
//
// http izleyicisinde content_change açıksa başarılı yanıtın gövdesinin (ya da
// content_regex verilmişse ilk eşleşmenin; grup varsa ilk grubun) SHA-256 özeti
// Result.Content'e yazılır. Karşılaştırma ve bildirim motorda (engine/content.go):
// özet değişince bir kez bildirim gider, monitör durumu etkilenmez.

// ContentRegexMax content_regex için en fazla uzunluk.
const ContentRegexMax = 500

// ContentExcerptMax bildirimdeki eski/yeni özet metninin en fazla rune sayısı.
const ContentExcerptMax = 160

// ContentSum seçilen içeriğin özeti.
type ContentSum struct {
	Hash    string // seçilen metnin SHA-256 (hex)
	Excerpt string // boşlukları sadeleştirilmiş kısa metin (bildirim için)
	Mode    string // seçim kipi: "body" ya da "re:" + ifade (değişince taban yenilenir)
}

// contentSum gövdeden özeti üretir; regex eşleşmezse nil (karşılaştırma yapılmaz).
func contentSum(body []byte, expr string) *ContentSum {
	sel, mode := body, "body"
	if expr != "" {
		re, err := regexp.Compile(expr)
		if err != nil {
			return nil
		}
		m := re.FindSubmatch(body)
		if m == nil {
			return nil
		}
		sel = m[0]
		if len(m) > 1 {
			sel = m[1]
		}
		mode = "re:" + expr
	}
	h := sha256.Sum256(sel)
	return &ContentSum{Hash: hex.EncodeToString(h[:]), Excerpt: contentExcerpt(sel), Mode: mode}
}

// contentExcerpt metni tek satıra indirip ContentExcerptMax rune ile sınırlar.
func contentExcerpt(b []byte) string {
	if len(b) > 16*ContentExcerptMax {
		b = b[:16*ContentExcerptMax]
	}
	s := strings.Join(strings.Fields(strings.ToValidUTF8(string(b), "")), " ")
	if utf8.RuneCountInString(s) > ContentExcerptMax {
		r := []rune(s)
		s = string(r[:ContentExcerptMax]) + "…"
	}
	return s
}
