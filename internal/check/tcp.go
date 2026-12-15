package check

import (
	"context"
	"encoding/json"
	"github.com/kadirsungurlu/bekci/internal/netguard"
	"net"
	"strconv"
	"strings"
	"time"
)

type TCPConfig struct {
	Host string `json:"host"`
	Port int    `json:"port"`
	// IPFamily "" (auto) | "4" | "6" (bkz. ipfamily.go).
	IPFamily string `json:"ip_family,omitempty"`
}

type tcpChecker struct{}

func init() { Register("tcp", tcpChecker{}) }

func (tcpChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c TCPConfig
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
	var err error
	if c.IPFamily, err = normIPFamily(c.IPFamily); err != nil {
		return nil, err
	}
	return encode(c), nil
}

func (tcpChecker) Target(raw json.RawMessage) string {
	var c TCPConfig
	json.Unmarshal(raw, &c)
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

func (tcpChecker) Check(ctx context.Context, raw json.RawMessage) (res Result) {
	var c TCPConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	dg := newDiag("tcp", raw, addr).network(c.Host, c.Port, true)
	defer dg.attach(ctx, &res)
	start := time.Now()
	conn, err := netguard.DialContext(ctx, netFamily("tcp", c.IPFamily), addr)
	if err != nil {
		dg.failDial(ctx, err)
		return down(describeErr(ctx, err))
	}
	ping := msSince(start)
	conn.Close()
	return Result{Up: true, PingMs: ping, Message: "Port açık"}
}
