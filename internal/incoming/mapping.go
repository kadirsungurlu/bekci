package incoming

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// SourceCustom, alan eşlemesiyle çözülen genel JSON gövdesi (ÜRÜN-97).
const SourceCustom = "custom"

// MaxPathRunes bir JSON yolunun en çok uzunluğu.
const MaxPathRunes = 200

// DefaultResolvedValues durum alanında "düzeldi" sayılan değerler (küçük harf).
var DefaultResolvedValues = []string{"resolved", "ok", "recovered", "resolve", "closed", "up", "normal", "0"}

// Mapping, Alertmanager/Grafana biçiminde olmayan bir gövdenin alanlarını
// gösteren nokta ayrımlı yollar (ör. "event.status", "items.0.title").
// Boş yol = kullanılmaz; Alerts boşsa kök: dizi ise her öğe, değilse tek uyarı.
type Mapping struct {
	Alerts      string
	Status      string
	Resolved    []string // durum değeri bunlardan biriyse resolved (büyük/küçük harf duyarsız)
	Title       string
	Message     string
	Fingerprint string
	Severity    string
	URL         string
}

// Active, en az bir yol doluysa eşleme kullanılır.
func (m Mapping) Active() bool {
	return m.Alerts != "" || m.Status != "" || m.Title != "" || m.Message != "" ||
		m.Fingerprint != "" || m.Severity != "" || m.URL != ""
}

// ValidPath yol sözdizimini denetler: boş olmayan, boşluksuz parçalar.
func ValidPath(p string) bool {
	if p == "" {
		return true
	}
	if utf8.RuneCountInString(p) > MaxPathRunes || strings.ContainsAny(p, " \t\r\n") {
		return false
	}
	for _, s := range strings.Split(p, ".") {
		if s == "" {
			return false
		}
	}
	return true
}

// lookup, yolu çözülmüş JSON değerinde izler; sayısal parça dizi indisidir.
func lookup(v any, path string) (any, bool) {
	if path == "" {
		return v, true
	}
	for _, seg := range strings.Split(path, ".") {
		switch x := v.(type) {
		case map[string]any:
			n, ok := x[seg]
			if !ok {
				return nil, false
			}
			v = n
		case []any:
			i, err := strconv.Atoi(seg)
			if err != nil || i < 0 || i >= len(x) {
				return nil, false
			}
			v = x[i]
		default:
			return nil, false
		}
	}
	return v, true
}

// scalar, dizgi/sayı/mantıksal değeri metne çevirir; nesne ve dizi için "".
func scalar(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case bool:
		return strconv.FormatBool(x)
	}
	return ""
}

func str(v any, path string) string {
	if path == "" {
		return ""
	}
	x, ok := lookup(v, path)
	if !ok {
		return ""
	}
	return strings.TrimSpace(scalar(x))
}

// flatten, nesnenin skaler alanlarını "a.b" adlarıyla etiket yapar (en çok MaxKeys).
func flatten(v any, prefix string, out map[string]string, depth int) {
	if depth > 4 || len(out) >= MaxKeys {
		return
	}
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if len(out) >= MaxKeys {
			return
		}
		name := k
		if prefix != "" {
			name = prefix + "." + k
		}
		switch x := m[k].(type) {
		case map[string]any:
			flatten(x, name, out, depth+1)
		case []any, nil:
		default:
			out[name] = scalar(x)
		}
	}
}

// ParseMapped, genel JSON gövdesini eşlemeyle uyarılara çevirir.
// Parmak izi yolu yoksa başlıktan türetilir (aynı başlık = aynı olay).
func ParseMapped(body []byte, m Mapping) (*Payload, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, ErrEmpty
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var root any
	if err := dec.Decode(&root); err != nil {
		return nil, ErrInvalidJSON
	}
	base, ok := lookup(root, m.Alerts)
	if !ok {
		return nil, ErrNoAlerts
	}
	var items []any
	if arr, isArr := base.([]any); isArr {
		items = arr
	} else {
		items = []any{base}
	}
	if len(items) == 0 {
		return nil, ErrNoAlerts
	}
	if len(items) > MaxAlerts {
		return nil, ErrTooManyAlerts
	}
	resolved := m.Resolved
	if len(resolved) == 0 {
		resolved = DefaultResolvedValues
	}
	p := &Payload{Source: SourceCustom, Alerts: make([]Alert, 0, len(items))}
	for i, it := range items {
		a, err := mapAlert(it, m, resolved)
		if err != nil {
			return nil, fmt.Errorf("alert %d: %w", i, err)
		}
		p.Alerts = append(p.Alerts, a)
	}
	return p, nil
}

func mapAlert(it any, m Mapping, resolved []string) (Alert, error) {
	if _, ok := it.(map[string]any); !ok {
		return Alert{}, ErrNoAlerts
	}
	a := Alert{Status: StatusFiring}
	if st := strings.ToLower(str(it, m.Status)); st != "" {
		for _, r := range resolved {
			if st == strings.ToLower(strings.TrimSpace(r)) {
				a.Status = StatusResolved
				break
			}
		}
	}
	raw := map[string]string{}
	flatten(it, "", raw, 0)
	var t1 bool
	a.Labels, t1 = clipMap(raw)
	a.Annotations = map[string]string{}
	a.Truncated = t1

	a.Title = str(it, m.Title)
	if a.Title == "" {
		a.Title = DefaultTitle
	}
	a.Title = clip(oneLine(a.Title), MaxTitleRunes)
	msg := str(it, m.Message)
	if utf8.RuneCountInString(msg) > MaxMsgRunes {
		msg = clip(msg, MaxMsgRunes)
		a.Truncated = true
	}
	a.Message = msg

	a.Severity = strings.ToLower(str(it, m.Severity))
	if a.Severity == "" {
		a.Severity = DefaultSev
	}
	a.Severity = clip(a.Severity, 64)
	if a.Labels["severity"] == "" {
		a.Labels["severity"] = a.Severity
	}
	if a.Labels["alertname"] == "" {
		a.Labels["alertname"] = a.Title
	}

	fp := str(it, m.Fingerprint)
	if fp == "" || utf8.RuneCountInString(fp) > MaxKeyRunes {
		src := fp
		if src == "" {
			src = a.Title
		}
		fp = Fingerprint(map[string]string{"fingerprint": src})
	}
	a.Fingerprint = fp
	a.GeneratorURL = safeURL(str(it, m.URL))
	return a, nil
}
