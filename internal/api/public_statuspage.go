package api

// Atlassian Statuspage uyumlu salt okunur özet (ÜRÜN-60):
//
//	GET /durum/{slug}/api/v2/summary.json — sayfa, genel durum, bileşenler,
//	                                         açık olaylar, süren/yaklaşan bakım
//	GET /durum/{slug}/api/v2/status.json  — yalnız sayfa + genel durum
//
// Statuspage okuyan araçlar (durum toplayıcıları, Slack/Teams eklentileri,
// tarayıcı uzantıları) Bekci sayfasını ek ayar olmadan izleyebilsin diye.
// Alan eşlemesi:
//   - bileşen = sayfadaki izleyici (görünen adıyla); başlıklı grup = group:true
//     bileşeni, durumu üyelerinin en kötüsü. Kimlikler konumdan türer ("g1",
//     "g1-2"): izleyici kimliği dışarı verilmez.
//   - izleyici durumu: up -> operational (yavaşsa degraded_performance),
//     pending -> degraded_performance, down -> major_outage,
//     maintenance -> under_maintenance, paused -> under_maintenance (izlenmiyor).
//   - genel durum: up none, partial minor, down major; up iken süren bakım
//     varsa maintenance. Açıklamalar Statuspage'in İngilizce metinleri.
//   - olaylar: yalnız çözülmemişler (Statuspage summary gibi); elle olayın
//     önem derecesi impact olur, izleyici olayı major. Güncellemeler aynen.
//   - bakım: süren in_progress, yaklaşan scheduled.
//
// Widget ile aynı kurallar: yalnız yayınlanmış ve parolasız sayfa, rozet hız
// sınırı, yanıt sayfa önbelleğinden. Veri herkese açık olduğundan CORS açık.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.HandleFunc("GET /durum/{slug}/api/v2/summary.json", s.publicStatuspage)
		mux.HandleFunc("GET /durum/{slug}/api/v2/status.json", s.publicStatuspage)
	})
}

type spPage struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	TimeZone  string `json:"time_zone"`
	UpdatedAt string `json:"updated_at"`
}

type spStatus struct {
	Indicator   string `json:"indicator"`
	Description string `json:"description"`
}

type spComponent struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Status             string   `json:"status"`
	CreatedAt          string   `json:"created_at"`
	UpdatedAt          string   `json:"updated_at"`
	Position           int      `json:"position"`
	Description        *string  `json:"description"`
	Showcase           bool     `json:"showcase"`
	StartDate          *string  `json:"start_date"`
	GroupID            *string  `json:"group_id"`
	PageID             string   `json:"page_id"`
	Group              bool     `json:"group"`
	OnlyShowIfDegraded bool     `json:"only_show_if_degraded"`
	Components         []string `json:"components,omitempty"`
}

