package api

import (
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/probe"
)

// 446: POST /api/probe/mesh/outbox yalnız ajan belirteciyle; bozuk gövde 400.
func TestProbeMeshOutbox(t *testing.T) {
	f := newFeatureEnv(t)
	a := f.newProbe("A")
	body := probe.MeshOutboxBody{Items: []probe.MeshOutboxItem{
		{SentAt: time.Now().Add(-time.Minute).Unix(), Channels: 1},
		{SentAt: time.Now().Add(time.Hour).Unix(), Channels: 1}, // gelecek: atılır
	}}
	if code, _, b := f.rawReq("POST", "/api/probe/mesh/outbox", bearer(a.Token), body); code != 204 {
		t.Fatalf("outbox: %d %s", code, b)
	}
	if code, _, _ := f.rawReq("POST", "/api/probe/mesh/outbox", nil, body); code != 401 && code != 403 {
		t.Fatalf("belirteçsiz: %d", code)
	}
	if code, _, _ := f.rawReq("POST", "/api/probe/mesh/outbox", bearer(a.Token), "bozuk"); code != 400 {
		t.Fatalf("bozuk gövde: %d", code)
	}
}
