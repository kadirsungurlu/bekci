package metrics

import (
	"bufio"
	"context"
	"encoding/binary"
	"net"
	"strings"
	"testing"
)

func upsServe(t *testing.T, h func(net.Conn)) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); h(c) }()
		}
	}()
	return l.Addr().String()
}

func fakeNUT(c net.Conn) {
	r := bufio.NewReader(c)
	vars := map[string]string{
		"rack": `VAR rack ups.status "OB LB"
VAR rack battery.charge "18"
VAR rack battery.runtime "330"
VAR rack ups.load "41.5"
VAR rack device.mfr "Eaton"
VAR rack device.model "5P \"1550\""
`,
		"ofis": `VAR ofis ups.status "OL CHRG"
VAR ofis battery.charge "100"
`,
	}
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.TrimSpace(line)
		switch {
		case cmd == "LIST UPS":
			c.Write([]byte("BEGIN LIST UPS\nUPS rack \"Rack UPS\"\nUPS ofis \"Ofis\"\nUPS kapali \"x\"\nEND LIST UPS\n"))
		case cmd == "LIST VAR kapali":
			c.Write([]byte("ERR DATA-STALE\n"))
		case strings.HasPrefix(cmd, "LIST VAR "):
			n := strings.TrimPrefix(cmd, "LIST VAR ")
			c.Write([]byte("BEGIN LIST VAR " + n + "\n" + vars[n] + "END LIST VAR " + n + "\n"))
		case cmd == "LOGOUT":
			c.Write([]byte("OK Goodbye\n"))
			return
		}
	}
}

func fakeAPC(c net.Conn) {
	var hdr [2]byte
	if _, err := c.Read(hdr[:]); err != nil {
		return
	}
	buf := make([]byte, binary.BigEndian.Uint16(hdr[:]))
	c.Read(buf)
	if string(buf) != "status" {
		return
	}
	for _, l := range []string{"APC      : 001,036,0864\n", "UPSNAME  : sunucu-odasi\n", "MODEL    : Smart-UPS 1500\n",
		"STATUS   : ONBATT \n", "LOADPCT  : 23.0 Percent\n", "BCHARGE  : 87.0 Percent\n", "TIMELEFT : 45.3 Minutes\n"} {
		binary.BigEndian.PutUint16(hdr[:], uint16(len(l)))
		c.Write(hdr[:])
		c.Write([]byte(l))
	}
	c.Write([]byte{0, 0})
}

func TestQueryUPS(t *testing.T) {
	nut := upsServe(t, fakeNUT)
	apc := upsServe(t, fakeAPC)
	l, err := queryUPS(context.Background(), nut, apc)
	if err != nil {
		t.Fatal(err)
	}
	if len(l) != 3 {
		t.Fatalf("len %d: %+v", len(l), l)
	}
	// ada göre sıralı: ofis, rack, sunucu-odasi
	o, r, a := l[0], l[1], l[2]
	if o.Name != "ofis" || o.Bad() || *o.Charge != 100 || o.RuntimeMin != nil {
		t.Errorf("ofis %+v", o)
	}
	if r.Name != "rack" || !r.OnBattery || !r.LowBattery || *r.Charge != 18 || *r.RuntimeMin != 5.5 || *r.Load != 41.5 || r.Model != `Eaton 5P "1550"` || r.Source != "nut" {
		t.Errorf("rack %+v", r)
	}
	if a.Name != "sunucu-odasi" || !a.OnBattery || a.LowBattery || *a.Charge != 87 || *a.RuntimeMin != 45.3 || a.Model != "Smart-UPS 1500" || a.Source != "apcupsd" {
		t.Errorf("apc %+v", a)
	}
}

func TestQueryUPSNone(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	l.Close()
	if _, err := queryUPS(context.Background(), addr, ""); err == nil {
		t.Fatal("ulaşılamayan kaynakta hata beklenirdi")
	}
	if _, err := queryUPS(context.Background(), "", ""); err == nil {
		t.Fatal("kapalıyken hata beklenirdi")
	}
}

func TestUPSAddrs(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if n, a := upsAddrs(env(nil)); n != upsNutDefault || a != upsAPCDefault {
		t.Error(n, a)
	}
	if n, a := upsAddrs(env(map[string]string{"UPS": "0"})); n != "" || a != "" {
		t.Error(n, a)
	}
	if n, a := upsAddrs(env(map[string]string{"UPS_APC_ADDR": "-", "UPS_NUT_ADDR": "10.0.0.5:3493"})); n != "10.0.0.5:3493" || a != "" {
		t.Error(n, a)
	}
}
