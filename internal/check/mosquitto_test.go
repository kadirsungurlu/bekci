package check

import (
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"

	mqttserver "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/hooks/auth"
	"github.com/mochi-mqtt/server/v2/listeners"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestMosquittoCheck(t *testing.T) {
	old := mosqGrace
	mosqGrace = 300 * time.Millisecond
	defer func() { mosqGrace = old }()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	srv := mqttserver.New(&mqttserver.Options{InlineClient: true, SysTopicResendInterval: 3600})
	if err := srv.AddHook(new(auth.AllowHook), nil); err != nil {
		t.Fatal(err)
	}
	if err := srv.AddListener(listeners.NewTCP(listeners.Config{ID: "m1", Address: addr})); err != nil {
		t.Fatal(err)
	}
	go srv.Serve()
	defer srv.Close()
	time.Sleep(200 * time.Millisecond)
	pub := func(topic, v string) {
		if err := srv.Publish(topic, []byte(v), true, 0); err != nil {
			t.Fatal(err)
		}
	}
	pub(mosqTopicVersion, "mosquitto version 2.0.20")
	pub(mosqTopicClients, "7")
	pub(mosqTopicReceived, "12.50")
	time.Sleep(100 * time.Millisecond)

	run := func(extra string) Result {
		raw, err := mosquittoChecker{}.Normalize(json.RawMessage(`{"broker_url":"tcp://` + addr + `"` + extra + `}`))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return mosquittoChecker{}.Check(ctx, raw)
	}
	if r := run(""); !r.Up || !strings.Contains(r.Message, "2.0.20: 7 bağlı istemci") || !strings.Contains(r.Message, "12.50") {
		t.Fatalf("temiz: %+v", r)
	}
	if r := run(`,"min_clients":10`); r.Up || !strings.Contains(r.Message, "en az 10") {
		t.Fatalf("en az: %+v", r)
	}
	if r := run(`,"max_clients":5`); r.Up || !strings.Contains(r.Message, "sınır 5") {
		t.Fatalf("en çok: %+v", r)
	}
	if r := run(`,"min_clients":1,"max_clients":7`); !r.Up {
		t.Fatalf("sınır içinde: %+v", r)
	}
	if en := i18n.Message("en", "Mosquitto 2.0.20: 7 bağlı istemci, sınır 5"); !strings.Contains(en, "7 connected clients, limit 5") {
		t.Fatalf("çeviri: %q", en)
	}
}

func TestMosquittoVerdictAndNormalize(t *testing.T) {
	if up, m := mosquittoVerdict(MosquittoConfig{}, mosqStats{Clients: -1}); up || !strings.Contains(m, "$SYS") {
		t.Fatalf("sürümsüz: %v %s", up, m)
	}
	if up, _ := mosquittoVerdict(MosquittoConfig{}, mosqStats{Version: "2.0", Clients: -1}); !up {
		t.Fatal("sınırsız, sayı yok: up olmalı")
	}
	if up, m := mosquittoVerdict(MosquittoConfig{MinClients: 1}, mosqStats{Version: "2.0", Clients: -1}); up || !strings.Contains(m, "okunamadı") {
		t.Fatalf("sınırlı, sayı yok: %v %s", up, m)
	}
	for _, bad := range []string{`{"broker_url":"mqtt://x"}`, `{"broker_url":"tcp://u:p@x:1883"}`, `{"broker_url":"tcp://x","min_clients":5,"max_clients":2}`, `{"broker_url":"tcp://x","max_clients":-1}`} {
		if _, err := (mosquittoChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçersiz kabul edildi: %s", bad)
		}
	}
	if (mosquittoChecker{}).Target(json.RawMessage(`{"broker_url":"tcp://x:1883"}`)) != "tcp://x:1883" {
		t.Error("hedef")
	}
}
