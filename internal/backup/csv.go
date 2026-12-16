package backup

// CSV ile toplu monitör: dışa aktarma (tüm monitörler, özet sütunlar) ve
// içe aktarma (basit türler). Sütunlar: name,type,target,interval,timeout,
// tags,active,description. Etiketler "ad" ya da "ad=değer", ";" ile ayrılır.
// Ayırıcı başlık satırından anlaşılır (Excel'in Türkçe ayarı ";" kullanır).

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
)

// CSVColumns dışa aktarılan sütunlar (içe aktarmada başlık adlarıyla eşlenir).
var CSVColumns = []string{"name", "type", "target", "interval", "timeout", "tags", "active", "description"}

// MaxCSVRows içe aktarmada en çok veri satırı.
const MaxCSVRows = 5000

// CSVTypes CSV ile eklenebilen türler (hedef tek bir alana sığar).
var CSVTypes = []string{"http", "tcp", "ping", "dns", "tlscert", "push"}

// CSVRow dışa aktarılacak bir monitör.
type CSVRow struct {
	Name, Type, Description string
	Config                  json.RawMessage
	Interval, Timeout       int
	Active                  bool
	Tags                    []MonitorTag
}

// CSVTarget yapılandırmadan tek satırlık hedef: url, yoksa host[:port].
func CSVTarget(typ string, cfg json.RawMessage) string {
	var c struct {
		URL  string `json:"url"`
		Host string `json:"host"`
		Port int    `json:"port"`
	}
	_ = json.Unmarshal(cfg, &c)
	if c.URL != "" {
		return c.URL
	}
	if c.Host == "" {
		return ""
	}
	if c.Port > 0 && typ != "dns" { // dns'te port DNS sunucusunundur
		return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	}
	return c.Host
}

// csvSafe hesap tablosu formül enjeksiyonunu önler (= + - @ ile başlayan
// hücre başına ' alır; içe aktarmada geri çıkarılır).
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func csvUnsafe(s string) string {
	if len(s) > 1 && s[0] == '\'' && strings.ContainsRune("=+-@\t\r", rune(s[1])) {
		return s[1:]
	}
	return s
}