type spUpdate struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	Body       string `json:"body"`
	IncidentID string `json:"incident_id"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
	DisplayAt  string `json:"display_at"`
}

type spRef struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type spIncident struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Status          string     `json:"status"`
	CreatedAt       string     `json:"created_at"`
	UpdatedAt       string     `json:"updated_at"`
	MonitoringAt    *string    `json:"monitoring_at"`
	ResolvedAt      *string    `json:"resolved_at"`
	Impact          string     `json:"impact"`
	Shortlink       string     `json:"shortlink"`
	StartedAt       string     `json:"started_at"`
	PageID          string     `json:"page_id"`
	IncidentUpdates []spUpdate `json:"incident_updates"`
	Components      []spRef    `json:"components"`
	ScheduledFor    *string    `json:"scheduled_for,omitempty"`
	ScheduledUntil  *string    `json:"scheduled_until,omitempty"`
}

type spSummary struct {
	Page                  spPage        `json:"page"`
	Components            []spComponent `json:"components"`
	Incidents             []spIncident  `json:"incidents"`
	ScheduledMaintenances []spIncident  `json:"scheduled_maintenances"`
	Status                spStatus      `json:"status"`
}

func spTime(sec int64) string {
	if sec <= 0 {
		return ""
	}
	return time.Unix(sec, 0).UTC().Format("2006-01-02T15:04:05.000Z")
}

func spTimePtr(sec int64) *string {
	if sec <= 0 {
		return nil
	}
	t := spTime(sec)
	return &t
}

// spMonitorStatus izleyici durumunu Statuspage bileşen durumuna çevirir.
func spMonitorStatus(m publicMonitor) string {
	switch m.Status {
	case "up":
		if m.Slow {
			return "degraded_performance"
		}
		return "operational"
	case "pending":
		return "degraded_performance"
	case "down":
		return "major_outage"
	default: // maintenance, paused
		return "under_maintenance"
	}
}

var spRank = map[string]int{"operational": 0, "under_maintenance": 1, "degraded_performance": 2, "partial_outage": 3, "major_outage": 4}

var spIndicatorText = map[string]string{
	"none":        "All Systems Operational",
	"minor":       "Partial System Outage",
	"major":       "Major Service Outage",
	"maintenance": "Service Under Maintenance",
}

func (s *Server) publicStatuspage(w http.ResponseWriter, r *http.Request) {
	if !s.badges.rate(clientIP(r), s.now()) {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "Çok fazla istek", http.StatusTooManyRequests)
		return
	}
	e, err := s.publicEntry(r.Context(), strings.ToLower(r.PathValue("slug")))
	if err != nil {
		s.dbError(w, err)
		return
	}
	if e == nil || e.page.HasPassword {
		http.Error(w, "Durum sayfası bulunamadı", http.StatusNotFound)
		return
	}
	var v publicPageView
	if err := json.Unmarshal(e.payload, &v); err != nil {
		s.dbError(w, err)
		return
	}
	pageURL := s.feedBase(r, e.page) + "/durum/" + e.page.Slug
	updated := spTime(v.UpdatedAt)
	if updated == "" {
		updated = spTime(s.now().Unix())
	}
	out := spSummary{Page: spPage{ID: e.page.Slug, Name: v.Title, URL: pageURL, TimeZone: "Etc/UTC", UpdatedAt: updated}}

	ind := "none"
	switch v.Status {
	case "partial":
		ind = "minor"
	case "down":
		ind = "major"
	}
	if ind == "none" {
		for _, m := range v.Maintenance {
			if m.Ongoing {
				ind = "maintenance"
				break
			}
		}
	}
	out.Status = spStatus{Indicator: ind, Description: spIndicatorText[ind]}

	if strings.HasSuffix(r.URL.Path, "/status.json") {
		writeStatuspage(w, struct {
			Page   spPage   `json:"page"`
			Status spStatus `json:"status"`
		}{out.Page, out.Status})
		return
	}

	// Bileşenler; izleyici adı -> bileşen (olay/bakım bağlantısı için).
	byName := map[string]spRef{}
	pos := 0
	for gi, sec := range v.Sections {
		gid := fmt.Sprintf("g%d", gi+1)
		grouped := sec.Title != ""
		if grouped {
			pos++
			out.Components = append(out.Components, spComponent{ID: gid, Name: sec.Title, Status: "operational",
				CreatedAt: updated, UpdatedAt: updated, Position: pos, PageID: e.page.Slug, Group: true, Components: []string{}})
		}
		gidx := len(out.Components) - 1
		for mi, m := range sec.Monitors {
			pos++
			c := spComponent{ID: fmt.Sprintf("%s-%d", gid, mi+1), Name: m.Name, Status: spMonitorStatus(m),
				CreatedAt: updated, UpdatedAt: updated, Position: pos, PageID: e.page.Slug, Showcase: true}
			if grouped {
				g := gid
				c.GroupID = &g
				out.Components[gidx].Components = append(out.Components[gidx].Components, c.ID)
				if spRank[c.Status] > spRank[out.Components[gidx].Status] {
					out.Components[gidx].Status = c.Status
				}
			}
			out.Components = append(out.Components, c)
			if _, ok := byName[m.Name]; !ok {
				byName[m.Name] = spRef{ID: c.ID, Name: c.Name, Status: c.Status}
			}
		}
	}
	refs := func(names []string) []spRef {
		out := []spRef{}
		for _, n := range names {
			if c, ok := byName[n]; ok {
				out = append(out, c)
			}
		}
		return out
	}

	for _, in := range v.Incidents {
		if in.ResolvedAt != 0 {
			continue
		}
		id := fmt.Sprintf("i%d", in.ID)
		name, impact, state := in.Title, in.Severity, in.State
		names := in.Monitors
		if in.Kind != "manual" {
			names = []string{in.Monitor}
			if name == "" {
				name = in.Monitor
			}
		}
		switch impact {
		case "minor", "major", "critical":
		default:
			impact = "major"
		}
		switch state {
		case "investigating", "identified", "monitoring":
		default:
			state = "investigating"
		}
		si := spIncident{ID: id, Name: name, Status: state, CreatedAt: spTime(in.StartedAt), UpdatedAt: spTime(in.StartedAt),
			Impact: impact, Shortlink: pageURL, StartedAt: spTime(in.StartedAt), PageID: e.page.Slug,
			IncidentUpdates: []spUpdate{}, Components: refs(names)}
		// Statuspage güncellemeleri yeniden eskiye sıralar.
		for ui := len(in.Updates) - 1; ui >= 0; ui-- {
			u := in.Updates[ui]
			t := spTime(u.Time)
			si.IncidentUpdates = append(si.IncidentUpdates, spUpdate{ID: fmt.Sprintf("%s-u%d", id, ui+1), Status: u.State,
				Body: u.Body, IncidentID: id, CreatedAt: t, UpdatedAt: t, DisplayAt: t})
			if u.Time > 0 && spTime(u.Time) > si.UpdatedAt {
				si.UpdatedAt = t
			}
			if u.State == "monitoring" && si.MonitoringAt == nil {
				si.MonitoringAt = spTimePtr(u.Time)
			}
		}
		out.Incidents = append(out.Incidents, si)
	}
	if out.Incidents == nil {
		out.Incidents = []spIncident{}
	}

	out.ScheduledMaintenances = []spIncident{}
	for _, m := range v.Maintenance {
		id := fmt.Sprintf("m%d", m.ID)
		status := "scheduled"
		if m.Ongoing {
			status = "in_progress"
		}
		var comps []spRef
		if m.AllMonitors {
			comps = []spRef{}
			for _, c := range out.Components {
				if !c.Group {
					comps = append(comps, spRef{ID: c.ID, Name: c.Name, Status: c.Status})
				}
			}
		} else {
			comps = refs(m.Monitors)
		}
		t := spTime(m.StartsAt)
		upd := []spUpdate{{ID: id + "-u1", Status: status, Body: m.Description, IncidentID: id, CreatedAt: t, UpdatedAt: t, DisplayAt: t}}
		out.ScheduledMaintenances = append(out.ScheduledMaintenances, spIncident{ID: id, Name: m.Title, Status: status,
			CreatedAt: t, UpdatedAt: t, Impact: "maintenance", Shortlink: pageURL, StartedAt: t, PageID: e.page.Slug,
			IncidentUpdates: upd, Components: comps, ScheduledFor: spTimePtr(m.StartsAt), ScheduledUntil: spTimePtr(m.EndsAt)})
	}
	if out.Components == nil {
		out.Components = []spComponent{}
	}
	writeStatuspage(w, out)
}

func writeStatuspage(w http.ResponseWriter, v any) {
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "public, max-age=60")
	h.Set("Access-Control-Allow-Origin", "*")
	_ = json.NewEncoder(w).Encode(v)
}
