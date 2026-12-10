package api

import (
	"net/http"
	"sort"
	"time"

	"github.com/kadirsungurlu/bekci/internal/maintenance"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// GET /api/mobile/more: mobil "Daha fazla" ekranı tek istekte (MOBIL-TASARIM-2
// P6). Rol ve görünürlük panel uçlarıyla aynı: bakım ve etiketler herkese
// (kısıtlı izleyicide görebildikleri), kontrol noktaları adlarıyla (kısıtlı
// izleyicide kullandıkları), durum sayfası ve kanallar düzenleyiciye, sürüm,
// kullanıcı, işlem kaydı ve lisans yöneticiye.

const (
	mobileMoreStripSpan = 24 * time.Hour
	mobileMoreDays      = 14
	mobileMoreStripMax  = 48
)

type mobileMaintBlock struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Start   int64  `json:"start"`
	End     int64  `json:"end"` // elle başlatılan pencerede şerit sonu
	Ongoing bool   `json:"ongoing"`
}

type mobileMoreMaint struct {
	Active  int                `json:"active"`
	Planned int                `json:"planned"`
	Strip   []mobileMaintBlock `json:"strip"`
}

type mobileMoreChannel struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Active  bool   `json:"active"`
	Sends14 []int  `json:"sends14"` // gönderim denemesi (hatalı dahil), eskiden yeniye 24 saatlik dilimler
	Fails14 []int  `json:"fails14"`
}

type mobileMoreProbe struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Online   bool   `json:"online"`
	Active   bool   `json:"active"`
	Version  string `json:"version,omitempty"`  // yalnız yönetici
	Outdated bool   `json:"outdated,omitempty"` // yalnız yönetici: panelden farklı sürüm
}

type mobileMoreLicense struct {
	Active   bool   `json:"active"`
	Plan     string `json:"plan"`
	DaysLeft *int   `json:"days_left"`
	Expires  string `json:"expires"`
}

type mobileMore struct {
	Maint       mobileMoreMaint     `json:"maint"`
	Tags        int                 `json:"tags"`
	Probes      []mobileMoreProbe   `json:"probes"`
	StatusPages *int                `json:"status_pages,omitempty"` // düzenleyici
	Channels    []mobileMoreChannel `json:"channels,omitempty"`     // düzenleyici
	Users       *int                `json:"users,omitempty"`        // yönetici
	AuditLast   *int64              `json:"audit_last,omitempty"`   // yönetici
	License     *mobileMoreLicense  `json:"license,omitempty"`      // yönetici
}

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("GET /api/mobile/more", s.auth(s.mobileMore))
	})
}

