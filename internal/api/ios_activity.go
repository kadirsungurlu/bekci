package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/kadirsungurlu/bekci/apns"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// iOS Canlı Etkinlik (545, ActivityKit). Açık olay kilit ekranında ve Dynamic
// Island'da görünür. Belirteçler POST /api/mobile/push ile gelir:
//   - type "activity_start": cihazın başlatma belirteci (iOS 17.2+). Yeni olayda
//     iOS kanalı bildirimiyle birlikte etkinlik de uzaktan başlatılır.
//   - type "activity" + incident_id: bir etkinliğin güncelleme belirteci
//     (uygulama açtığında ya da uzaktan başladığında iOS verir).
// Olay onaylanınca, susturulunca ya da onayı kaldırılınca "update", kapanınca
// "end" gönderilir (apns-push-type liveactivity; röleyle push_type alanı).
// Uygulama açılışta da açık olmayan olayların etkinliklerini kendisi bitirir.

// Uygulamadaki ActivityAttributes türünün adı (Swift: IncidentActivityAttributes).
const iosActivityAttributesType = "IncidentActivityAttributes"

// iosActivityEndLinger kapanan olayın etkinliği kilit ekranında bu kadar kalır.
const iosActivityEndLinger = 15 * time.Minute

// activityState Swift ContentState ile aynı alanlar (Live Activity içeriği).
type activityState struct {
	Status  string `json:"status"`          // open | acked | snoozed | resolved
	Started int64  `json:"started"`         // unix
	Ended   int64  `json:"ended,omitempty"` // unix, resolved
	By      string `json:"by,omitempty"`    // onaylayan
	Until   int64  `json:"until,omitempty"` // susturma bitişi (unix)
}

// activityAttrs Swift IncidentActivityAttributes (değişmez alanlar).
type activityAttrs struct {
	IncidentID int64  `json:"incidentID"`
	Title      string `json:"title"`
	Kind       string `json:"kind"` // monitor | server | manual
}

func activityStateOf(inc store.Incident, now int64, forceEnd bool) activityState {
	st := activityState{Status: "open", Started: inc.StartedAt}
	switch {
	case inc.ResolvedAt != 0 || forceEnd:
		st.Status, st.Ended = "resolved", inc.ResolvedAt
		if st.Ended == 0 {
			st.Ended = now
		}
	case inc.SnoozedUntil > now:
		st.Status, st.Until = "snoozed", inc.SnoozedUntil
	case inc.AckedAt != 0:
		st.Status, st.By = "acked", inc.AckedBy
	}
	return st
}

func activityKindOf(inc store.Incident) string {
	switch {
	case inc.ServerID != 0:
		return "server"
	case inc.MonitorID != 0:
		return "monitor"
	}
	return "manual"
}

// activityPayload event: start | update | end.
func activityPayload(event string, st activityState, now time.Time, attrs *activityAttrs, alert *apns.Alert) json.RawMessage {
	aps := map[string]any{"timestamp": now.Unix(), "event": event, "content-state": st}
	switch event {
	case "end":
		aps["dismissal-date"] = now.Add(iosActivityEndLinger).Unix()
	case "start":
		aps["attributes-type"] = iosActivityAttributesType
		aps["attributes"] = attrs
		aps["alert"] = alert // başlatmada zorunlu; ses yok (asıl bildirim ses çalar)
	}
	b, _ := json.Marshal(map[string]any{"aps": aps})
	return b
}

// sendActivity gönderir; geçersiz belirteç silinir.
func (s *Server) sendActivity(ctx context.Context, tr apns.Sender, token, env string, payload json.RawMessage) error {
	n := apns.Notification{Token: token, Env: env, Payload: payload, Priority: 10, PushType: apns.PushTypeLiveActivity}
	sctx, cancel := context.WithTimeout(ctx, pushSendTimeout)
	defer cancel()
	err := tr.Send(sctx, n)
	if errors.Is(err, apns.ErrBadToken) {
		s.store.ClearMobileActivityToken(ctx, token)
	}
	return err
}

