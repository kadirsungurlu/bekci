package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Mobil izleyici düzenleme (MOBIL-TASARIM-2 P11): uygulama formu yalnız temel
// alanları (ad, hedef, aralık, ...) gösterir. PUT /api/monitors/{id} gövdeyi
// tam kayıt sayar; gönderilmeyen alan sıfırlanırdı (başlıklar, gövde, TLS,
// SQL sorgusu, yavaş yanıt eşiği...). Mobil belirteçte eksik üst düzey alanlar
// ve aynı türde config anahtarları mevcut kayıttan tamamlanır. Gizli değerler
// ayrıca mergeMonitorSecrets ile korunur.

// mobileMonitorBase mevcut kaydın monitorInput biçimi (notification_ids ve
// server_id hariç: ikisi de gönderilmezse zaten değişmez).
func mobileMonitorBase(m store.Monitor) map[string]any {
	cfg := m.Config
	if len(cfg) == 0 {
		cfg = json.RawMessage("{}")
	}
	return map[string]any{
		"name": m.Name, "type": m.Type, "description": m.Description, "interval": m.Interval,
		"retry_interval": m.RetryInterval, "max_retries": m.MaxRetries, "timeout": m.Timeout,
		"resend_every": m.ResendEvery, "upside_down": m.UpsideDown, "config": cfg,
		"slow_ms": m.SlowMs, "slow_checks": m.SlowChecks, "slow_factor": m.SlowFactor, "slow_min_ms": m.SlowMinMs, "domain_expiry": m.DomainExpiry,
	}
}

// mergeMobileMonitor gövdeyi mevcut kayıtla birleştirir.
func mergeMobileMonitor(old store.Monitor, body []byte) ([]byte, error) {
	var in map[string]json.RawMessage
	if err := json.Unmarshal(body, &in); err != nil {
		return nil, err
	}
	if in == nil {
		in = map[string]json.RawMessage{}
	}
	typ := old.Type
	if raw, ok := in["type"]; ok {
		if err := json.Unmarshal(raw, &typ); err != nil {
			return nil, err
		}
	}
	for k, v := range mobileMonitorBase(old) {
		if _, ok := in[k]; ok {
			continue
		}
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		in[k] = b
	}
	// config: tür aynıysa eksik anahtarlar eski config'ten (sığ birleştirme).
	if raw, ok := in["config"]; ok && typ == old.Type && len(old.Config) > 0 {
		var nc, oc map[string]json.RawMessage
		if json.Unmarshal(raw, &nc) == nil && nc != nil && json.Unmarshal(old.Config, &oc) == nil {
			for k, v := range oc {
				if _, ok := nc[k]; !ok {
					nc[k] = v
				}
			}
			b, err := json.Marshal(nc)
			if err != nil {
				return nil, err
			}
			in["config"] = b
		}
	}
	return json.Marshal(in)
}

func (s *Server) readMobileMonitorInput(w http.ResponseWriter, r *http.Request, old store.Monitor, in *monitorInput) bool {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err == nil {
		body, err = mergeMobileMonitor(old, body)
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "Geçersiz istek gövdesi: "+err.Error())
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	return readJSON(w, r, in)
}
