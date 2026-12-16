// Package trace hata anında yol tanısı (ÜRÜN-59): hedefe TTL'i 1'den artan
// TCP SYN'ler gönderir, aradaki yönlendiricilerin ICMP "süre aşıldı"
// yanıtlarını soketin hata kuyruğundan (IP_RECVERR) okur. Ham soket
// gerekmez (CAP_NET_RAW yok); Linux dışında desteklenmez.
//
// Tüm atlamalar aynı anda denenir: toplam süre tek atlamanın bekleme süresi
// kadardır. Hedefe ulaşan (bağlantı kuruldu ya da RST) en küçük TTL'den
// sonrası atılır.
package trace

import (
	"context"
	"errors"
	"net"
	"sort"
	"time"
)

// Sınırlar.
const (
	MaxHops = 15
	HopWait = 3 * time.Second
	Total   = 8 * time.Second
)

// ErrUnsupported bu işletim sisteminde iz sürülemez.
var ErrUnsupported = errors.New("trace: desteklenmiyor")

// Hop tek atlama. IP boşsa yanıt gelmedi (*).
type Hop struct {
	TTL         int     `json:"ttl"`
	IP          string  `json:"ip,omitempty"`
	Ms          float64 `json:"ms,omitempty"`
	Reached     bool    `json:"reached,omitempty"`     // hedefin kendisi yanıt verdi
	Unreachable bool    `json:"unreachable,omitempty"` // ICMP hedefe ulaşılamaz (yönlendirici reddetti)
}

// Result iz sonucu (olay kaydının data alanı).
type Result struct {
	IP      string `json:"ip"`
	Port    int    `json:"port"`
	Hops    []Hop  `json:"hops"`
	Reached bool   `json:"reached"`
}

// probeFunc tek TTL denemesi (testte değiştirilir).
var probeFunc = probe

// Run ip:port'a iz sürer. ip sayısal olmalıdır.
func Run(ctx context.Context, ip string, port int) (*Result, error) {
	addr := net.ParseIP(ip)
	if addr == nil || port <= 0 || port > 65535 {
		return nil, errors.New("trace: geçersiz hedef")
	}
	ctx, cancel := context.WithTimeout(ctx, Total)
	defer cancel()
	hops := make([]Hop, MaxHops)
	errs := make(chan error, MaxHops)
	for i := range hops {
		go func(ttl int) {
			h, err := probeFunc(ctx, addr, port, ttl)
			h.TTL = ttl
			hops[ttl-1] = h
			errs <- err
		}(i + 1)
	}
	var firstErr error
	for range hops {
		if err := <-errs; err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if firstErr != nil && errors.Is(firstErr, ErrUnsupported) {
		return nil, firstErr
	}
	return assemble(addr, port, hops), nil
}

// assemble hedefe ulaşılan ilk atlamada keser; sondaki yanıtsız atlamaları
// teke indirir (tümü * olan 15 satır yerine son yanıtlı + bir *).
func assemble(addr net.IP, port int, hops []Hop) *Result {
	sort.Slice(hops, func(i, j int) bool { return hops[i].TTL < hops[j].TTL })
	res := &Result{IP: addr.String(), Port: port}
	for _, h := range hops {
		if h.IP != "" && net.ParseIP(h.IP).Equal(addr) {
			h.Reached = true
		}
		res.Hops = append(res.Hops, h)
		if h.Reached || h.Unreachable {
			res.Reached = h.Reached
			return res
		}
	}
	last := -1
	for i, h := range res.Hops {
		if h.IP != "" {
			last = i
		}
	}
	if last+2 < len(res.Hops) {
		res.Hops = res.Hops[:last+2]
	}
	return res
}