// liveActivityRefresh olayın açık etkinliklerini günceller; olay kapandıysa
// (ya da forceEnd) bitirir ve kayıtları siler. Etkinlik yoksa iş yapmaz.
func (s *Server) liveActivityRefresh(ctx context.Context, incidentID int64, forceEnd bool) {
	now := s.now()
	acts, err := s.store.IncidentActivities(ctx, incidentID, now.Unix())
	if err != nil || len(acts) == 0 {
		return
	}
	inc, err := s.store.GetIncident(ctx, incidentID)
	if err != nil {
		return
	}
	tr, _, err := s.iosTransport(ctx)
	if err != nil {
		return
	}
	st := activityStateOf(inc, now.Unix(), forceEnd)
	event := "update"
	if st.Status == "resolved" {
		event = "end"
	}
	payload := activityPayload(event, st, now, nil, nil)
	users := map[int64]bool{}
	for _, a := range acts {
		ok, seen := users[a.UserID]
		if !seen {
			u, err := s.store.UserByID(ctx, a.UserID)
			ok = err == nil && s.canSeeIncident(ctx, u, inc)
			users[a.UserID] = ok
		}
		if !ok { // görme yetkisi gitti: etkinliği kapat
			s.sendActivity(ctx, tr, a.Token, a.Env, activityPayload("end", st, now, nil, nil))
			s.store.DeleteMobileActivity(ctx, a.DeviceID, incidentID)
			continue
		}
		if err := s.sendActivity(ctx, tr, a.Token, a.Env, payload); err != nil && !errors.Is(err, apns.ErrBadToken) {
			s.log.Warn("Canlı Etkinlik güncellenemedi", "olay", incidentID, "cihaz", a.DeviceID, "hata", err)
		}
	}
	if st.Status == "resolved" {
		s.store.DeleteIncidentActivities(ctx, incidentID)
	}
}

// liveActivityAsync isteği bekletmeden günceller (onay/susturma/kapanış).
func (s *Server) liveActivityAsync(incidentID int64, forceEnd bool) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		s.liveActivityRefresh(ctx, incidentID, forceEnd)
	}()
}

// activityObserve dispatcher gözlemcisi: olay kapanışı etkinliği bitirir.
func (s *Server) activityObserve(ev notify.Event) {
	if ev.IncidentID == 0 || ev.Kind == notify.KindReminder || notify.ProblemOf(ev.Kind) == "" {
		return
	}
	s.liveActivityAsync(ev.IncidentID, true)
}

// liveActivityStart yeni olayda cihazın etkinliğini uzaktan başlatır (cihazda
// başlatma belirteci varsa ve bu olay için etkinlik yoksa). SendIOS çağırır.
func (s *Server) liveActivityStart(ctx context.Context, tr apns.Sender, d store.MobileDevice, ev notify.Event) {
	if d.ActivityToken == "" || ev.IncidentID == 0 || !notify.IsProblemStart(ev.Kind) ||
		s.store.HasMobileActivity(ctx, d.ID, ev.IncidentID) {
		return
	}
	now := s.now()
	started := ev.Time.Unix()
	if ev.Time.IsZero() {
		started = now.Unix()
	}
	kind := "monitor"
	if ev.ProbeID != 0 && ev.MonitorType == "server" {
		kind = "server"
	}
	attrs := &activityAttrs{IncidentID: ev.IncidentID, Title: ev.MonitorName, Kind: kind}
	alert := &apns.Alert{Title: ev.Title(), Body: pushBody(ev)}
	p := activityPayload("start", activityState{Status: "open", Started: started}, now, attrs, alert)
	if err := s.sendActivity(ctx, tr, d.ActivityToken, d.PushEnv, p); err != nil && !errors.Is(err, apns.ErrBadToken) {
		s.log.Warn("Canlı Etkinlik başlatılamadı", "olay", ev.IncidentID, "cihaz", d.ID, "hata", err)
	}
}

// mobileActivitySet POST /api/mobile/push type activity | activity_start.
func (s *Server) mobileActivitySet(w http.ResponseWriter, r *http.Request, d store.MobileDevice, typ, token, env string, incidentID int64) {
	if typ == "activity_start" {
		if err := s.store.SetMobileActivityStart(r.Context(), d.ID, token, env); err != nil {
			s.dbError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	if incidentID <= 0 {
		writeError(w, http.StatusBadRequest, "Canlı Etkinlik kaydı için incident_id gerekli")
		return
	}
	inc, err := s.store.GetIncident(r.Context(), incidentID)
	if err == nil && !s.canSeeIncident(r.Context(), userFrom(r), inc) {
		err = store.ErrNotFound
	}
	if err != nil {
		s.dbError(w, err)
		return
	}
	if inc.ResolvedAt != 0 {
		writeError(w, http.StatusConflict, "Olay kapanmış")
		return
	}
	if err := s.store.UpsertMobileActivity(r.Context(), d.ID, incidentID, token, env, s.now().Unix()); err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// mobileActivityClear DELETE /api/mobile/push?type=activity&incident_id=N
// (incident_id yoksa cihazın tüm etkinlikleri) ya da ?type=activity_start.
func (s *Server) mobileActivityClear(w http.ResponseWriter, r *http.Request, d store.MobileDevice, typ string) {
	var err error
	if typ == "activity_start" {
		err = s.store.SetMobileActivityStart(r.Context(), d.ID, "", "")
	} else {
		id, _ := strconv.ParseInt(r.URL.Query().Get("incident_id"), 10, 64)
		err = s.store.DeleteMobileActivity(r.Context(), d.ID, id)
	}
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