func (s *Server) mobileMore(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := userFrom(r)
	now := s.now()
	out := mobileMore{Maint: mobileMoreMaint{Strip: []mobileMaintBlock{}}, Probes: []mobileMoreProbe{}}

	windows, err := s.store.ListMaintenance(ctx)
	if err != nil {
		s.dbError(w, err)
		return
	}
	vis := visibleTo(u)
	for _, m := range windows {
		m, ok := visibleMaintenance(vis, m)
		if !ok {
			continue
		}
		st, start, end := maintenance.Status(m, now)
		switch st {
		case maintenance.StatusActive:
			out.Maint.Active++
		case maintenance.StatusScheduled:
			out.Maint.Planned++
		default:
			continue
		}
		out.Maint.Strip = append(out.Maint.Strip, maintStrip(m, now, start, end)...)
	}
	sort.SliceStable(out.Maint.Strip, func(i, j int) bool { return out.Maint.Strip[i].Start < out.Maint.Strip[j].Start })
	if len(out.Maint.Strip) > mobileMoreStripMax {
		out.Maint.Strip = out.Maint.Strip[:mobileMoreStripMax]
	}

	tags, err := s.store.ListTags(ctx)
	if err != nil {
		s.dbError(w, err)
		return
	}
	out.Tags = len(tags)
	if u.Restricted() {
		// Kısıtlı kullanıcı listTags gibi yalnız görebildiği izleyicilerde
		// kullanılan etiketleri sayar; toplam etiket sayısı sızmaz.
		links, err := s.store.MonitorTags(ctx)
		if err != nil {
			s.dbError(w, err)
			return
		}
		used := map[int64]bool{}
		for mid, list := range links {
			if vis.can(mid) {
				for _, t := range list {
					used[t.ID] = true
				}
			}
		}
		out.Tags = len(used)
	}

	probes, err := s.store.ListProbesOfKind(ctx, store.ProbeKindLocation)
	if err != nil {
		s.dbError(w, err)
		return
	}
	var used map[int64]bool
	if !vis.all && u.Role != store.RoleAdmin {
		locs, err := s.store.AllMonitorLocations(ctx)
		if err != nil {
			s.dbError(w, err)
			return
		}
		used = map[int64]bool{}
		for mid, l := range locs {
			if vis.can(mid) {
				for _, pid := range l.ProbeIDs {
					used[pid] = true
				}
			}
		}
	}
	admin := u.Role == store.RoleAdmin
	for _, p := range probes {
		if used != nil && !used[p.ID] {
			continue
		}
		sum := s.probeSummaryOf(p)
		mp := mobileMoreProbe{ID: p.ID, Name: p.Name, Online: sum.Online, Active: p.Active}
		if admin {
			mp.Version = p.Version
			mp.Outdated = p.Version != "" && p.Version != s.version
		}
		out.Probes = append(out.Probes, mp)
	}

	if store.RoleRank(u.Role) >= store.RoleRank(store.RoleEditor) {
		pages, err := s.store.ListPages(ctx)
		if err != nil {
			s.dbError(w, err)
			return
		}
		n := len(pages)
		out.StatusPages = &n
		chans, err := s.store.ListNotifications(ctx)
		if err != nil {
			s.dbError(w, err)
			return
		}
		sent, failed, err := s.store.ChannelSendDays(ctx, now.Unix(), mobileMoreDays)
		if err != nil {
			s.dbError(w, err)
			return
		}
		out.Channels = make([]mobileMoreChannel, 0, len(chans))
		for _, c := range chans {
			mc := mobileMoreChannel{ID: c.ID, Name: c.Name, Type: c.Type, Active: c.Active, Sends14: sent[c.ID], Fails14: failed[c.ID]}
			if mc.Sends14 == nil {
				mc.Sends14, mc.Fails14 = make([]int, mobileMoreDays), make([]int, mobileMoreDays)
			}
			out.Channels = append(out.Channels, mc)
		}
	}

	if admin {
		n, err := s.store.CountUsers(ctx)
		if err != nil {
			s.dbError(w, err)
			return
		}
		out.Users = &n
		last, err := s.store.ListAudit(ctx, 0, 1)
		if err != nil {
			s.dbError(w, err)
			return
		}
		if len(last) > 0 {
			out.AuditLast = &last[0].Time
		}
		ls := s.licenseState()
		lic := &mobileMoreLicense{}
		lic.Active, _ = ls["etkin"].(bool)
		lic.Plan, _ = ls["tur"].(string)
		lic.DaysLeft, _ = ls["kalan_gun"].(*int)
		lic.Expires, _ = ls["bitis"].(string)
		out.License = lic
	}
	writeJSON(w, http.StatusOK, out)
}

// maintStrip pencerenin önümüzdeki 24 saatteki blokları. start/end
// maintenance.Status'un şu anki ya da sıradaki tekrarı (elle pencerede 0).
func maintStrip(m store.Maintenance, now time.Time, start, end int64) []mobileMaintBlock {
	limit := now.Add(mobileMoreStripSpan).Unix()
	if start == 0 && end == 0 {
		// elle başlatılan: süresiz, şeridin sonuna kadar
		return []mobileMaintBlock{{ID: m.ID, Title: m.Title, Start: now.Unix(), End: limit, Ongoing: true}}
	}
	sch, err := maintenance.Compile(m)
	if err != nil {
		return nil
	}
	var out []mobileMaintBlock
	for i := 0; i < mobileMoreStripMax && start < limit; i++ {
		out = append(out, mobileMaintBlock{ID: m.ID, Title: m.Title, Start: start, End: end, Ongoing: start <= now.Unix()})
		s, e, ok := sch.Occurrence(time.Unix(end, 0))
		if !ok || s.Unix() <= start {
			break
		}
		start, end = s.Unix(), e.Unix()
	}
	return out
}
