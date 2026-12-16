package api

import (
	"errors"
	"net/http"

	"github.com/kadirsungurlu/bekci/internal/maintenance"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Bakım pencereleri: editör ve yönetici yönetir; izleyiciler yalnızca
// görebildikleri monitörleri etkileyen pencereleri okuyabilir.
func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("GET /api/maintenance", s.auth(s.listMaintenance))
		mux.Handle("POST /api/maintenance", s.editor(s.createMaintenance))
		mux.Handle("GET /api/maintenance/{id}", s.auth(s.getMaintenance))
		mux.Handle("PUT /api/maintenance/{id}", s.editor(s.updateMaintenance))
		mux.Handle("DELETE /api/maintenance/{id}", s.editor(s.deleteMaintenance))
		mux.Handle("POST /api/maintenance/{id}/pause", s.editor(s.pauseMaintenance))
		mux.Handle("POST /api/maintenance/{id}/resume", s.editor(s.resumeMaintenance))
		mux.Handle("POST /api/maintenance/{id}/end", s.editor(s.endMaintenance))
	})
}

// maintenanceInput ekleme/düzenleme gövdesi. Stratejiyle ilgisiz alanlar
// gönderilebilir, kaydedilirken temizlenir.
type maintenanceInput struct {
	Title           string  `json:"title"`
	Description     string  `json:"description"`
	Active          *bool   `json:"active"` // gönderilmezse true
	Strategy        string  `json:"strategy"`
	Timezone        string  `json:"timezone"`
	Start           string  `json:"start"`
	End             string  `json:"end"`
	Weekdays        []int   `json:"weekdays"`
	StartTime       string  `json:"start_time"`
	EndTime         string  `json:"end_time"`
	DateFrom        string  `json:"date_from"`
	DateTo          string  `json:"date_to"`
	Cron            string  `json:"cron"`
	DurationMinutes int     `json:"duration_minutes"`
	AllMonitors     bool    `json:"all_monitors"`
	MonitorIDs      []int64 `json:"monitor_ids"`
	// Etiketle seçim (ÜRÜN-56): etiketi taşıyan izleyiciler bakım anında kapsanır.
	TagIDs []int64 `json:"tag_ids"`
	// Sunucular (eski istemci göndermezse: sunucu kapsanmaz).
	AllServers bool    `json:"all_servers"`
	ServerIDs  []int64 `json:"server_ids"`
}

type maintenanceView struct {
	store.Maintenance
	Status    string `json:"status"`     // active | scheduled | ended | inactive
	NextStart int64  `json:"next_start"` // sürüyorsa şu anki, değilse sonraki tekrarın başlangıcı (unix); yoksa 0
	NextEnd   int64  `json:"next_end"`
}

func (s *Server) maintenanceView(m store.Maintenance) maintenanceView {
	st, start, end := maintenance.Status(m, s.now())
	return maintenanceView{Maintenance: m, Status: st, NextStart: start, NextEnd: end}
}

// visibleMaintenance kısıtlı izleyici için pencereyi süzer: tüm monitörleri
// etkileyen veya görebildiği bir monitörü içeren pencereler görünür, monitör
// listesi de görebildikleriyle sınırlanır.
func visibleMaintenance(vis visibility, m store.Maintenance) (store.Maintenance, bool) {
	if vis.all {
		return m, true
	}
	ids := []int64{}
	for _, id := range m.MonitorIDs {
		if vis.can(id) {
			ids = append(ids, id)
		}
	}
	m.MonitorIDs = ids
	tids := []int64{}
	for _, id := range m.TagMonitorIDs {
		if vis.can(id) {
			tids = append(tids, id)
		}
	}
	m.TagMonitorIDs = tids
	// Etiket kimlikleri kapsamlı kullanıcıya gitmez (başka müşterinin
	// etiketini ele verebilir); kapsam çözülmüş listeden görünür.
	if vis.scoped {
		m.TagIDs = []int64{}
	}
	sids := []int64{}
	for _, id := range m.ServerIDs {
		if vis.canServer(id) {
			sids = append(sids, id)
		}
	}
	m.ServerIDs = sids
	// Tüm izleyicileri/sunucuları kapsayan bakım Pro müşterisine de görünür
	// (kendi izleyicilerini etkiler) ama açıklama yöneticinin iç notudur; başka
	// müşterilere ait ayrıntı taşıyabilir, kapsamlı kullanıcıya gitmez.
	if vis.scoped && (m.AllMonitors || m.AllServers) {
		m.Description = ""
	}
	return m, m.AllMonitors || len(ids) > 0 || len(tids) > 0 || m.AllServers || len(sids) > 0
}