// WriteCSV monitörleri UTF-8 BOM'lu CSV olarak yazar (Excel doğru açsın).
func WriteCSV(w io.Writer, rows []CSVRow) error {
	if _, err := w.Write([]byte("\ufeff")); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	if err := cw.Write(CSVColumns); err != nil {
		return err
	}
	for _, r := range rows {
		tags := make([]string, 0, len(r.Tags))
		for _, t := range r.Tags {
			if t.Value != "" {
				tags = append(tags, t.Name+"="+t.Value)
			} else {
				tags = append(tags, t.Name)
			}
		}
		timeout := ""
		if r.Timeout > 0 {
			timeout = strconv.Itoa(r.Timeout)
		}
		rec := []string{csvSafe(r.Name), r.Type, csvSafe(CSVTarget(r.Type, r.Config)), strconv.Itoa(r.Interval), timeout,
			csvSafe(strings.Join(tags, ";")), strconv.FormatBool(r.Active), csvSafe(r.Description)}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// ErrCSV dosyanın tümünü geçersiz kılan hata (başlık, biçim).
type ErrCSV struct{ Msg string }

func (e *ErrCSV) Error() string { return e.Msg }

// FromCSV CSV dosyasını içe aktarma biçimine çevirir. Hatalı satırlar
// atlananlar listesine "Satır N" adıyla girer; geri kalanı aktarılır.
func FromCSV(data []byte) (*Result, error) {
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	first, _, _ := bytes.Cut(data, []byte("\n"))
	cr := csv.NewReader(bytes.NewReader(data))
	if bytes.Count(first, []byte(";")) > bytes.Count(first, []byte(",")) {
		cr.Comma = ';'
	}
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	head, err := cr.Read()
	if err != nil {
		return nil, &ErrCSV{"CSV başlık satırı okunamadı"}
	}
	col := map[string]int{}
	for i, h := range head {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	for _, need := range []string{"name", "type", "target"} {
		if _, ok := col[need]; !ok {
			return nil, &ErrCSV{fmt.Sprintf("CSV başlığında “%s” sütunu yok", need)}
		}
	}
	res := newResult()
	res.Warnings = append(res.Warnings, "CSV ile bildirim kanalları, konumlar ve gelişmiş ayarlar aktarılmaz; gerekirse monitörü sonradan düzenleyin.")
	line := 1
	for {
		rec, err := cr.Read()
		line++
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var pe *csv.ParseError
			if errors.As(err, &pe) && pe.Line > 0 {
				line = pe.Line
			}
			res.skip("monitor", fmt.Sprintf("#%d", line), "", "CSV satırı çözülemedi")
			continue
		}
		get := func(k string) string {
			if i, ok := col[k]; ok && i < len(rec) {
				return csvUnsafe(strings.TrimSpace(rec[i]))
			}
			return ""
		}
		if strings.Join(rec, "") == "" {
			continue // boş satır
		}
		if len(res.Doc.Monitors)+len(res.Skipped) >= MaxCSVRows {
			return nil, &ErrCSV{fmt.Sprintf("CSV'de en fazla %d satır olabilir", MaxCSVRows)}
		}
		m, reason := csvMonitor(get)
		if reason != "" {
			name := get("name")
			if name == "" {
				name = fmt.Sprintf("#%d", line)
			}
			res.skip("monitor", name, get("type"), reason)
			continue
		}
		m.ID = int64(line)
		res.Doc.Monitors = append(res.Doc.Monitors, m)
	}
	return res, nil
}

func csvMonitor(get func(string) string) (Monitor, string) {
	m := Monitor{Name: get("name"), Type: strings.ToLower(get("type")), Description: get("description"),
		Active: true, Notifications: []string{}, Tags: []MonitorTag{}}
	if m.Name == "" {
		return m, "Ad boş"
	}
	target := get("target")
	cfg := map[string]any{}
	switch m.Type {
	case "http":
		cfg["url"] = target
	case "ping", "dns":
		cfg["host"] = target
	case "tcp", "tlscert":
		host, port := target, 0
		if h, p, err := net.SplitHostPort(target); err == nil {
			host = h
			port, _ = strconv.Atoi(p)
		}
		if port == 0 && m.Type == "tlscert" {
			port = 443
		}
		if port <= 0 || port > 65535 {
			return m, "Hedef ana-makine:port biçiminde olmalı"
		}
		cfg["host"], cfg["port"] = host, port
	case "push":
	case "":
		return m, "Tür boş"
	default:
		return m, fmt.Sprintf("“%s” türü CSV ile eklenemez; JSON yedeğini kullanın", m.Type)
	}
	if m.Type != "push" && target == "" {
		return m, "Hedef boş"
	}
	num := func(k string, def int) (int, bool) {
		v := get(k)
		if v == "" {
			return def, true
		}
		n, err := strconv.Atoi(v)
		return n, err == nil
	}
	var ok bool
	if m.Interval, ok = num("interval", 60); !ok {
		return m, "Aralık sayı olmalı (saniye)"
	}
	m.RetryInterval = m.Interval
	if m.Timeout, ok = num("timeout", 0); !ok {
		return m, "Zaman aşımı sayı olmalı (saniye)"
	}
	switch strings.ToLower(get("active")) {
	case "", "true", "1", "yes", "evet", "e":
	case "false", "0", "no", "hayir", "hayır", "h":
		m.Active = false
	default:
		return m, "Etkin sütunu true ya da false olmalı"
	}
	for _, t := range strings.Split(get("tags"), ";") {
		name, val, _ := strings.Cut(t, "=")
		if name = strings.TrimSpace(name); name != "" {
			m.Tags = append(m.Tags, MonitorTag{Name: name, Value: strings.TrimSpace(val)})
		}
	}
	m.Config, _ = json.Marshal(cfg)
	return m, ""
}
