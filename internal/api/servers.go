package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/brand"
	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/servers"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Sunucu takibi (docs/PLAN.md §12) -----------------------------------------------------
//
// Her kontrol noktası aynı zamanda bir sunucu ajanıdır: host'u görebiliyorsa
// dakikada bir metrik örneği gönderir (POST /api/probe/metrics). Sunucu
// ekranları izleyicilere de açıktır; müşteri kısıtlı izleyiciler (yalnızca
// kendisine atanmış monitörleri gören) sunucuları hiç göremez.

const (
	serverEventsDays  = 90
	serverEventsLimit = 200
)

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("GET /api/servers", s.auth(s.serversOnly(s.listServers)))
		mux.Handle("POST /api/servers", s.admin(s.createServer))
		mux.Handle("GET /api/servers/{id}", s.auth(s.serversOnly(s.getServer)))
		mux.Handle("GET /api/servers/{id}/stats", s.auth(s.serversOnly(s.serverStats)))
		mux.Handle("GET /api/servers/{id}/traffic", s.auth(s.serversOnly(s.serverTraffic)))
		mux.Handle("GET /api/servers/{id}/timeline", s.auth(s.serversOnly(s.serverTimeline)))
		mux.Handle("GET /api/servers/{id}/events", s.auth(s.serversOnly(s.serverEvents)))
		mux.Handle("PUT /api/servers/{id}/alerts", s.editor(s.putServerAlerts))
		mux.Handle("PUT /api/servers/{id}/notifications", s.editor(s.putServerNotifications))

		mux.Handle("POST /api/probe/metrics", s.probeOnly(s.probeMetrics))
	})
}

// serverProbe kimliği verilen sunucuyu okur. Kayıt bir kontrol noktasıysa
// (iki tür birbirinin ekranında görünmez) veya kısıtlı kullanıcıya atanmamışsa
// bulunamadı sayılır (varlığı da belli olmasın).
func (s *Server) serverProbe(r *http.Request, id int64) (store.Probe, error) {
	p, err := s.store.GetProbe(r.Context(), id)
	if err == nil && (p.Kind != store.ProbeKindServer || !visibleTo(userFrom(r)).canServer(p.ID)) {
		return store.Probe{}, store.ErrNotFound
	}
	return p, err
}

// serversOnly kendisine hiç sunucu atanmamış müşteri kısıtlı izleyiciyi
// sunucu ekranlarından uzak tutar; atanmışsa yalnızca onları görür.
func (s *Server) serversOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if u := userFrom(r); u.Restricted() && len(u.ServerIDs) == 0 {
			writeError(w, http.StatusForbidden, "Sunuculara erişim yetkiniz yok")
			return
		}
		h(w, r)
	}
}

func (s *Server) listServers(w http.ResponseWriter, r *http.Request) {
	probes, err := s.store.ListProbesOfKind(r.Context(), store.ProbeKindServer)
	if err != nil {
		s.dbError(w, err)
		return
	}
	vis := visibleTo(userFrom(r))
	probes = slices.DeleteFunc(probes, func(p store.Probe) bool { return !vis.canServer(p.ID) })
	rules, err := s.store.AllServerAlerts(r.Context())
	if err != nil {
		s.dbError(w, err)
		return
	}
	admin := isPageAdmin(userFrom(r))
	lang := responseLang(w)
	sec, err := s.store.SecSummaries(r.Context())
	if err != nil {
		s.dbError(w, err)
		return
	}
	out := make([]servers.View, len(probes))
	for i, p := range probes {
		out[i] = s.servers.View(r.Context(), p, rules[p.ID], false)
		if v, ok := sec[p.ID]; ok {
			out[i].Security = &v
		}
		out[i].Localize(lang)
		if !admin {
			out[i].HideIPLock() // sabitlenmiş IP yalnızca yöneticiye
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"servers": out})
}

// serverDetail sunucu detayı: görünüm + kurallar + kanallar (seviyeleriyle).
type serverDetail struct {
	servers.View
	Alerts          []store.ServerAlert              `json:"alerts"`
	NotificationIDs []int64                          `json:"notification_ids"`
	Bindings        []store.ProbeNotificationBinding `json:"notification_bindings"`
}