func (s *Server) listMaintenance(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListMaintenance(r.Context())
	if err != nil {
		s.dbError(w, err)
		return
	}
	vis := visibleTo(userFrom(r))
	out := make([]maintenanceView, 0, len(list))
	for _, m := range list {
		if m, ok := visibleMaintenance(vis, m); ok {
			out = append(out, s.maintenanceView(m))
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getMaintenance(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	m, err := s.store.GetMaintenance(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	m, ok = visibleMaintenance(visibleTo(userFrom(r)), m)
	if !ok {
		writeError(w, http.StatusNotFound, "Bulunamadı")
		return
	}
	writeJSON(w, http.StatusOK, s.maintenanceView(m))
}

// toMaintenance girdiyi doğrular; monitörlerin var olduğunu da kontrol eder.
// Hata varsa yanıtı yazar ve false döner.
func (s *Server) toMaintenance(w http.ResponseWriter, r *http.Request, in maintenanceInput) (store.Maintenance, bool) {
	m := store.Maintenance{
		Title: in.Title, Description: in.Description, Active: in.Active == nil || *in.Active,
		Strategy: in.Strategy, Timezone: in.Timezone, Start: in.Start, End: in.End,
		Weekdays: in.Weekdays, StartTime: in.StartTime, EndTime: in.EndTime,
		DateFrom: in.DateFrom, DateTo: in.DateTo, Cron: in.Cron, DurationMinutes: in.DurationMinutes,
		AllMonitors: in.AllMonitors, MonitorIDs: in.MonitorIDs, TagIDs: in.TagIDs, AllServers: in.AllServers, ServerIDs: in.ServerIDs,
	}
	if err := maintenance.Normalize(&m, s.now()); err != nil {
		var ve maintenance.ValidationError
		if errors.As(err, &ve) {
			writeError(w, http.StatusBadRequest, err.Error())
		} else {
			s.dbError(w, err)
		}
		return m, false
	}
	existing, err := s.store.MonitorsByIDs(r.Context(), m.MonitorIDs)
	if err != nil {
		s.dbError(w, err)
		return m, false
	}
	for _, id := range m.MonitorIDs {
		if _, ok := existing[id]; !ok {
			writeError(w, http.StatusBadRequest, "Seçilen monitörlerden biri bulunamadı")
			return m, false
		}
	}
	if len(m.TagIDs) > 0 {
		tags, err := s.store.ListTags(r.Context())
		if err != nil {
			s.dbError(w, err)
			return m, false
		}
		known := map[int64]bool{}
		for _, t := range tags {
			known[t.ID] = true
		}
		for _, id := range m.TagIDs {
			if !known[id] {
				writeError(w, http.StatusBadRequest, "Seçilen etiketlerden biri bulunamadı")
				return m, false
			}
		}
	}
	if len(m.ServerIDs) > 0 {
		probes, err := s.store.ProbesByIDs(r.Context(), m.ServerIDs)
		if err != nil {
			s.dbError(w, err)
			return m, false
		}
		for _, id := range m.ServerIDs {
			if p, ok := probes[id]; !ok || p.Kind != store.ProbeKindServer {
				writeError(w, http.StatusBadRequest, "Seçilen sunuculardan biri bulunamadı")
				return m, false
			}
		}
	}
	return m, true
}

// maintenanceChanged motorun ve sunucu takibinin bellekteki bakım dizinini
// yeniler ve canlı akışa haber verir (arayüz listeyi ve "bakımda" rozetlerini
// yeniden yükler). Yük, verilen bakım kayıtlarının (güncellemede eski ve yeni)
// hedeflerini taşır: kısıtlı kullanıcıya yalnız gördüğü izleyici/sunucuya
// dokunan bakım gider (eventVisible), hedef listeleri ona gönderilmeden atılır.
func (s *Server) maintenanceChanged(r *http.Request, id int64, ms ...store.Maintenance) {
	if err := s.engine.ReloadMaintenance(r.Context()); err != nil {
		s.log.Error("bakım pencereleri yenilenemedi", "hata", err)
	}
	if err := s.servers.ReloadMaintenance(r.Context()); err != nil {
		s.log.Error("sunucu bakım pencereleri yenilenemedi", "hata", err)
	}
	allMon, allSrv := false, false
	mons, srvs := []int64{}, []int64{}
	for _, m := range ms {
		allMon = allMon || m.AllMonitors
		allSrv = allSrv || m.AllServers
		mons = append(mons, m.Targets()...)
		srvs = append(srvs, m.ServerIDs...)
	}
	s.hub.Publish("maintenance", map[string]any{
		"maintenance_id": id,
		"all_monitors":   allMon, "monitor_ids": mons,
		"all_servers": allSrv, "server_ids": srvs,
	})
}

func (s *Server) respondMaintenance(w http.ResponseWriter, r *http.Request, id int64, status int) {
	m, err := s.store.GetMaintenance(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, status, s.maintenanceView(m))
}

func (s *Server) createMaintenance(w http.ResponseWriter, r *http.Request) {
	var in maintenanceInput
	if !readJSON(w, r, &in) {
		return
	}
	m, ok := s.toMaintenance(w, r, in)
	if !ok {
		return
	}
	if err := s.store.CreateMaintenance(r.Context(), &m); err != nil {
		s.dbError(w, err)
		return
	}
	s.maintenanceChanged(r, m.ID, m)
	s.audit(r, store.User{}, "maintenance.create", "maintenance", m.ID, m.Title, m.Strategy)
	s.subNotifyMaintenance(r.Context(), m)
	s.respondMaintenance(w, r, m.ID, http.StatusCreated)
}

func (s *Server) updateMaintenance(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	old, err := s.store.GetMaintenance(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	var in maintenanceInput
	if !readJSON(w, r, &in) {
		return
	}
	m, ok := s.toMaintenance(w, r, in)
	if !ok {
		return
	}
	m.ID = id
	if err := s.store.UpdateMaintenance(r.Context(), &m); err != nil {
		s.dbError(w, err)
		return
	}
	s.maintenanceChanged(r, id, old, m)
	s.audit(r, store.User{}, "maintenance.update", "maintenance", id, m.Title, m.Strategy)
	s.respondMaintenance(w, r, id, http.StatusOK)
}

func (s *Server) deleteMaintenance(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	old, err := s.store.GetMaintenance(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if err := s.store.DeleteMaintenance(r.Context(), id); err != nil {
		s.dbError(w, err)
		return
	}
	s.maintenanceChanged(r, id, old)
	s.audit(r, store.User{}, "maintenance.delete", "maintenance", id, old.Title, "")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) setMaintenanceActive(w http.ResponseWriter, r *http.Request, active bool) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	old, err := s.store.GetMaintenance(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if err := s.store.SetMaintenanceActive(r.Context(), id, active); err != nil {
		s.dbError(w, err)
		return
	}
	s.maintenanceChanged(r, id, old)
	action := "maintenance.pause"
	if active {
		action = "maintenance.resume"
	}
	s.audit(r, store.User{}, action, "maintenance", id, old.Title, "")
	s.respondMaintenance(w, r, id, http.StatusOK)
}

// endMaintenance: POST /api/maintenance/{id}/end. Süren tekrarı hemen
// bitirir; zamanlama açık kalır (sonraki tekrarlar normal işler). Elle
// pencere "devre dışı bırak" ile biter.
func (s *Server) endMaintenance(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	old, err := s.store.GetMaintenance(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if old.Strategy == store.MaintManual {
		writeError(w, http.StatusBadRequest, "Elle bakım penceresi devre dışı bırakılarak biter")
		return
	}
	if err := s.store.EndMaintenanceNow(r.Context(), id, s.now().Unix()); err != nil {
		s.dbError(w, err)
		return
	}
	s.maintenanceChanged(r, id, old)
	s.audit(r, store.User{}, "maintenance.end", "maintenance", id, old.Title, "")
	s.respondMaintenance(w, r, id, http.StatusOK)
}

func (s *Server) pauseMaintenance(w http.ResponseWriter, r *http.Request) {
	s.setMaintenanceActive(w, r, false)
}

func (s *Server) resumeMaintenance(w http.ResponseWriter, r *http.Request) {
	s.setMaintenanceActive(w, r, true)
}
