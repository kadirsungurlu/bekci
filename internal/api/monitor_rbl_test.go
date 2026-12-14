package api

import (
	"encoding/json"
	"testing"
)

// RBL izleyicisinde aralık en az 1 saat; boş aralık 1 saate tamamlanır.
func TestRBLMonitorInterval(t *testing.T) {
	cfg := json.RawMessage(`{"host":"192.0.2.1"}`)
	in := monitorInput{Name: "r", Type: "rbl", Config: cfg}
	m, err := in.toMonitor(true)
	if err != nil || m.Interval != 3600 {
		t.Fatalf("varsayılan: %v %d", err, m.Interval)
	}
	in = monitorInput{Name: "r", Type: "rbl", Config: cfg, Interval: 600}
	if _, err := in.toMonitor(true); err == nil {
		t.Fatal("600 sn reddedilmeli")
	}
}
