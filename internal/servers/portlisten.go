package servers

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// MetricPortListen beklenen port dinlemiyor kuralı (ÜRÜN-145): kuralın bölüm
// alanındaki port listesinden (ör. "443,3306/udp"; protokol yoksa tcp) son
// envanterde dinlemeyenlerin sayısı. Envanter yoksa ya da bayatsa
// değerlendirilmez; olayın konusu eksik portlar.
const MetricPortListen = "port_listen"

// MaxListenPorts bir kuraldaki en çok port sayısı.
const MaxListenPorts = 16

// portStale bu kadar eski envanterle karar verilmez (ajan 12 turda bir
// değişmese de gönderir: 5 dk x 12 = 1 sa; iki katı pay).
const portStale = 2 * time.Hour

// NormalizePortList port listesini doğrular ve tek biçime getirir: virgülle
// ayrılmış, artan sıralı, yinelenmesiz "443,3306/udp" (tcp yazılmaz).
// Boş liste, geçersiz port ya da MaxListenPorts aşımı false döner.
func NormalizePortList(s string) (string, bool) {
	keys, ok := parsePortList(s)
	if !ok {
		return "", false
	}
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = strings.TrimSuffix(k, "/tcp")
	}
	return strings.Join(out, ","), true
}

// parsePortList listeyi "443/tcp" anahtarlarına çevirir (sıralı, yinelenmesiz).
func parsePortList(s string) ([]string, bool) {
	type pk struct {
		port  int
		proto string
	}
	var list []pk
	for _, f := range strings.Split(strings.ToLower(s), ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		num, proto, has := strings.Cut(f, "/")
		num, proto = strings.TrimSpace(num), strings.TrimSpace(proto)
		if !has {
			proto = "tcp"
		}
		if proto != "tcp" && proto != "udp" {
			return nil, false
		}
		n, err := strconv.Atoi(num)
		if err != nil || n < 1 || n > 65535 {
			return nil, false
		}
		e := pk{n, proto}
		if !slices.Contains(list, e) {
			list = append(list, e)
		}
	}
	if len(list) == 0 || len(list) > MaxListenPorts {
		return nil, false
	}
	slices.SortFunc(list, func(a, b pk) int {
		if a.port != b.port {
			return a.port - b.port
		}
		return strings.Compare(a.proto, b.proto)
	})
	out := make([]string, len(list))
	for i, e := range list {
		out[i] = store.PortKey(e.proto, e.port)
	}
	return out, true
}

// missingPorts listedeki portlardan dinlemeyenler (kısa biçim: tcp yazılmaz).
func missingPorts(list string, open map[string]bool) []string {
	keys, ok := parsePortList(list)
	if !ok {
		return nil
	}
	var out []string
	for _, k := range keys {
		if !open[k] {
			out = append(out, strings.TrimSuffix(k, "/tcp"))
		}
	}
	return out
}

// portWait eksikliğin başladığı an (kural kimliğine göre; süre şartı için).
type portWait struct {
	mu    sync.Mutex
	since map[int64]time.Time
}

func (w *portWait) mark(id int64, missing bool, now time.Time) time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.since == nil {
		w.since = map[int64]time.Time{}
	}
	if !missing {
		delete(w.since, id)
		return now
	}
	t, ok := w.since[id]
	if !ok {
		w.since[id] = now
		t = now
	}
	return t
}

var portWaits portWait

// evaluatePortListen port_listen kuralı: listedeki portlardan en az eşik kadarı
// minutes boyunca envanterde dinlemiyorsa olay açılır (konu eksik portlar);
// eksik sayısı eşiğin altına inince kapanır. Envanter yoksa ya da bayatsa
// (ajan envanter göndermiyor) karar verilmez, açık olay olduğu gibi kalır.
func (s *Service) evaluatePortListen(ctx context.Context, p store.Probe, host *metrics.Host, a *store.ServerAlert, now time.Time) {
	at, open, err := s.store.InventoryPorts(ctx, p.ID)
	if err != nil {
		s.log.Error("envanter portları okunamadı", "sunucu", p.Name, "hata", err)
		return
	}
	if at == 0 || now.Sub(time.Unix(at, 0)) > portStale {
		return
	}
	miss := missingPorts(a.Mount, open)
	v := float64(len(miss))
	subject := strings.Join(miss, ",")
	if !a.Firing {
		since := portWaits.mark(a.ID, levelOf(a, v, "") != "", now)
		if now.Sub(since) < time.Duration(a.Minutes)*time.Minute {
			return
		}
		if lvl := levelOf(a, v, ""); lvl != "" {
			a.Level = lvl
			s.fire(ctx, p, host, a, v, now, nil, subject)
		}
		return
	}
	portWaits.mark(a.ID, false, now)
	lvl := ""
	switch {
	case v >= a.Threshold:
		lvl = store.LevelCritical
	case a.WarnThreshold > 0 && v >= a.WarnThreshold:
		lvl = store.LevelWarning
	}
	switch {
	case lvl == "":
		s.resolve(ctx, p, host, a, v, now, nil)
	case lvl != a.Level:
		s.changeLevel(ctx, p, host, a, lvl, v, now)
	default:
		if err := s.store.UpdateServerIncidentValue(ctx, a.ID, v); err != nil {
			s.log.Error("sunucu olayının değeri yazılamadı", "sunucu", p.Name, "hata", err)
		}
	}
}
