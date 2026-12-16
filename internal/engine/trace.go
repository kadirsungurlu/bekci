package engine

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/store"
	"github.com/kadirsungurlu/bekci/internal/trace"
)

// Hata anında yol tanısı (ÜRÜN-59) -------------------------------------------
//
// Olay açılırken (yalnız ilk başarısız kontrol; olay sürerken tekrarlanmaz)
// ağ katmanı hatası varsa panelden hedefe iz sürülür ve olay geçmişine
// "trace" kaydı yazılır. Yalnız ana sunucunun kendi kontrolünde (çok
// konumluda yol konumdan konuma değişir). Toplu kesintide aynı anda en çok
// traceConcurrent iz; fazlası atlanır. DIAG_TRACE=off kapatır.

const traceConcurrent = 4

var traceSem = make(chan struct{}, traceConcurrent)

// traceClasses iz sürmeye değer hata sınıfları (bağlantı reddi hedefe
// ulaşıldığını, çözümleme hatası IP olmadığını gösterir).
var traceClasses = map[string]bool{check.ClassTimeout: true, check.ClassUnreachable: true, check.ClassReset: true}

// traceInTests testlerde izi açar (varsayılan kapalı: olay geçmişi sayan
// testler arka plandaki kayda takılmasın).
var traceInTests = false

func traceOff() bool {
	if testing.Testing() && !traceInTests {
		return true
	}
	v := strings.ToLower(strings.TrimSpace(os.Getenv("DIAG_TRACE")))
	return v == "off" || v == "0" || v == "false"
}

// traceTarget başarısız kontrolün ayrıntısından iz hedefini çıkarır: host
// (IP ya da ad), port. Uygun değilse host boş.
func traceTarget(d *check.Detail) (string, int) {
	if d == nil {
		return "", 0
	}
	if g := d.Diag; g != nil {
		if !traceClasses[g.ErrorClass] {
			return "", 0
		}
		host := ""
		if len(g.Resolved) > 0 {
			host = g.Resolved[0]
		} else if h, _, err := net.SplitHostPort(g.Target); err == nil {
			host = h
		} else if net.ParseIP(g.Target) != nil {
			host = g.Target
		}
		port := g.Port
		if port == 0 {
			port = 80 // ping vb.: yol için herhangi bir TCP portu yeter
		}
		return host, port
	}
	// HTTP: yanıt alınamadıysa (durum kodu yok) ve hata ağ katmanındaysa.
	if d.Method == "" || d.Status != 0 || d.Error == "" || !traceClasses[traceHTTPClass(d.Error)] {
		return "", 0
	}
	u, err := url.Parse(d.URL)
	if err != nil || u.Hostname() == "" {
		return "", 0
	}
	port, _ := strconv.Atoi(u.Port())
	if port == 0 {
		port = 80
		if u.Scheme == "https" {
			port = 443
		}
	}
	return u.Hostname(), port
}

// traceHTTPClass HTTP hata metnini sınıflar: check.describeErr'in Türkçe
// iletileri, yoksa check paketinin metin sınıflayıcısı.
func traceHTTPClass(s string) string {
	switch {
	case strings.HasPrefix(s, "Zaman aşımı"):
		return check.ClassTimeout
	case strings.HasPrefix(s, "Hedefe ulaşılamıyor"):
		return check.ClassUnreachable
	case strings.HasPrefix(s, "Bağlantı karşı taraftan kesildi"):
		return check.ClassReset
	}
	return check.ClassifyText(s)
}

// startTrace izi arka planda başlatır; sonuç olay geçmişine eklenir.
// process'in bağlamı dönüşte iptal olur: iz motorun bağlamıyla sürer.
func (r *runner) startTrace(id int64, res check.Result) {
	if id == 0 || r.locs != nil || traceOff() {
		return
	}
	host, port := traceTarget(res.Detail)
	if host == "" {
		return
	}
	select {
	case traceSem <- struct{}{}:
	default:
		return // aynı anda çok iz: toplu kesintide atla
	}
	e, name, where := r.e, r.m.Name, r.e.LocalLocationName()
	e.mu.Lock()
	ectx := e.ctx
	e.mu.Unlock()
	if ectx == nil {
		<-traceSem
		return
	}
	go func() {
		defer func() { <-traceSem }()
		ctx, cancel := context.WithTimeout(ectx, trace.Total+10*time.Second)
		defer cancel()
		ip := host
		if net.ParseIP(host) == nil {
			lctx, cancel := context.WithTimeout(ctx, 3*time.Second)
			ips, err := net.DefaultResolver.LookupIP(lctx, "ip", host)
			cancel()
			if err != nil || len(ips) == 0 {
				return
			}
			ip = ips[0].String()
		}
		tr, err := trace.Run(ctx, ip, port)
		if err != nil || tr == nil || ctx.Err() != nil {
			return
		}
		ev := store.IncidentEvent{Time: time.Now().Unix(), Kind: store.EventTrace, Location: where,
			Message: traceSummary(tr), Data: store.EventData(tr)}
		if err := e.store.AddIncidentEvents(ctx, id, ev); err != nil {
			e.log.Error("iz kaydı yazılamadı", "monitor", name, "hata", err)
		}
	}()
}

// traceSummary saklanan kısa metin (dil arayüzde kurulur; bu yalnız yedek).
func traceSummary(tr *trace.Result) string {
	if tr.Reached {
		return fmt.Sprintf("%s:%d hedefe %d atlamada ulaşıldı", tr.IP, tr.Port, len(tr.Hops))
	}
	last := ""
	for _, h := range tr.Hops {
		if h.IP != "" {
			last = h.IP
		}
	}
	if last == "" {
		return fmt.Sprintf("%s:%d: hiçbir atlamadan yanıt yok", tr.IP, tr.Port)
	}
	return fmt.Sprintf("%s:%d: son yanıt veren atlama %s", tr.IP, tr.Port, last)
}
