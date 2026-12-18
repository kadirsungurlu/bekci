package metrics

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"
)

// UPS kesintisiz güç kaynağının durumu (ÜRÜN-139). Ajan yerel NUT (upsd,
// 3493) ve apcupsd (NIS, 3551) sunucularına kendi TCP istemcisiyle sorar;
// upsc/apcaccess gerekmez, Docker ajanı --network host ile aynısını görür.
type UPS struct {
	Name       string   `json:"name"`
	Source     string   `json:"source"`           // nut | apcupsd
	Status     string   `json:"status,omitempty"` // ham durum: "OB LB", "ONBATT" ...
	OnBattery  bool     `json:"on_battery,omitempty"`
	LowBattery bool     `json:"low_battery,omitempty"`
	Charge     *float64 `json:"charge,omitempty"`      // akü şarjı %
	RuntimeMin *float64 `json:"runtime_min,omitempty"` // kalan süre (dk)
	Load       *float64 `json:"load,omitempty"`        // yük %
	Model      string   `json:"model,omitempty"`
}

// Bad UPS'in dikkat isteyip istemediği: akü modunda ya da akü zayıf.
func (u UPS) Bad() bool { return u.OnBattery || u.LowBattery }

// MaxUPS örnekte taşınan en çok UPS.
const MaxUPS = 8

const (
	upsNutDefault = "127.0.0.1:3493"
	upsAPCDefault = "127.0.0.1:3551"
	upsTimeout    = 3 * time.Second
)

// upsAddrs ortamdan adresler: UPS=0 ikisini, UPS_NUT_ADDR=- / UPS_APC_ADDR=-
// yalnız birini kapatır.
func upsAddrs(getenv func(string) string) (nut, apc string) {
	if getenv("UPS") == "0" {
		return "", ""
	}
	nut, apc = upsNutDefault, upsAPCDefault
	if v := strings.TrimSpace(getenv("UPS_NUT_ADDR")); v != "" {
		nut = v
	}
	if v := strings.TrimSpace(getenv("UPS_APC_ADDR")); v != "" {
		apc = v
	}
	if nut == "-" {
		nut = ""
	}
	if apc == "-" {
		apc = ""
	}
	return nut, apc
}

// queryUPS iki kaynağı da sorar. Hiçbiri yanıt vermezse hata döner (alan
// boş kalır: UPS yok ya da bilinmiyor); biri yanıt verip UPS yoksa boş liste.
func queryUPS(ctx context.Context, nutAddr, apcAddr string) ([]UPS, error) {
	var list []UPS
	known := false
	if nutAddr != "" {
		if l, err := queryNUT(ctx, nutAddr); err == nil {
			known = true
			list = append(list, l...)
		}
	}
	if apcAddr != "" {
		if u, err := queryAPC(ctx, apcAddr); err == nil {
			known = true
			list = append(list, u)
		}
	}
	if !known {
		return nil, errors.New("ups: no nut or apcupsd")
	}
	if list == nil {
		list = []UPS{}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	if len(list) > MaxUPS {
		list = list[:MaxUPS]
	}
	return list, nil
}

func upsDial(ctx context.Context, addr string) (net.Conn, error) {
	d := net.Dialer{Timeout: time.Second}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	_ = c.SetDeadline(time.Now().Add(upsTimeout))
	return c, nil
}

// queryNUT NUT ağ protokolü: LIST UPS, sonra her UPS için LIST VAR.
func queryNUT(ctx context.Context, addr string) ([]UPS, error) {
	c, err := upsDial(ctx, addr)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	r := bufio.NewReader(io.LimitReader(c, 1<<20))
	names, err := nutList(c, r, "LIST UPS", "UPS")
	if err != nil {
		return nil, err
	}
	out := []UPS{}
	for _, f := range names {
		if len(out) >= MaxUPS {
			break
		}
		name := f[0]
		vars, err := nutList(c, r, "LIST VAR "+name, "VAR "+name)
		if err != nil {
			continue // erişim reddi ya da UPS bağlantısı yok: atla
		}
		m := map[string]string{}
		for _, v := range vars {
			if len(v) >= 2 {
				m[v[0]] = v[1]
			}
		}
		out = append(out, nutUPS(name, m))
	}
	_, _ = io.WriteString(c, "LOGOUT\n")
	return out, nil
}

// nutList bir LIST komutunu gönderir; "<prefix> a b ..." satırlarının
// ön ekten sonraki alanlarını döndürür (tırnaklı değerler açılır).
func nutList(w io.Writer, r *bufio.Reader, cmd, prefix string) ([][]string, error) {
	if _, err := io.WriteString(w, cmd+"\n"); err != nil {
		return nil, err
	}
	var out [][]string
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		switch {
		case strings.HasPrefix(line, "ERR "):
			return nil, errors.New("nut: " + line)
		case strings.HasPrefix(line, "BEGIN "):
		case strings.HasPrefix(line, "END "):
			return out, nil
		case strings.HasPrefix(line, prefix+" "):
			out = append(out, nutFields(line[len(prefix)+1:]))
		}
		if len(out) > 1000 {
			return nil, errors.New("nut: too many lines")
		}
	}
}

