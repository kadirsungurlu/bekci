package check

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// SIP izleyicisi: hedefe SIP OPTIONS isteği (RFC 3261 11) gönderir. Herhangi
// bir SIP yanıtı sunucunun ayakta olduğunu gösterir; 5xx/6xx kapalı sayılır.
// only_2xx iken 401/403/404 gibi yanıtlar da kapalıdır. UDP'de yanıt gelmezse
// aynı istek RFC 3261 17.1.2 aralıklarıyla (500 ms, 1, 2, 4, 4... sn) yinelenir.

type SIPConfig struct {
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Transport string `json:"transport"` // udp | tcp | tls
	Only2xx   bool   `json:"only_2xx"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type sipChecker struct{}

func init() { Register("sip", sipChecker{}) }

func (sipChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c SIPConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	switch c.Transport {
	case "":
		c.Transport = "udp"
	case "udp", "tcp", "tls":
	default:
		return nil, invalid("Taşıma udp, tcp ya da tls olmalı")
	}
	if c.Port == 0 {
		c.Port = 5060
		if c.Transport == "tls" {
			c.Port = 5061
		}
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	if c.Transport != "tls" {
		c.IgnoreTLS = false
	}
	return encode(c), nil
}

func (sipChecker) Target(raw json.RawMessage) string {
	var c SIPConfig
	json.Unmarshal(raw, &c)
	return "sip:" + net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

func sipRand(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// sipOptions OPTIONS isteğini kurar; Via/Contact yerel adresi kullanır.
func sipOptions(c SIPConfig, local net.Addr, callID string) []byte {
	tr := strings.ToUpper(c.Transport)
	la := local.String()
	hostport := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	scheme := "sip"
	if c.Transport == "tls" {
		scheme = "sips"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "OPTIONS %s:%s SIP/2.0\r\n", scheme, hostport)
	fmt.Fprintf(&b, "Via: SIP/2.0/%s %s;branch=z9hG4bK%s;rport\r\n", tr, la, sipRand(8))
	b.WriteString("Max-Forwards: 70\r\n")
	fmt.Fprintf(&b, "From: <%s:bekci@%s>;tag=%s\r\n", scheme, la, sipRand(4))
	fmt.Fprintf(&b, "To: <%s:%s>\r\n", scheme, hostport)
	fmt.Fprintf(&b, "Call-ID: %s\r\n", callID)
	b.WriteString("CSeq: 1 OPTIONS\r\n")
	fmt.Fprintf(&b, "Contact: <%s:bekci@%s>\r\n", scheme, la)
	b.WriteString("Accept: application/sdp\r\nUser-Agent: Bekci\r\nContent-Length: 0\r\n\r\n")
	return []byte(b.String())
}

// sipResp yanıtın durum satırı ve Call-ID'si.
type sipResp struct {
	Code   int
	Reason string
	CallID string
	Server string
}

const (
	sipT1 = 500 * time.Millisecond
	sipT2 = 4 * time.Second
)

var errSIPBad = errors.New("sip: invalid status line")

func parseSIPResp(r *bufio.Reader) (sipResp, error) {
	var s sipResp
	tp := textproto.NewReader(r)
	line, err := tp.ReadLine()
	if err != nil {
		return s, err
	}
	ver, rest, _ := strings.Cut(line, " ")
	codeS, reason, _ := strings.Cut(rest, " ")
	code, err := strconv.Atoi(codeS)
	if ver != "SIP/2.0" || err != nil || code < 100 || code > 699 {
		return s, errSIPBad
	}
	s.Code, s.Reason = code, reason
	h, err := tp.ReadMIMEHeader()
	if err != nil && len(h) == 0 {
		return s, err
	}
	s.CallID = h.Get("Call-Id")
	if s.CallID == "" {
		s.CallID = h.Get("I") // kısa biçim
	}
	s.Server = h.Get("Server")
	if s.Server == "" {
		s.Server = h.Get("User-Agent")
	}
	if len(s.Server) > 60 {
		s.Server = s.Server[:60]
	}
	return s, nil
}

func (sipChecker) Check(ctx context.Context, raw json.RawMessage) (res Result) {
	var c SIPConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	if c.Transport == "" {
		c.Transport = "udp"
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	dg := newDiag("sip", raw, addr).network(c.Host, c.Port, c.Transport != "udp")
	defer dg.attach(ctx, &res)
	network := "udp"
	if c.Transport != "udp" {
		network = "tcp"
	}
	conn, err := netguard.DialContext(ctx, network, addr)
	if err != nil {
		dg.failDial(ctx, err)
		return down(describeErr(ctx, err))
	}
	defer conn.Close()
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(10 * time.Second)
	}
	conn.SetDeadline(deadline)
	if c.Transport == "tls" {
		tc := tls.Client(conn, &tls.Config{ServerName: c.Host, InsecureSkipVerify: c.IgnoreTLS})
		if err := tc.HandshakeContext(ctx); err != nil {
			dg.failConn(ctx, err)
			return down(describeErr(ctx, err))
		}
		conn = tc
	}
	callID := sipRand(12) + "@bekci"
	start := time.Now()
	req := sipOptions(c, conn.LocalAddr(), callID)
	if _, err := conn.Write(req); err != nil {
		return down(describeErr(ctx, err))
	}
	var s sipResp
	if c.Transport == "udp" {
		buf := make([]byte, 65535)
		wait := sipT1
		next := start.Add(wait)
		for {
			if next.Before(deadline) {
				conn.SetReadDeadline(next)
			} else {
				conn.SetReadDeadline(deadline)
			}
			n, err := conn.Read(buf)
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() && ctx.Err() == nil && time.Now().Before(deadline) {
				if _, err := conn.Write(req); err != nil {
					return down(describeErr(ctx, err))
				}
				wait = min(wait*2, sipT2)
				next = time.Now().Add(wait)
				continue
			}
			if err != nil {
				return sipReadErr(ctx, err)
			}
			s, err = parseSIPResp(bufio.NewReader(strings.NewReader(string(buf[:n]))))
			if err != nil || s.CallID != callID || s.Code < 200 {
				continue // ilgisiz, bozuk ya da ara (1xx) yanıt
			}
			break
		}
	} else {
		br := bufio.NewReader(conn)
		for {
			s, err = parseSIPResp(br)
			if err != nil {
				if errors.Is(err, errSIPBad) {
					return down("SIP yanıtı değil (geçersiz durum satırı)")
				}
				return sipReadErr(ctx, err)
			}
			if s.Code >= 200 {
				break
			}
		}
	}
	ms := time.Since(start).Milliseconds()
	msg := fmt.Sprintf("SIP %d %s", s.Code, s.Reason)
	if s.Server != "" {
		msg += " (" + s.Server + ")"
	}
	if s.Code >= 500 || (c.Only2xx && s.Code >= 300) {
		return Result{PingMs: ms, Message: msg}
	}
	return Result{Up: true, PingMs: ms, Message: msg}
}

func sipReadErr(ctx context.Context, err error) Result {
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() && !errors.Is(ctx.Err(), context.Canceled) {
		return down("SIP yanıtı gelmedi (zaman aşımı)")
	}
	return down(describeErr(ctx, err))
}
