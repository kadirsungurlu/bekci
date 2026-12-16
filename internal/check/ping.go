package check

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/kadirsungurlu/bekci/internal/netguard"
	"net/netip"
	"runtime"
	"strings"
	"time"

	probing "github.com/prometheus-community/pro-bing"
)

type PingConfig struct {
	Host  string `json:"host"`
	Count int    `json:"count"`
	// IPFamily "" (auto) | "4" | "6": ad çözümü ve ICMP sürümü.
	IPFamily string `json:"ip_family,omitempty"`
	// ÜRÜN-32 eşikleri (0 = sınır yok). MaxLossPct: kayıp bu yüzdeyi aşarsa,
	// MaxMs: ortalama gidiş-dönüş bu süreyi aşarsa monitör çalışmıyor sayılır.
	MaxLossPct int `json:"max_loss_pct,omitempty"`
	MaxMs      int `json:"max_ms,omitempty"`
}

type pingChecker struct{}

func init() { Register("ping", pingChecker{}) }

func (pingChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c PingConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	if c.Count == 0 {
		c.Count = 3
	}
	if c.Count < 1 || c.Count > 10 {
		return nil, invalid("Paket sayısı 1-10 arasında olmalı")
	}
	if c.MaxLossPct < 0 || c.MaxLossPct > 99 {
		return nil, invalid("Kayıp sınırı 0-99 arasında olmalı")
	}
	if c.MaxMs < 0 || c.MaxMs > 60000 {
		return nil, invalid("Gidiş-dönüş sınırı 0-60000 ms arasında olmalı")
	}
	var err error
	if c.IPFamily, err = normIPFamily(c.IPFamily); err != nil {
		return nil, err
	}
	return encode(c), nil
}

func (pingChecker) Target(raw json.RawMessage) string {
	var c PingConfig
	json.Unmarshal(raw, &c)
	return c.Host
}

func (pingChecker) Check(ctx context.Context, raw json.RawMessage) (res Result) {
	var c PingConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	// Tanı: ping istatistikleri zaten elde; ek ağ işi yapılmaz.
	dg := newDiag("ping", raw, c.Host)
	defer dg.attach(ctx, &res)
	p := probing.New(c.Host)
	p.SetNetwork(netFamily("ip", c.IPFamily))
	if err := p.Resolve(); err != nil {
		dg.fail(ctx, PhaseDNS, err)
		return down(describeErr(ctx, err))
	}
	if ip, ok := netip.AddrFromSlice(p.IPAddr().IP); ok && netguard.Blocked(ip) {
		err := fmt.Errorf("%w: %s", netguard.ErrBlocked, ip.Unmap())
		dg.fail(ctx, PhaseConnect, err)
		return down(err.Error())
	}
	dp := &DiagPing{Target: p.IPAddr().String()}
	dg.ping = dp
	// Yetkisiz (UDP tabanlı) ICMP: root gerektirmez. Docker'ın varsayılan
	// net.ipv4.ping_group_range ayarı buna izin verir. Windows'ta yetkisiz
	// ICMP yoktur; ajan hizmeti LocalSystem olarak çalıştığı için ham soket açılır.
	p.SetPrivileged(runtime.GOOS == "windows")
	p.Count = c.Count
	p.Interval = 250 * time.Millisecond
	if dl, ok := ctx.Deadline(); ok {
		p.Timeout = time.Until(dl)
	}
	if err := p.RunWithContext(ctx); err != nil && ctx.Err() == nil {
		dg.fail(ctx, PhasePing, err)
		dp.RawError, dp.Error = err.Error(), "failed"
		if pingUnavailable(err) {
			dp.Error = "unavailable"
		}
		return down("Ping gönderilemedi: " + err.Error())
	}
	st := p.Statistics()
	fillPing(dp, st)
	if st.PacketsRecv == 0 {
		dg.failClass(PhasePing, ClassTimeout)
		return down(fmt.Sprintf("Yanıt yok (%d paketin hiçbiri dönmedi)", st.PacketsSent))
	}
	ms := st.AvgRtt.Milliseconds()
	if ms < 1 {
		ms = 1
	}
	msg := fmt.Sprintf("%d/%d paket", st.PacketsRecv, st.PacketsSent)
	if st.PacketLoss > 0 {
		msg += fmt.Sprintf(", %%%.0f kayıp", st.PacketLoss)
	}
	return pingVerdict(c, ms, st.PacketLoss, msg)
}

// pingVerdict yanıt alınmış bir turu eşiklere göre değerlendirir (ÜRÜN-32).
func pingVerdict(c PingConfig, ms int64, lossPct float64, msg string) Result {
	if c.MaxLossPct > 0 && lossPct > float64(c.MaxLossPct) {
		return Result{Up: false, PingMs: ms, Message: fmt.Sprintf("Paket kaybı sınırı aşıldı: %%%.0f (en fazla %%%d); %s", lossPct, c.MaxLossPct, msg)}
	}
	if c.MaxMs > 0 && ms > int64(c.MaxMs) {
		return Result{Up: false, PingMs: ms, Message: fmt.Sprintf("Gidiş-dönüş sınırı aşıldı: %d ms (en fazla %d ms); %s", ms, c.MaxMs, msg)}
	}
	return Result{Up: true, PingMs: ms, Message: msg}
}
