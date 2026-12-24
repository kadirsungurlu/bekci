package check

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Oyun sunucusu izleyicisi (tür gameserver): Minecraft Java "Server List
// Ping" (TCP, durum JSON'u) ya da Steam/Source A2S_INFO (UDP, meydan okuma
// destekli). Sunucu yanıt verirse çalışıyor sayılır; ad, harita/sürüm ve
// oyuncu sayısı iletide görünür. min_players > 0 ise daha az oyuncu DOWN.
// Minecraft'ta port 25565 ise istemci gibi önce _minecraft._tcp SRV kaydına bakılır.

type GameServerConfig struct {
	Protocol   string `json:"protocol"` // minecraft | a2s
	Host       string `json:"host"`
	Port       int    `json:"port"`
	MinPlayers int    `json:"min_players"` // >0 ise altında DOWN (0 = denetlenmez)
}

type gameServerChecker struct{}

func init() { Register("gameserver", gameServerChecker{}) }

const (
	gsMaxJSON       = 1 << 20 // durum JSON'u (favicon dahil) en çok 1 MiB
	gsResendEvery   = 2 * time.Second
	gsDefaultMCPort = 25565
	gsDefaultA2S    = 27015
)

func gsDefaultPort(proto string) int {
	if proto == "a2s" {
		return gsDefaultA2S
	}
	return gsDefaultMCPort
}

