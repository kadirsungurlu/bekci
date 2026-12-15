package check

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

// Çok adımlı HTTP denetiminin (http_steps, ÜRÜN-15) yer tutucuları.
// Sözdizimi: {{ad}} önceki adımda çekilen değişken, {{secret.ad}} gizli değer;
// {{raw:...}} kaçışsız. Kaçış kuralları (D5): URL'de sorgu kaçışı, JSON
// gövdede JSON dizesi kaçışı, başlıkta ham ama CR/LF yasak.

var (
	stepPlaceholderRe = regexp.MustCompile(`\{\{([^{}]*)\}\}`)
	stepRefRe         = regexp.MustCompile(`^(raw:)?(secret\.)?([a-z_][a-z0-9_]{0,31})$`)
	stepVarNameRe     = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,31}$`)
)

// stepRef ayrıştırılmış tek yer tutucu.
type stepRef struct {
	raw    bool
	secret bool
	name   string
}

func parseStepRef(inner string) (stepRef, bool) {
	m := stepRefRe.FindStringSubmatch(strings.TrimSpace(inner))
	if m == nil {
		return stepRef{}, false
	}
	return stepRef{raw: m[1] != "", secret: m[2] != "", name: m[3]}, true
}

// stepRefs metindeki yer tutucuları döner; geçersiz olanın ham metnini bad'e yazar.
func stepRefs(s string) (refs []stepRef, bad string) {
	for _, m := range stepPlaceholderRe.FindAllStringSubmatch(s, -1) {
		r, ok := parseStepRef(m[1])
		if !ok {
			return nil, m[0]
		}
		refs = append(refs, r)
	}
	return refs, ""
}

// stepDummy doğrulamada yer tutucuların yerine konan örnek değer (URL ve
// başlık sözdizimini denetlemek için).
func stepDummy(s string) string {
	return stepPlaceholderRe.ReplaceAllString(s, "x")
}

// stepBodyIsJSON gövde şablonu (yer tutucular örnek değerle) geçerli JSON mu?
// Değer tırnak içinde yazılacağından örnek değer kaçışsız "x".
func stepBodyIsJSON(body string) bool {
	return body != "" && json.Valid([]byte(stepDummy(body)))
}

// stepVarError çözümde bulunamayan ya da uygun olmayan değer.
type stepVarError struct{ msg string }

func (e stepVarError) Error() string { return e.msg }

// stepResolver çalışma anındaki değerler.
type stepResolver struct {
	vars    map[string]string
	secrets map[string]string
}

func (r stepResolver) value(ref stepRef) (string, bool) {
	if ref.secret {
		v, ok := r.secrets[ref.name]
		return v, ok
	}
	v, ok := r.vars[ref.name]
	return v, ok
}

// expand s içindeki yer tutucuları esc ile kaçışlayarak yerine koyar.
func (r stepResolver) expand(s string, esc func(string) (string, error)) (string, error) {
	var firstErr error
	out := stepPlaceholderRe.ReplaceAllStringFunc(s, func(m string) string {
		if firstErr != nil {
			return ""
		}
		ref, ok := parseStepRef(m[2 : len(m)-2])
		if !ok {
			firstErr = stepVarError{"Geçersiz yer tutucu: " + m}
			return ""
		}
		v, ok := r.value(ref)
		if !ok {
			firstErr = stepVarError{"Değişken tanımlı değil: " + ref.name}
			return ""
		}
		if ref.raw {
			return v
		}
		ev, err := esc(v)
		if err != nil {
			firstErr = err
			return ""
		}
		return ev
	})
	if firstErr != nil {
		return "", firstErr
	}
	return out, nil
}

func (r stepResolver) url(s string) (string, error) {
	return r.expand(s, func(v string) (string, error) { return url.QueryEscape(v), nil })
}

func (r stepResolver) headers(s string) (string, error) {
	// raw dahil başlıkta satır sonu yasak: başlık enjeksiyonu.
	out, err := r.expand(s, func(v string) (string, error) { return v, nil })
	if err != nil {
		return "", err
	}
	for _, m := range stepPlaceholderRe.FindAllStringSubmatch(s, -1) {
		ref, _ := parseStepRef(m[1])
		if v, _ := r.value(ref); strings.ContainsAny(v, "\r\n") {
			return "", stepVarError{"Başlıkta kullanılan değer satır sonu içeriyor: " + ref.name}
		}
	}
	return out, nil
}

func (r stepResolver) body(s string) (string, error) {
	if !stepBodyIsJSON(s) {
		return r.expand(s, func(v string) (string, error) { return v, nil })
	}
	return r.expand(s, func(v string) (string, error) {
		b, _ := json.Marshal(v)
		return string(b[1 : len(b)-1]), nil // tırnaklar şablonda
	})
}
