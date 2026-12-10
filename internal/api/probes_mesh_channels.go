package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/kadirsungurlu/bekci/internal/probe"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Mesh-2 yedek kanal dağıtımı (444b). Yalnız yedek bildirici (fallback_notifier)
// konum ajanına, yalnız etkin + yedek işaretli kanallar; yük ajanın düz
// belirteciyle şifrelenir (probe/meshchannels.go). Ajan, kalp atışı yanıtındaki
// channels_version değişince bu ucu çağırır; her alış işlem kaydına yazılır.

func (s *Server) meshChannelList(ctx context.Context) ([]probe.MeshChannel, error) {
	ns, err := s.store.FallbackNotifications(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]probe.MeshChannel, 0, len(ns))
	for _, n := range ns {
		// webpush ve ios panelin kendi anahtarlarıyla gönderilir; ajanda çalışmaz.
		if n.Type == "webpush" || n.Type == "ios" {
			continue
		}
		out = append(out, probe.MeshChannel{ID: n.ID, Name: n.Name, Type: n.Type, Config: n.Config, Lang: n.Lang})
	}
	return out, nil
}

// meshChannelsVersion kalp atışı yanıtı için sürüm özeti (şifreli yükle aynı).
func (s *Server) meshChannelsVersion(ctx context.Context, probeID int64) (string, error) {
	chans, err := s.meshChannelList(ctx)
	if err != nil {
		return "", err
	}
	plain, err := json.Marshal(chans)
	if err != nil {
		return "", err
	}
	return probe.MeshChannelsVersion(probeID, plain), nil
}

func (s *Server) probeMeshChannels(w http.ResponseWriter, r *http.Request) {
	p := probeFrom(r)
	if p.Kind != store.ProbeKindLocation {
		writeError(w, http.StatusNotFound, "Bulunamadı")
		return
	}
	if !p.FallbackNotifier {
		writeError(w, http.StatusForbidden, "Bu kontrol noktası yedek bildirici değil")
		return
	}
	token, _ := bearerProbeToken(r) // probeOnly doğruladı
	chans, err := s.meshChannelList(r.Context())
	if err != nil {
		s.dbError(w, err)
		return
	}
	resp, err := probe.SealMeshChannels(token, p.ID, chans)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Şifreleme hatası")
		return
	}
	_ = s.store.AddAudit(r.Context(), store.AuditEntry{Time: s.now().Unix(), Action: "probe.mesh_channels", TargetType: "probe",
		TargetID: p.ID, TargetName: p.Name, Detail: strconv.Itoa(len(chans)) + " yedek kanal", IP: clientIP(r)})
	writeJSON(w, http.StatusOK, resp)
}