// nutFields boşlukla ayrılmış, çift tırnaklı (\" ve \\ kaçışlı) alanlar.
func nutFields(s string) []string {
	var out []string
	for s = strings.TrimSpace(s); s != ""; s = strings.TrimSpace(s) {
		if s[0] != '"' {
			i := strings.IndexByte(s, ' ')
			if i < 0 {
				return append(out, s)
			}
			out, s = append(out, s[:i]), s[i:]
			continue
		}
		var b strings.Builder
		i := 1
		for ; i < len(s) && s[i] != '"'; i++ {
			if s[i] == '\\' && i+1 < len(s) {
				i++
			}
			b.WriteByte(s[i])
		}
		out = append(out, b.String())
		if i >= len(s) {
			return out
		}
		s = s[i+1:]
	}
	return out
}

// nutUPS NUT değişkenlerinden UPS. battery.runtime saniyedir.
func nutUPS(name string, m map[string]string) UPS {
	u := UPS{Name: name, Source: "nut", Status: m["ups.status"]}
	for _, f := range strings.Fields(u.Status) {
		switch f {
		case "OB":
			u.OnBattery = true
		case "LB":
			u.LowBattery = true
		}
	}
	u.Charge = upsNum(m["battery.charge"], 1)
	u.RuntimeMin = upsNum(m["battery.runtime"], 1.0/60)
	u.Load = upsNum(m["ups.load"], 1)
	u.Model = strings.TrimSpace(m["device.mfr"] + " " + firstNonEmpty(m["device.model"], m["ups.model"]))
	return u
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}

// upsNum sayının ilk alanı x çarpan; okunamazsa nil.
func upsNum(s string, mul float64) *float64 {
	f := strings.Fields(s)
	if len(f) == 0 {
		return nil
	}
	v, err := strconv.ParseFloat(f[0], 64)
	if err != nil || v < 0 {
		return nil
	}
	v = float64(int64(v*mul*10+0.5)) / 10
	return &v
}

// queryAPC apcupsd NIS: 2 baytlık uzunluk + "status"; yanıt aynı biçimde
// "ANAHTAR : değer" kayıtları, sıfır uzunlukla biter.
func queryAPC(ctx context.Context, addr string) (UPS, error) {
	c, err := upsDial(ctx, addr)
	if err != nil {
		return UPS{}, err
	}
	defer c.Close()
	if _, err := c.Write([]byte{0, 6, 's', 't', 'a', 't', 'u', 's'}); err != nil {
		return UPS{}, err
	}
	var lines []string
	var hdr [2]byte
	for n := 0; n < 500; n++ {
		if _, err := io.ReadFull(c, hdr[:]); err != nil {
			return UPS{}, err
		}
		l := binary.BigEndian.Uint16(hdr[:])
		if l == 0 {
			return apcUPS(lines), nil
		}
		buf := make([]byte, l)
		if _, err := io.ReadFull(c, buf); err != nil {
			return UPS{}, err
		}
		lines = append(lines, string(buf))
	}
	return UPS{}, errors.New("apcupsd: too many records")
}

// apcUPS apcaccess biçimindeki satırlardan UPS.
func apcUPS(lines []string) UPS {
	m := map[string]string{}
	for _, l := range lines {
		k, v, ok := strings.Cut(l, ":")
		if ok {
			m[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	u := UPS{Name: firstNonEmpty(m["UPSNAME"], "apcupsd"), Source: "apcupsd", Status: m["STATUS"], Model: m["MODEL"]}
	for _, f := range strings.Fields(u.Status) {
		switch f {
		case "ONBATT":
			u.OnBattery = true
		case "LOWBATT":
			u.LowBattery = true
		}
	}
	u.Charge = upsNum(m["BCHARGE"], 1)
	u.RuntimeMin = upsNum(m["TIMELEFT"], 1)
	u.Load = upsNum(m["LOADPCT"], 1)
	return u
}