func (s *Server) getServer(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := s.serverProbe(r, id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	rules, err := s.store.ServerAlerts(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	ids := []int64{}
	bindings := []store.ProbeNotificationBinding{}
	// Bildirim bağlantıları monitörlerde olduğu gibi yalnızca editör ve yöneticiye.
	if canSeeConfig(userFrom(r)) {
		if bindings, err = s.store.ProbeNotificationBindings(r.Context(), id); err != nil {
			s.dbError(w, err)
			return
		}
		for _, b := range bindings {
			ids = append(ids, b.NotificationID)
		}
	}
	v := s.servers.View(r.Context(), p, rules, true)
	if sec, err := s.store.SecSummaries(r.Context()); err == nil {
		if x, ok := sec[id]; ok {
			v.Security = &x
		}
	}
	v.Localize(responseLang(w))
	if !isPageAdmin(userFrom(r)) {
		v.HideIPLock() // sabitlenmiş IP yalnızca yöneticiye
	}
	// Denetim kuralları (metric=check) kendi uçlarında yönetilir (checks.go).
	writeJSON(w, http.StatusOK, serverDetail{View: v, Alerts: withoutCheckRules(rules), NotificationIDs: ids, Bindings: bindings})
}

// serverTraffic aylık ağ trafiği toplamı ve 95. yüzdelik (ÜRÜN-119);
// ?month=YYYY-AA, boşsa bu ay.
func (s *Server) serverTraffic(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.serverProbe(r, id); err != nil {
		s.dbError(w, err)
		return
	}
	m, ok := servers.ParseMonth(r.URL.Query().Get("month"), time.Now())
	if !ok {
		writeError(w, http.StatusBadRequest, "Ay YYYY-AA biçiminde ve gelecekte olmamalı")
		return
	}
	t, err := s.servers.Traffic(r.Context(), id, m)
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) serverStats(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.serverProbe(r, id); err != nil {
		s.dbError(w, err)
		return
	}
	rng := r.URL.Query().Get("range")
	if rng == "" {
		rng = "24h"
	}
	series, ok, err := s.servers.Series(r.Context(), id, rng)
	if !ok {
		writeError(w, http.StatusBadRequest, "Aralık 1h, 24h, 7d veya 30d olmalı")
		return
	}
	if err != nil {
		s.dbError(w, err)
		return
	}
	if q := r.URL.Query().Get("lite"); q == "1" || q == "true" {
		// Mobil: en çok 96 nokta, kova başına ortalama + en büyük (P4).
		writeJSON(w, http.StatusOK, servers.Lite(series, servers.LiteMaxPoints))
		return
	}
	writeJSON(w, http.StatusOK, series)
}

// serverEventView uyarı geçmişi kaydı; ended_at sürüyorsa null.
type serverEventView struct {
	ID        int64   `json:"id"`
	Metric    string  `json:"metric"`
	Mount     string  `json:"mount"`
	Value     float64 `json:"value"`
	Threshold float64 `json:"threshold"`
	StartedAt int64   `json:"started_at"`
	EndedAt   *int64  `json:"ended_at"`
}

// timelineKinds süzgeç için geçerli sayılan olay türü biçimi.
var timelineKindRe = regexp.MustCompile(`^[a-z_]{1,32}$`)

// serverTimeline sunucu olay zaman çizelgesi (sayfalı: before = son satırın zamanı).
func (s *Server) serverTimeline(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.serverProbe(r, id); err != nil {
		s.dbError(w, err)
		return
	}
	q := r.URL.Query()
	limit := 50
	if n, err := strconv.Atoi(q.Get("limit")); err == nil && n > 0 {
		limit = min(n, 200)
	}
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	var kinds []string
	for k := range strings.SplitSeq(q.Get("kind"), ",") {
		if timelineKindRe.MatchString(k) {
			kinds = append(kinds, k)
		}
	}
	if len(kinds) > 20 {
		kinds = kinds[:20]
	}
	// Bir fazla okunur: aynı saniyedeki satırlar sayfa sınırında bölünmesin.
	list, err := s.store.TimelineEvents(r.Context(), store.TimelineFilter{ProbeIDs: []int64{id}, Before: before, Kinds: kinds, Limit: limit + 1})
	if err != nil {
		s.dbError(w, err)
		return
	}
	list, more := timelinePage(list, limit)
	writeJSON(w, http.StatusOK, map[string]any{"events": list, "more": more})
}

// timelinePage limit+1 satırlık sonucu sayfaya indirir. Son saniyenin tamamı
// sonraki sayfaya kalır (tek saniyede sayfadan fazla olay yoksa): before sınırı
// saniyedir, aynı saniyedeki satırlar bölünmemeli.
func timelinePage(list []store.TimelineEvent, limit int) ([]store.TimelineEvent, bool) {
	if len(list) <= limit {
		return list, false
	}
	list = list[:limit]
	if last := list[len(list)-1].Time; list[0].Time != last {
		for len(list) > 0 && list[len(list)-1].Time == last {
			list = list[:len(list)-1]
		}
	}
	return list, true
}

func (s *Server) serverEvents(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.serverProbe(r, id); err != nil {
		s.dbError(w, err)
		return
	}
	since := s.now().AddDate(0, 0, -serverEventsDays).Unix()
	list, err := s.store.ServerAlertEvents(r.Context(), id, since, serverEventsLimit)
	if err != nil {
		s.dbError(w, err)
		return
	}
	out := make([]serverEventView, len(list))
	for i, e := range list {
		out[i] = serverEventView{ID: e.ID, Metric: e.Metric, Mount: e.Mount, Value: e.Value, Threshold: e.Threshold, StartedAt: e.StartedAt}
		if e.EndedAt != 0 {
			out[i].EndedAt = &e.EndedAt
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": out})
}

type alertInput struct {
	Metric    string  `json:"metric"`
	Mount     string  `json:"mount"` // disk: bölüm ("" = en dolu bölüm); container: konteyner adı ("" = herhangi biri)
	Threshold float64 `json:"threshold"`
	Minutes   int     `json:"minutes"`
	Active    *bool   `json:"active"`
	// WarnThreshold isteğe bağlı uyarı eşiği (0 = yok; kritik eşikten küçük olmalı).
	WarnThreshold float64 `json:"warn_threshold"`
}

// diskMountRe disk kuralındaki bölüm: Linux bağlama noktası (/home) veya
// Windows sürücüsü/klasöre bağlı birim (D:, C:\Veri); denetim karakteri yok.
var diskMountRe = regexp.MustCompile(`^(/|[A-Za-z]:(\\|$))[^\x00-\x1f]*$`)

// containerNameRe Docker konteyner adı (harf, rakam, _ . -).
var containerNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

// maxAlertRules bir sunucudaki en fazla kural (disk kuralları bölüm başına ayrıdır).
const maxAlertRules = 80

// validateAlerts kuralları doğrular ve kayıt biçimine çevirir.
func validateAlerts(in []alertInput) ([]store.ServerAlert, error) {
	if len(in) > maxAlertRules {
		return nil, fmt.Errorf("En fazla %d kural olabilir", maxAlertRules)
	}
	seen := map[string]bool{}
	out := make([]store.ServerAlert, 0, len(in))
	for _, a := range in {
		a.Metric = strings.TrimSpace(a.Metric)
		if !servers.ValidMetric(a.Metric) {
			return nil, errors.New("Metrik cpu, iowait, steal, mem, swap, disk, load, temp, net, offline, container, reboot, disk_forecast, disk_fast, inode, ro_fs, kernel_err, oom, zombies, failed_units, raid, smart, ups, lvm_thin, ipmi, wg_peer, swarm_replicas, ceph, clock, conntrack, tcp_retrans, tcp_estab, tcp_timewait, psi_mem, psi_io, fd, swap_io, disk_busy, disk_await, container_mem, container_cpu, container_health, container_restart, port_listen, net_link, net_err, net_drop, sec_updates_age, reboot_required, auth_failed, av_signature_age, av_off, firewall_off veya wu_failed olmalı")
		}
		a.Mount = strings.TrimSpace(a.Mount)
		switch {
		case a.Metric == servers.MetricContainer, a.Metric == servers.MetricContainerMem, a.Metric == servers.MetricContainerCPU, a.Metric == servers.MetricContainerHealth, a.Metric == servers.MetricContainerRestart:
			if a.Mount != "" && !containerNameRe.MatchString(a.Mount) {
				return nil, errors.New("Konteyner adı harf, rakam, alt çizgi, nokta ve tireden oluşmalı")
			}
		case a.Metric == servers.MetricFailedUnits:
			if a.Mount != "" && !servers.UnitFilterValid(a.Mount) {
				return nil, errors.New("Birim süzgeci systemd birim ya da Windows hizmet adı veya * ? içeren kalıp olmalı, ör. nginx.service, backup-* veya MSSQL$SQLEXPRESS")
			}
		case a.Metric == servers.MetricRaid:
			if a.Mount != "" && !servers.RaidFilterValid(a.Mount) {
				return nil, errors.New("RAID süzgeci dizi ya da havuz adı olmalı, ör. md0 veya rpool")
			}
		case a.Metric == servers.MetricSmart:
			if a.Mount != "" && !servers.RaidFilterValid(a.Mount) {
				return nil, errors.New("SMART süzgeci disk adı olmalı, ör. sda veya nvme0")
			}
		case a.Metric == servers.MetricIPMI:
			if a.Mount != "" && !servers.IPMIFilterValid(a.Mount) {
				return nil, errors.New("IPMI süzgeci sensör adı ya da parçası olmalı, ör. FAN1 veya PS")
			}
		case a.Metric == servers.MetricCeph:
			if !servers.CephFilterValid(a.Mount) {
				return nil, errors.New("Ceph kuralı süzgeci boş (sağlık) ya da osd_down olmalı")
			}
		case a.Metric == servers.MetricSwarm:
			if a.Mount != "" && !servers.SwarmFilterValid(a.Mount) {
				return nil, errors.New("Swarm süzgeci servis adı ya da sonu * olan önek olmalı, ör. web veya app_*")
			}
		case a.Metric == servers.MetricWGPeer:
			if a.Mount != "" && !servers.WGFilterValid(a.Mount) {
				return nil, errors.New("WireGuard süzgeci arayüz ya da arayüz/anahtar başı olmalı, ör. wg0 veya wg0/AbCd1234")
			}
		case a.Metric == servers.MetricLVMThin:
			if a.Mount != "" && !servers.RaidFilterValid(a.Mount) {
				return nil, errors.New("Thin pool süzgeci havuz adı olmalı, ör. pve/data veya data")
			}
		case a.Metric == servers.MetricUPS:
			if a.Mount != "" && !servers.RaidFilterValid(a.Mount) {
				return nil, errors.New("UPS süzgeci UPS adı olmalı, ör. ups veya rack-ups")
			}
		case a.Metric == servers.MetricNetLink:
			if a.Mount != "" && !servers.LinkFilterValid(a.Mount) {
				return nil, errors.New("Arayüz adı en çok 64 karakter; harf, rakam, boşluk, nokta, alt çizgi, tire ve parantezden oluşmalı, ör. eth0 veya Ethernet 2")
			}
		case a.Metric == servers.MetricOOM:
			if !servers.OOMFilterValid(a.Mount) {
				return nil, errors.New("OOM süzgeci boşluksuz süreç adı olmalı (en çok 64 karakter), ör. java veya mysqld")
			}
		case a.Metric == servers.MetricKernelErr:
			f, ok := servers.NormalizeKernelErrFilter(a.Mount)
			if !ok {
				return nil, errors.New("Çekirdek hata süzgeci io_error, fs_error, mce, hung_task ve segfault türlerinin virgüllü listesi olmalı")
			}
			a.Mount = f
		case a.Metric == servers.MetricPortListen:
			f, ok := servers.NormalizePortList(a.Mount)
			if !ok {
				return nil, fmt.Errorf("Port listesi 1-65535 arası en çok %d port olmalı, isteğe bağlı /tcp ya da /udp ile, ör. 443,3306 veya 53/udp", servers.MaxListenPorts)
			}
			a.Mount = f
		case a.Metric == servers.MetricRoFS:
			if a.Mount != "" && (!diskMountRe.MatchString(a.Mount) || len([]rune(a.Mount)) > metrics.MaxText) {
				return nil, errors.New("Disk bölümü / ile ya da sürücü harfiyle başlamalı, ör. /home veya D:")
			}
		case a.Metric != servers.MetricDisk:
			a.Mount = "" // bölüm yalnızca disk (ve konteyner adı) kuralında anlamlı
		case a.Mount != "" && (!diskMountRe.MatchString(a.Mount) || len([]rune(a.Mount)) > metrics.MaxText):
			return nil, errors.New("Disk bölümü / ile ya da sürücü harfiyle başlamalı, ör. /home veya D:")
		}
		if key := a.Metric + "\x00" + a.Mount; seen[key] {
			switch {
			case a.Metric == servers.MetricRaid && a.Mount != "":
				return nil, fmt.Errorf("%s dizisi için birden fazla RAID kuralı olamaz", a.Mount)
			case a.Metric == servers.MetricSmart && a.Mount != "":
				return nil, fmt.Errorf("%s diski için birden fazla SMART kuralı olamaz", a.Mount)
			case a.Metric == servers.MetricIPMI && a.Mount != "":
				return nil, fmt.Errorf("%s sensörü için birden fazla IPMI kuralı olamaz", a.Mount)
			case a.Metric == servers.MetricCeph:
				return nil, errors.New("Aynı Ceph kuralı birden fazla olamaz")
			case a.Metric == servers.MetricSwarm && a.Mount != "":
				return nil, fmt.Errorf("%s için birden fazla Swarm kuralı olamaz", a.Mount)
			case a.Metric == servers.MetricWGPeer && a.Mount != "":
				return nil, fmt.Errorf("%s için birden fazla WireGuard kuralı olamaz", a.Mount)
			case a.Metric == servers.MetricLVMThin && a.Mount != "":
				return nil, fmt.Errorf("%s havuzu için birden fazla thin pool kuralı olamaz", a.Mount)
			case a.Metric == servers.MetricUPS && a.Mount != "":
				return nil, fmt.Errorf("%s için birden fazla UPS kuralı olamaz", a.Mount)
			case a.Metric == servers.MetricPortListen:
				return nil, fmt.Errorf("%s portları için birden fazla kural olamaz", a.Mount)
			case a.Metric == servers.MetricOOM && a.Mount != "":
				return nil, fmt.Errorf("%s süreci için birden fazla OOM kuralı olamaz", a.Mount)
			case a.Metric == servers.MetricKernelErr:
				return nil, errors.New("Aynı tür süzgeci için birden fazla çekirdek hata kuralı olamaz")
			case a.Metric == servers.MetricRoFS && a.Mount != "":
				return nil, fmt.Errorf("%s bölümü için birden fazla salt okunur kuralı olamaz", a.Mount)
			case a.Metric == servers.MetricNetLink && a.Mount != "":
				return nil, fmt.Errorf("%s arayüzü için birden fazla bağlantı kuralı olamaz", a.Mount)
			case a.Metric == servers.MetricFailedUnits && a.Mount != "":
				return nil, fmt.Errorf("%s süzgeci için birden fazla birim kuralı olamaz", a.Mount)
			case (a.Metric == servers.MetricContainer || a.Metric == servers.MetricContainerMem || a.Metric == servers.MetricContainerCPU || a.Metric == servers.MetricContainerHealth || a.Metric == servers.MetricContainerRestart) && a.Mount != "":
				return nil, fmt.Errorf("%s konteyneri için birden fazla kural olamaz", a.Mount)
			case a.Mount != "":
				return nil, fmt.Errorf("%s bölümü için birden fazla disk kuralı olamaz", a.Mount)
			}
			return nil, fmt.Errorf("%s için birden fazla kural olamaz", a.Metric)
		} else {
			seen[key] = true
		}
		if servers.MinutesUnused(a.Metric) {
			a.Minutes = 1 // kullanılmaz
		}
		if a.Metric == servers.MetricDiskForecast || a.Metric == servers.MetricDiskFast || servers.SecurityMetric(a.Metric) {
			a.WarnThreshold = 0 // hep "uyarı" seviyesinde; tek eşik
		}
		if a.Metric == servers.MetricAuthFailed {
			// Giriş sayıları saatlik kovalarda: pencere 1-24 saat.
			if a.Minutes < 60 || a.Minutes > 1440 {
				return nil, errors.New("Başarısız giriş penceresi 60-1440 dakika olmalı")
			}
		} else if a.Minutes < 1 || a.Minutes > 60 {
			return nil, errors.New("Süre 1-60 dakika olmalı")
		}
		if servers.Thresholdless(a.Metric) {
			a.Threshold, a.WarnThreshold = 0, 0 // kullanılmaz
		} else if lo, hi := servers.ThresholdRange(a.Metric); a.Threshold != a.Threshold || a.Threshold < lo || a.Threshold > hi {
			return nil, fmt.Errorf("%s eşiği %s ile %s arasında olmalı", a.Metric,
				strconv.FormatFloat(lo, 'f', -1, 64), strconv.FormatFloat(hi, 'f', -1, 64))
		} else if a.WarnThreshold != 0 && (a.WarnThreshold != a.WarnThreshold || a.WarnThreshold < lo || a.WarnThreshold >= a.Threshold) {
			return nil, fmt.Errorf("%s uyarı eşiği %s ile kritik eşik arasında olmalı", a.Metric, strconv.FormatFloat(lo, 'f', -1, 64))
		}
		out = append(out, store.ServerAlert{Metric: a.Metric, Mount: a.Mount, Threshold: a.Threshold, Minutes: a.Minutes,
			Active: a.Active == nil || *a.Active, WarnThreshold: a.WarnThreshold})
	}
	return out, nil
}

// alertSummary işlem kaydı için kısa özet: "cpu %90/10 dk, offline 3 dk (kapalı)".
func alertSummary(rules []store.ServerAlert) string {
	if len(rules) == 0 {
		return "kural yok"
	}
	parts := make([]string, len(rules))
	for i, a := range rules {
		p := a.Metric + " "
		if a.Mount != "" {
			p += a.Mount + " "
		}
		if !servers.Thresholdless(a.Metric) {
			if a.WarnThreshold > 0 {
				p += notify.FormatMetric("tr", a.Metric, a.WarnThreshold) + "→"
			}
			p += notify.FormatMetric("tr", a.Metric, a.Threshold) + "/"
		}
		p += strconv.Itoa(a.Minutes) + " dk"
		if !a.Active {
			p += " (devre dışı)"
		}
		parts[i] = p
	}
	return strings.Join(parts, ", ")
}

func (s *Server) putServerAlerts(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := s.serverProbe(r, id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	var in struct {
		Alerts []alertInput `json:"alerts"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	rules, err := validateAlerts(in.Alerts)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// Denetim kuralları bu formda yok: korunur (yoksa kaydetme silerdi).
	keep, err := s.store.CheckAlerts(r.Context(), id, "")
	if err != nil {
		s.dbError(w, err)
		return
	}
	saved, err := s.store.ReplaceServerAlerts(r.Context(), id, append(rules, keep...), s.now().Unix())
	if err != nil {
		s.dbError(w, err)
		return
	}
	saved = withoutCheckRules(saved)
	s.audit(r, store.User{}, "server.alerts", "server", id, p.Name, alertSummary(saved))
	s.servers.Publish(r.Context(), id)
	writeJSON(w, http.StatusOK, map[string]any{"alerts": saved})
}

func (s *Server) putServerNotifications(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := s.serverProbe(r, id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	// notification_ids (eski istemci: hepsi tüm seviyeleri alır) ya da
	// notification_bindings (kanal + seviye: "" hepsi, warning, critical).
	var in struct {
		NotificationIDs []int64                          `json:"notification_ids"`
		Bindings        []store.ProbeNotificationBinding `json:"notification_bindings"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	levels := map[int64]string{}
	ids := []int64{}
	add := func(nid int64, level string) error {
		if !store.ValidLevel(level) {
			return errors.New("Kanal seviyesi boş, warning veya critical olmalı")
		}
		if !slices.Contains(ids, nid) {
			ids = append(ids, nid)
		}
		levels[nid] = level
		return nil
	}
	for _, b := range in.Bindings {
		if err := add(b.NotificationID, b.Level); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if len(in.Bindings) == 0 {
		for _, nid := range in.NotificationIDs {
			add(nid, "")
		}
	}
	slices.Sort(ids)
	names, err := s.store.NotificationNames(r.Context(), ids)
	if err != nil {
		s.dbError(w, err)
		return
	}
	list := make([]string, 0, len(ids))
	bindings := make([]store.ProbeNotificationBinding, 0, len(ids))
	for _, nid := range ids {
		name, ok := names[nid]
		if !ok {
			writeError(w, http.StatusBadRequest, "Seçilen bildirim kanalı bulunamadı")
			return
		}
		if lvl := levels[nid]; lvl != "" {
			name += " (" + lvl + ")"
		}
		list = append(list, name)
		bindings = append(bindings, store.ProbeNotificationBinding{NotificationID: nid, Level: levels[nid]})
	}
	if err := s.store.SetProbeNotificationBindings(r.Context(), id, bindings); err != nil {
		s.dbError(w, err)
		return
	}
	detail := "kanal yok"
	if len(list) > 0 {
		detail = "kanallar: " + strings.Join(list, ", ")
	}
	s.audit(r, store.User{}, "server.notifications", "server", id, p.Name, detail)
	writeJSON(w, http.StatusOK, map[string]any{"notification_ids": ids, "notification_bindings": bindings})
}

// probeMetrics ajanın metrik örneği. Bilinmeyen alanlar kabul edilir (yeni
// sürüm ajan eski sunucuya da gönderebilsin). Örneğin zamanı olarak sunucunun
// alış zamanı kullanılır. Metrik toplama kapalıysa örnek yok sayılır (ajan iş
// listesinde metrics_interval=0 görünce göndermeyi bırakır).
func (s *Server) probeMetrics(w http.ResponseWriter, r *http.Request) {
	p := probeFrom(r)
	var in metrics.Sample
	body := http.MaxBytesReader(w, r.Body, metrics.MaxBodyBytes)
	if err := json.NewDecoder(body).Decode(&in); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "İstek gövdesi çok büyük")
			return
		}
		writeError(w, http.StatusBadRequest, "Geçersiz istek gövdesi: "+err.Error())
		return
	}
	if _, err := io.Copy(io.Discard, body); err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "İstek gövdesi çok büyük")
		return
	}
	err := s.servers.Ingest(r.Context(), p, in)
	switch {
	case errors.Is(err, servers.ErrEmptySample):
		writeError(w, http.StatusBadRequest, "Örnekte stats veya unavailable alanı olmalı")
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusUnauthorized, "Geçersiz kontrol noktası token'ı")
	case err != nil:
		s.dbError(w, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// serverSetupCommands ajan kurulum komutları (§12.2): host'u gören Docker
// konteyneri, doğrudan kurulum (systemd) ve Windows hizmeti (PowerShell).
// Program token'sız indirilir ve komuta gömülü SHA-256 ile doğrulanır; token
// yalnızca 0600 izinli env dosyasına heredoc ile yazılır (hiçbir sürecin
// argümanında görünmez, bkz. installcmd.go). Aynı komut tekrar çalıştırılınca
// ajan güncellenir.
// Ajan biriminin dosya sistemi sınırı (GUV2-O4): kök salt okunur, ev
// dizinleri salt okunur (yedek klasörü denetimi okuyabilsin). Yazılabilir
// kalanlar: program dizini (kendi kendini güncelleme, durum dosyaları:
// PROBE_STATE_DIR varsayılanı), günlükler (eklenti kaydı, dnf/zypper günlüğü)
// ve paket yöneticisi önbellekleri (güvenlik sekmesindeki güncelleme
// sorgusu dnf -C/apt-get -s ile önbelleğe kilit ve çözücü dosyası yazar).
// "-" öneki: dizin yoksa birim yine başlar. Eklentiler systemd-run ile ayrı
// geçici birimde ya da ajanın kafesinde (kafes_linux.go) çalışır.
const (
	agentUnitProtectSystem = "ProtectSystem=strict"
	// Eklenti kafesi (GUV2-O4b) ajan çatalladığı süreçte ad alanı + bağlama
	// (SYS_ADMIN), nobody'ye geçiş (SETUID/SETGID) ve sınır kümesi düşürme
	// (SETPCAP), zaman aşımında nobody sürecini öldürme (KILL) ister; bunlar
	// yoksa ajan eklentiyi systemd-run ile çalıştırır. Delegate=yes: kafes her
	// çalıştırmayı bellek/görev/CPU sınırlı alt cgroup'ta başlatır.
	agentUnitCaps      = "CapabilityBoundingSet=CAP_NET_RAW CAP_DAC_READ_SEARCH CAP_SYS_ADMIN CAP_SETUID CAP_SETGID CAP_SETPCAP CAP_KILL"
	agentUnitReadWrite = "ReadWritePaths=/usr/local/bin -/var/log -/var/lib/bekci-betik -/var/cache/apt -/var/cache/dnf -/var/cache/libdnf5 -/var/cache/yum -/var/cache/zypp -/var/lib/dnf -/var/lib/zypp"
)

func (s *Server) serverSetupCommands(server, token string) (dockerAgent, systemd, windows string) {
	dockerAgent = s.serverDockerCommand(server, token, false)
	amd, arm := s.linuxSHAs()

	// systemd: sunucunun mimarisine uygun program /usr/local/bin/uptime'a iner
	// ve SHA-256 ile doğrulanır; yalnızca bu komut tekrar çalıştırıldığında
	// yenilenir (hizmet yeniden başlarken indirmez). Token yalnızca root'un
	// okuyabildiği env dosyasında. Sertleştirme: ayrıcalık yükseltme kapalı,
	// bellek sınırlı, geçici dizin özel, kök salt okunur (agentUnitReadWrite).
	body := []string{
		linuxArchCase(amd, arm, "exit 1"),
		`U="` + server + `/api/probe/binary?os=linux&arch=$A"`,
		"F=/usr/local/bin/uptime",
		`if command -v curl >/dev/null 2>&1; then curl -fsSL -o "$F.new" "$U"; else wget -qO "$F.new" "$U"; fi`,
		`if ! echo "$S  $F.new" | sha256sum -c - >/dev/null; then rm -f "$F.new"; echo "Program özeti (SHA-256) uyuşmuyor: kurulum komutunu panelden yenileyin" >&2; exit 1; fi`,
		`chmod 755 "$F.new"`,
		`mv -f "$F.new" "$F"`,
	}
	body = append(body, envFileSteps(agentEnvPath, installEnvLines(server, token, "ADDR=-"))...)
	body = append(body,
		"cat > /etc/systemd/system/uptime-agent.service <<'UPTIME_UNIT'",
		"[Unit]", "Description="+brand.Name+" agent", "After=network-online.target", "Wants=network-online.target", "",
		"[Service]", "EnvironmentFile="+agentEnvPath,
		"ExecStart=/usr/local/bin/uptime probe", "Restart=always", "RestartSec=10",
		"NoNewPrivileges=yes", "PrivateTmp=yes", "MemoryMax=256M", "Delegate=yes", agentUnitCaps,
		agentUnitProtectSystem, agentUnitReadWrite, "ProtectHome=read-only",
		"RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6 AF_NETLINK", "",
		"[Install]", "WantedBy=multi-user.target",
		"UPTIME_UNIT",
		"systemctl daemon-reload",
		"systemctl enable uptime-agent",
		"systemctl restart uptime-agent",
		`echo "`+brand.Name+` ajanı kuruldu ve başlatıldı (durum: systemctl status uptime-agent)"`,
	)
	systemd = rootScript(body...)
	// Windows komutu Windows programının kendi özetiyle doğrular (sunucunun
	// Linux programının özeti değil).
	return dockerAgent, systemd, windowsAgentCommand(server, token, s.agentBinarySHA256("windows", "amd64"))
}

// serverDockerCommand host'u gören Docker ajanı kurulum komutu. Docker soketi
// yalnız sock true iken bağlanır (kapsayıcı envanteri istenirse): ":ro" soketi
// korumaz, soketi okuyabilen süreç Docker API'siyle ana makinede tam yetki
// alabilir (rapor 2/3 O3). Varsayılan komut soketsizdir.
func (s *Server) serverDockerCommand(server, token string, sock bool) string {
	hostFlags := "--network host --pid host -v /:/host:ro,rslave "
	if sock {
		hostFlags += "-v /var/run/docker.sock:/var/run/docker.sock:ro "
	}
	hostFlags += "-e HOST_PROC=/host/proc -e HOST_SYS=/host/sys -e HOST_ETC=/host/etc -e HOST_ROOT=/host -e ADDR=- "
	amd, arm := s.linuxSHAs()
	return dockerInstallCommand(agentEnvPath, installEnvLines(server, token),
		"docker run -d --name uptime-agent --restart unless-stopped "+serverHardenFlags+hostFlags, s.ProbeImage, "uptime-agent-bin", amd, arm)
}

// windowsAgentCommand Yönetici PowerShell'de çalıştırılan tek satırlık kurulum
// (Windows PowerShell 5.1 ve PowerShell 7). Program %ProgramFiles%\Uptime'a
// geçici adla token'sız indirilir ve SHA-256 ile doğrulanır; "uptime service
// install" ayarları yalnızca yöneticilerin okuyabildiği
// %ProgramFiles%\Uptime\agent.env'e yazar, çalışan hizmeti durdurup programı
// değiştirir, hizmeti kurar/günceller (hata olursa yeniden başlat) ve başlatır.
// Token komut satırı argümanı olarak değil, oturumun ortam değişkeniyle
// verilir (süreç listesinde görünmez) ve sonunda silinir. http sunucuda
// PROBE_ALLOW_INSECURE=1 de aynı yolla verilir. PSReadLine 2.2+ "token" geçen
// satırı geçmiş dosyasına yazmaz; eski sürümler için arayüzde not vardır.
// İlerleme çubuğu 5.1'de indirmeyi çok yavaşlattığı için kapatılır. Windows
// programı sunucuda yoksa (özet boş) doğrulamasız kurulum yapılmaz: komut
// açıklamalı bir hatayla durur.
func windowsAgentCommand(server, token, sha string) string {
	if sha == "" {
		return `throw "Ana sunucuda Windows (amd64) ajan programı yok; programı AGENT_DIR klasörüne uptime-windows-amd64.exe adıyla koyun (resmi Docker imajı içerir) ve komutu panelden yenileyin"`
	}
	// İndirilen program, indirmeden önce hesaplanan SHA-256 ile doğrulanır;
	// uymuyorsa kurulum durur. İndirme veya kurulum hata verse de (finally)
	// geçici program ve token oturum ortamından silinir.
	inner := []string{
		"$d=Join-Path $env:ProgramFiles 'Uptime'",
		"New-Item -ItemType Directory -Force -Path $d | Out-Null",
		"$f=Join-Path $d 'uptime-setup.exe'",
		`Invoke-WebRequest -UseBasicParsing -Uri "$env:PROBE_SERVER/api/probe/binary?os=windows&arch=amd64" -OutFile $f`,
		fmt.Sprintf(`if ((Get-FileHash $f -Algorithm SHA256).Hash -ne '%s') { throw "Program bütünlük doğrulaması başarısız (SHA-256 uyuşmuyor)" }`, strings.ToUpper(sha)),
		"& $f service install", "$c=$LASTEXITCODE",
	}
	parts := []string{
		"$ErrorActionPreference='Stop'",
		"$ProgressPreference='SilentlyContinue'",
		"[Net.ServicePointManager]::SecurityProtocol=[Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12",
		"$env:PROBE_SERVER=" + psQuote(server),
		"$env:PROBE_TOKEN=" + psQuote(token),
	}
	cleanup := "Remove-Item Env:PROBE_TOKEN -ErrorAction SilentlyContinue"
	if strings.HasPrefix(server, "http://") {
		parts = append(parts, "$env:PROBE_ALLOW_INSECURE='1'")
		cleanup += "; Remove-Item Env:PROBE_ALLOW_INSECURE -ErrorAction SilentlyContinue"
	}
	return strings.Join(append(parts,
		"$f=$null; $c=1",
		"try { "+strings.Join(inner, "; ")+" } finally { if ($f) { Remove-Item $f -Force -ErrorAction SilentlyContinue }; "+cleanup+" }",
		`if ($c -ne 0) { throw "Kurulum tamamlanamadı (çıkış kodu $c)" }`,
	), "; ")
}

// psQuote PowerShell tek tırnaklı metni (içindeki ' iki kez yazılır; $ ve `
// tek tırnakta yorumlanmaz).
func psQuote(v string) string { return "'" + strings.ReplaceAll(v, "'", "''") + "'" }

// withoutCheckRules genel uyarı formundan denetim kurallarını ayırır.
func withoutCheckRules(in []store.ServerAlert) []store.ServerAlert {
	out := make([]store.ServerAlert, 0, len(in))
	for _, a := range in {
		if a.Metric != store.MetricCheck {
			out = append(out, a)
		}
	}
	return out
}
