package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// SAĞLAM-SERTYANLIS2: süren sunucu olayının nedeni son değeri gösterir,
// zaman çizelgesinin açılış kaydı açılıştaki değeri korur.
func TestServerIncidentLiveCause(t *testing.T) {
	// Canlı olay 76: açılışta 14 gün, son değer -38 (süresi doldu).
	cert := json.RawMessage(`{"metric":"cert","mount":"Plesk","threshold":14,"minutes":0,"value":14,"peak":14,"last":-38,"level":"critical"}`)
	cpu := json.RawMessage(`{"metric":"cpu","threshold":90,"minutes":10,"value":93,"peak":99,"last":97}`)
	old := json.RawMessage(`{"metric":"cpu","threshold":90,"minutes":10,"value":93,"peak":93}`) // last yok
	auth := json.RawMessage(`{"metric":"auth_failed","threshold":10,"minutes":5,"value":12,"peak":40,"last":40}`)
	cases := []struct {
		name        string
		data        json.RawMessage
		resolved    int64
		cause, open string
		causeNot    string
	}{
		{"cert açık", cert, 0, "süresi doldu", "14 gün kaldı", "14 gün"},
		{"cpu açık", cpu, 0, "97", "93", "93"},
		{"cpu kapalı", cpu, 100, "93", "93", "97"},
		{"eski kayıt", old, 0, "93", "93", ""},
		{"auth_failed açılış sayısı", auth, 0, "12", "12", "40"},
	}
	for _, c := range cases {
		inc := store.Incident{ID: 1, Kind: store.IncidentServerAlert, Data: c.data, ResolvedAt: c.resolved,
			Cause: "Plesk sertifikasının bitmesine 14 gün kaldı"}
		got := incidentCause(i18n.TR, inc)
		if !strings.Contains(got, c.cause) || (c.causeNot != "" && strings.Contains(got, c.causeNot)) {
			t.Errorf("%s: neden %q (%q olmalı, %q olmamalı)", c.name, got, c.cause, c.causeNot)
		}
		if o := openingCause(i18n.TR, inc); !strings.Contains(o, c.open) {
			t.Errorf("%s: açılış %q (%q olmalı)", c.name, o, c.open)
		}
	}
	// İngilizce de güncel değerden üretilir.
	en := incidentCause(i18n.EN, store.Incident{Kind: store.IncidentServerAlert, Data: cert})
	if strings.Contains(en, "14") {
		t.Errorf("en neden açılış değerini taşıyor: %q", en)
	}
}
