package check

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// UDP izleyicisi: hedefe tek bir datagram gönderir. UDP bağlantısız olduğundan
// "açık" ancak bir yanıtla kanıtlanır; varsayılan olarak yanıt beklenir
// (expect doluysa yanıtta bu metin aranır). expect_reply=false iken (syslog
// gibi yanıt vermeyen hizmetler) yalnızca ICMP "port erişilemez" dönerse
// kapalı, "hedefe ulaşılamıyor" dönerse (aynı ağda kapalı makine, Linux) erişilemez
// sayılır; sessizlik açık ya da süzülmüş demektir.

const udpMaxPayload = 1024

type UDPConfig struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Send        string `json:"send"`         // gönderilecek veri (boşsa tek boş datagram)
	SendHex     bool   `json:"send_hex"`     // send onaltılık (ör. "0d0a")
	Expect      string `json:"expect"`       // yanıtta aranacak metin (boşsa herhangi bir yanıt)
	ExpectReply *bool  `json:"expect_reply"` // nil = true
}

type udpChecker struct{}

func init() { Register("udp", udpChecker{}) }

func (c UDPConfig) wantReply() bool { return c.ExpectReply == nil || *c.ExpectReply || c.Expect != "" }

func (c UDPConfig) payload() ([]byte, error) {
	if !c.SendHex {
		return []byte(c.Send), nil
	}
	s := strings.NewReplacer(" ", "", ":", "", "\n", "", "\t", "").Replace(c.Send)
	return hex.DecodeString(s)
}

func (udpChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c UDPConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	p, err := c.payload()
	if err != nil {
		return nil, invalid("Gönderilecek veri geçerli onaltılık değil")
	}
	if len(p) > udpMaxPayload || len(c.Expect) > udpMaxPayload {
		return nil, invalid("Gönderilecek veri ve beklenen metin en çok 1024 bayt olabilir")
	}
	if c.Expect != "" {
		t := true
		c.ExpectReply = &t
	}
	return encode(c), nil
}

func (udpChecker) Target(raw json.RawMessage) string {
	var c UDPConfig
	json.Unmarshal(raw, &c)
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// udpSilentWait yanıt beklenmeyen kipte ICMP hatası için beklenen en uzun süre.
// Çekirdek aynı ağdaki yanıtsız makineyi ARP denemeleri bitince, ~3 sn sonra bildirir.
const udpSilentWait = 4 * time.Second

func (udpChecker) Check(ctx context.Context, raw json.RawMessage) (res Result) {
	var c UDPConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	dg := newDiag("udp", raw, addr).network(c.Host, c.Port, false)
	defer dg.attach(ctx, &res)
	payload, err := c.payload()
	if err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	conn, err := netguard.DialContext(ctx, "udp", addr)
	if err != nil {
		dg.failDial(ctx, err)
		return down(describeErr(ctx, err))
	}
	defer conn.Close()
	udpRecvErr(conn)
	want := c.wantReply()
	dl, ok := ctx.Deadline()
	if !ok {
		dl = time.Now().Add(10 * time.Second)
	}
	if !want {
		// sessizlik başarı sayılır: ICMP için bekleme, süre dolmadan bitsin
		w := min(udpSilentWait, time.Until(dl)*3/4)
		dl = time.Now().Add(w)
	}
	conn.SetDeadline(dl)
	start := time.Now()
	if _, err := conn.Write(payload); err != nil {
		return down(describeErr(ctx, err))
	}
	buf := make([]byte, 65535)
	for {
		n, err := conn.Read(buf)
		ms := time.Since(start).Milliseconds()
		if err != nil {
			if errors.Is(err, syscall.ECONNREFUSED) {
				return down("UDP port kapalı (ICMP port erişilemez)")
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() && !errors.Is(ctx.Err(), context.Canceled) {
				if !want {
					return Result{Up: true, PingMs: -1, Message: "Yanıt yok, port kapalı bildirimi de yok (açık ya da süzülmüş)"}
				}
				return down("UDP yanıtı gelmedi (zaman aşımı)")
			}
			return down(describeErr(ctx, err))
		}
		if c.Expect != "" && !strings.Contains(string(buf[:n]), c.Expect) {
			continue // başka bir yanıt olabilir: süre dolana dek bekle
		}
		return Result{Up: true, PingMs: ms, Message: fmt.Sprintf("UDP yanıtı alındı (%d bayt)", n)}
	}
}
