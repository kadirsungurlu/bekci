package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/probe"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// 444b: yalnız yedek bildirici ajana, yalnız etkin yedek kanallar, şifreli;
// yanlış belirteçle çözülmez; kanal değişince kalp atışındaki sürüm değişir.
func TestProbeMeshChannels(t *testing.T) {
	f := newFeatureEnv(t)
	ctx := context.Background()
	a, b := f.newProbe("A"), f.newProbe("B")
	secret := `{"url":"https://hook.example/gizli-anahtar-123"}`
	fb := store.Notification{Name: "Yedek", Type: "webhook", Config: json.RawMessage(secret), Active: true, Fallback: true}
	plain := store.Notification{Name: "Düz", Type: "webhook", Config: json.RawMessage(`{"url":"https://x.example"}`), Active: true}
	off := store.Notification{Name: "Kapalı", Type: "webhook", Config: json.RawMessage(`{"url":"https://y.example"}`), Fallback: true}
	for _, n := range []*store.Notification{&fb, &plain, &off} {
		if err := f.st.CreateNotification(ctx, n, false); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.st.SetProbeMesh(ctx, b.Probe.ID, store.ProbeMesh{FallbackNotifier: false}); err != nil {
		t.Fatal(err)
	}

	hb := f.heartbeat(a.Token, probe.MeshHeartbeat{})
	if hb.ChannelsVersion == "" {
		t.Fatal("yedek bildiriciye channels_version gelmeli")
	}
	if v := f.heartbeat(b.Token, probe.MeshHeartbeat{}).ChannelsVersion; v != "" {
		t.Fatalf("yedek bildirici olmayana sürüm gitmemeli: %q", v)
	}

	code, _, body := f.rawReq("GET", "/api/probe/mesh/channels", bearer(a.Token), nil)
	if code != 200 {
		t.Fatalf("kanallar: %d %s", code, body)
	}
	if strings.Contains(string(body), "gizli-anahtar") || strings.Contains(string(body), "Yedek") {
		t.Fatal("yanıtta düz metin yapılandırma var")
	}
	var resp probe.MeshChannelsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Version != hb.ChannelsVersion {
		t.Fatalf("sürüm kalp atışıyla aynı olmalı: %q != %q", resp.Version, hb.ChannelsVersion)
	}
	chans, err := probe.OpenMeshChannels(a.Token, a.Probe.ID, resp)
	if err != nil {
		t.Fatal(err)
	}
	if len(chans) != 1 || chans[0].ID != fb.ID || chans[0].Type != "webhook" || string(chans[0].Config) != secret {
		t.Fatalf("yalnız etkin yedek kanal bekleniyordu: %+v", chans)
	}
	// Yanlış belirteç, başka ajanın kimliği, değiştirilmiş sürüm: çözülemez.
	if _, err := probe.OpenMeshChannels(b.Token, a.Probe.ID, resp); err == nil {
		t.Fatal("yanlış belirteçle çözüldü")
	}
	if _, err := probe.OpenMeshChannels(a.Token, b.Probe.ID, resp); err == nil {
		t.Fatal("başka kimlikle çözüldü")
	}
	bad := resp
	bad.Version = "0000"
	if _, err := probe.OpenMeshChannels(a.Token, a.Probe.ID, bad); err == nil {
		t.Fatal("sürüm değiştirilince çözüldü")
	}

	// Yedek bildirici olmayan ajan, sunucu ajanı, belirteçsiz istek.
	if code, _, _ := f.rawReq("GET", "/api/probe/mesh/channels", bearer(b.Token), nil); code != 403 {
		t.Fatalf("yedek bildirici olmayan: %d", code)
	}
	if code, _, _ := f.rawReq("GET", "/api/probe/mesh/channels", nil, nil); code != 401 {
		t.Fatalf("belirteçsiz: %d", code)
	}

	// İşlem kaydı.
	logs, err := f.st.ListAudit(ctx, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, l := range logs {
		if l.Action == "probe.mesh_channels" && l.TargetID == a.Probe.ID && l.Detail == "1 yedek kanal" {
			found = true
		}
	}
	if !found {
		t.Fatal("işlem kaydı yok")
	}

	// Kanal değişince sürüm değişir.
	fb.Config = json.RawMessage(`{"url":"https://hook.example/yeni"}`)
	if err := f.st.UpdateNotification(ctx, &fb, false); err != nil {
		t.Fatal(err)
	}
	if v := f.heartbeat(a.Token, probe.MeshHeartbeat{}).ChannelsVersion; v == hb.ChannelsVersion || v == "" {
		t.Fatalf("kanal değişince sürüm değişmeli: %q", v)
	}
}