func (gameServerChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c GameServerConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	switch c.Protocol {
	case "":
		c.Protocol = "minecraft"
	case "minecraft", "a2s":
	default:
		return nil, invalid("Protokol minecraft ya da a2s olmalı")
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	// Oyuncuların paylaştığı "adres:port" biçimi: adresteki port geçerlidir.
	if h, p, err := net.SplitHostPort(c.Host); err == nil && h != "" {
		if n, err := strconv.Atoi(p); err == nil {
			if n < 1 || n > 65535 {
				return nil, invalid("Port 1-65535 arasında olmalı")
			}
			c.Host, c.Port = h, n
		}
	}
	if c.Port == 0 {
		c.Port = gsDefaultPort(c.Protocol)
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	if c.MinPlayers < 0 || c.MinPlayers > 100000 {
		return nil, invalid("En az oyuncu 0-100000 arasında olmalı")
	}
	return encode(c), nil
}

func (gameServerChecker) Target(raw json.RawMessage) string {
	var c GameServerConfig
	json.Unmarshal(raw, &c)
	return c.Protocol + ":" + net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// gsInfo iki protokolün ortak özeti.
type gsInfo struct {
	Name    string
	Map     string // A2S harita / Minecraft sürüm adı
	Players int
	Max     int
	Bots    int
}

func (gameServerChecker) Check(ctx context.Context, raw json.RawMessage) (res Result) {
	var c GameServerConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	if c.Port == 0 {
		c.Port = gsDefaultPort(c.Protocol)
	}
	start := time.Now()
	host, port := c.Host, c.Port
	if c.Protocol != "a2s" {
		host, port = mcResolve(ctx, host, port)
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	dg := newDiag("gameserver", raw, addr).network(host, port, c.Protocol != "a2s")
	defer dg.attach(ctx, &res)
	var info gsInfo
	var err error
	if c.Protocol == "a2s" {
		info, err = a2sQuery(ctx, addr)
	} else {
		info, err = mcQuery(ctx, c.Host, c.Port, addr)
	}
	ms := time.Since(start).Milliseconds()
	if err != nil {
		var de *gsDialErr
		if errors.As(err, &de) {
			dg.failDial(ctx, de.err)
			return down(describeErr(ctx, de.err))
		}
		var pe gsProtoErr
		if errors.As(err, &pe) {
			return down(string(pe))
		}
		return down(describeErr(ctx, err))
	}
	msg := gsMessage(info)
	if c.MinPlayers > 0 && info.Players < c.MinPlayers {
		return Result{PingMs: ms, Message: fmt.Sprintf("Oyuncu sayısı %d, en az %d bekleniyor", info.Players, c.MinPlayers)}
	}
	return Result{Up: true, PingMs: ms, Message: msg}
}

func gsMessage(i gsInfo) string {
	name := gsClean(i.Name, 60)
	extra := gsClean(i.Map, 40)
	var b strings.Builder
	if name != "" {
		b.WriteString(name)
	}
	if extra != "" {
		if b.Len() > 0 {
			b.WriteString(" (" + extra + ")")
		} else {
			b.WriteString(extra)
		}
	}
	if b.Len() == 0 {
		return fmt.Sprintf("%d/%d oyuncu", i.Players, i.Max)
	}
	return fmt.Sprintf("%s: %d/%d oyuncu", b.String(), i.Players, i.Max)
}

// gsClean denetim karakterlerini ve Minecraft § renk kodlarını atar, kısaltır.
func gsClean(s string, max int) string {
	var b strings.Builder
	skip := false
	for _, r := range s {
		if skip {
			skip = false
			continue
		}
		if r == '§' {
			skip = true
			continue
		}
		if r < 0x20 || r == 0x7f {
			r = ' '
		}
		b.WriteRune(r)
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	if rs := []rune(out); len(rs) > max {
		out = string(rs[:max]) + "..."
	}
	return out
}

type gsDialErr struct{ err error }

func (e *gsDialErr) Error() string { return e.err.Error() }

// gsProtoErr kullanıcıya gösterilecek (çevrilebilir) protokol hatası.
type gsProtoErr string

func (e gsProtoErr) Error() string { return string(e) }

// ---- Minecraft Java Server List Ping ----

func mcVarint(b *bytes.Buffer, v int32) {
	u := uint32(v)
	for {
		if u&^0x7f == 0 {
			b.WriteByte(byte(u))
			return
		}
		b.WriteByte(byte(u&0x7f | 0x80))
		u >>= 7
	}
}

func mcReadVarint(r io.ByteReader) (int32, error) {
	var v uint32
	for i := 0; i < 5; i++ {
		c, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		v |= uint32(c&0x7f) << (7 * i)
		if c&0x80 == 0 {
			return int32(v), nil
		}
	}
	return 0, gsProtoErr("Minecraft yanıtı bozuk")
}

func mcPacket(body []byte) []byte {
	var b bytes.Buffer
	mcVarint(&b, int32(len(body)))
	b.Write(body)
	return b.Bytes()
}

// mcHandshake el sıkışma (durum kipi) + durum isteği paketleri.
func mcHandshake(host string, port int) []byte {
	var hs bytes.Buffer
	mcVarint(&hs, 0x00)
	mcVarint(&hs, -1) // protokol sürümü: durum sorgusunda -1 kabul edilir
	mcVarint(&hs, int32(len(host)))
	hs.WriteString(host)
	binary.Write(&hs, binary.BigEndian, uint16(port))
	mcVarint(&hs, 1)
	out := mcPacket(hs.Bytes())
	return append(out, mcPacket([]byte{0x00})...)
}

type mcStatus struct {
	Version struct {
		Name string `json:"name"`
	} `json:"version"`
	Players struct {
		Max    int `json:"max"`
		Online int `json:"online"`
	} `json:"players"`
	Description json.RawMessage `json:"description"`
}

// mcText açıklama alanı: düz metin ya da sohbet bileşeni (text + extra).
func mcText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var comp struct {
		Text  string            `json:"text"`
		Extra []json.RawMessage `json:"extra"`
	}
	if json.Unmarshal(raw, &comp) != nil {
		return ""
	}
	out := comp.Text
	for i, e := range comp.Extra {
		if i >= 50 {
			break
		}
		out += mcText(e)
	}
	return out
}

func mcParse(r *bufio.Reader) (gsInfo, error) {
	var info gsInfo
	ln, err := mcReadVarint(r)
	if err != nil {
		return info, err
	}
	if ln < 2 || ln > gsMaxJSON+16 {
		return info, gsProtoErr("Minecraft yanıtı bozuk")
	}
	body := make([]byte, ln)
	if _, err := io.ReadFull(r, body); err != nil {
		return info, err
	}
	br := bytes.NewReader(body)
	id, err := mcReadVarint(br)
	if err != nil || id != 0 {
		return info, gsProtoErr("Minecraft yanıtı bozuk")
	}
	sl, err := mcReadVarint(br)
	if err != nil || sl < 0 || int(sl) > br.Len() {
		return info, gsProtoErr("Minecraft yanıtı bozuk")
	}
	js := make([]byte, sl)
	br.Read(js)
	var st mcStatus
	if err := json.Unmarshal(js, &st); err != nil {
		return info, gsProtoErr("Minecraft durum yanıtı okunamadı")
	}
	info.Name = mcText(st.Description)
	info.Map = st.Version.Name
	info.Players, info.Max = st.Players.Online, st.Players.Max
	return info, nil
}

// gsLookupSRV testte değiştirilir.
var gsLookupSRV = net.DefaultResolver.LookupSRV

// mcResolve Java istemcisinin adres çözümü: port varsayılan ve adres bir alan
// adıysa _minecraft._tcp.<ad> SRV kaydı bağlanılacak yeri verir; kayıt yoksa ya
// da okunamazsa adres olduğu gibi kullanılır.
func mcResolve(ctx context.Context, host string, port int) (string, int) {
	if port != gsDefaultMCPort || net.ParseIP(host) != nil || !strings.Contains(host, ".") {
		return host, port
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_, recs, err := gsLookupSRV(ctx, "minecraft", "tcp", host)
	if err != nil || len(recs) == 0 {
		return host, port
	}
	t := strings.TrimSuffix(recs[0].Target, ".")
	if t == "" || recs[0].Port == 0 {
		return host, port
	}
	return t, int(recs[0].Port)
}

func mcQuery(ctx context.Context, host string, port int, addr string) (gsInfo, error) {
	conn, err := netguard.DialContext(ctx, "tcp", addr)
	if err != nil {
		return gsInfo{}, &gsDialErr{err}
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	} else {
		conn.SetDeadline(time.Now().Add(10 * time.Second))
	}
	if _, err := conn.Write(mcHandshake(host, port)); err != nil {
		return gsInfo{}, err
	}
	info, err := mcParse(bufio.NewReader(conn))
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return info, gsProtoErr("Minecraft sunucusu yanıt vermeden bağlantıyı kapattı")
	}
	return info, err
}

// ---- Steam / Source A2S_INFO ----

var a2sRequest = append([]byte{0xFF, 0xFF, 0xFF, 0xFF, 'T'}, []byte("Source Engine Query\x00")...)

type a2sReader struct {
	b   []byte
	bad bool
}

func (r *a2sReader) byte1() byte {
	if len(r.b) < 1 {
		r.bad = true
		return 0
	}
	c := r.b[0]
	r.b = r.b[1:]
	return c
}

func (r *a2sReader) str() string {
	i := bytes.IndexByte(r.b, 0)
	if i < 0 {
		r.bad = true
		r.b = nil
		return ""
	}
	s := string(r.b[:i])
	r.b = r.b[i+1:]
	return s
}

func (r *a2sReader) skip(n int) {
	if len(r.b) < n {
		r.bad = true
		r.b = nil
		return
	}
	r.b = r.b[n:]
}

// a2sParse tek paketlik yanıtı çözer. Meydan okumada challenge döner.
func a2sParse(pkt []byte) (info gsInfo, challenge []byte, err error) {
	if len(pkt) < 5 {
		return info, nil, gsProtoErr("A2S yanıtı bozuk")
	}
	if bytes.Equal(pkt[:4], []byte{0xFE, 0xFF, 0xFF, 0xFF}) {
		return info, nil, gsProtoErr("A2S yanıtı parçalı geldi (desteklenmiyor)")
	}
	if !bytes.Equal(pkt[:4], []byte{0xFF, 0xFF, 0xFF, 0xFF}) {
		return info, nil, gsProtoErr("A2S yanıtı bozuk")
	}
	r := &a2sReader{b: pkt[5:]}
	switch pkt[4] {
	case 'A': // S2C_CHALLENGE
		if len(r.b) < 4 {
			return info, nil, gsProtoErr("A2S yanıtı bozuk")
		}
		return info, append([]byte(nil), r.b[:4]...), nil
	case 'I': // Source
		r.byte1() // protokol
		info.Name = r.str()
		info.Map = r.str()
		r.str() // klasör
		r.str() // oyun
		r.skip(2)
		info.Players = int(r.byte1())
		info.Max = int(r.byte1())
		info.Bots = int(r.byte1())
	case 'm': // eski GoldSrc
		r.str() // adres
		info.Name = r.str()
		info.Map = r.str()
		r.str()
		r.str()
		info.Players = int(r.byte1())
		info.Max = int(r.byte1())
	default:
		return info, nil, gsProtoErr("A2S yanıtı bozuk")
	}
	if r.bad {
		return gsInfo{}, nil, gsProtoErr("A2S yanıtı bozuk")
	}
	return info, nil, nil
}

func a2sQuery(ctx context.Context, addr string) (gsInfo, error) {
	conn, err := netguard.DialContext(ctx, "udp", addr)
	if err != nil {
		return gsInfo{}, &gsDialErr{err}
	}
	defer conn.Close()
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(10 * time.Second)
	}
	req := a2sRequest
	buf := make([]byte, 1500)
	challenges := 0
	for {
		if _, err := conn.Write(req); err != nil {
			return gsInfo{}, err
		}
		next := time.Now().Add(gsResendEvery)
		if next.After(deadline) {
			next = deadline
		}
		conn.SetReadDeadline(next)
		n, err := conn.Read(buf)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				if time.Now().Before(deadline.Add(-50 * time.Millisecond)) {
					continue // UDP kaybı: yeniden gönder
				}
				return gsInfo{}, gsProtoErr("A2S yanıtı gelmedi (zaman aşımı)")
			}
			if strings.Contains(err.Error(), "connection refused") {
				return gsInfo{}, gsProtoErr("UDP port kapalı (ICMP port erişilemez)")
			}
			return gsInfo{}, err
		}
		info, ch, perr := a2sParse(buf[:n])
		if perr != nil {
			return gsInfo{}, perr
		}
		if ch == nil {
			return info, nil
		}
		if challenges++; challenges > 3 {
			return gsInfo{}, gsProtoErr("A2S meydan okuması tamamlanamadı")
		}
		req = append(append([]byte(nil), a2sRequest...), ch...)
	}
}
