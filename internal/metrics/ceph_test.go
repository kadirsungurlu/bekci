package metrics

import "testing"

func TestParseCeph(t *testing.T) {
	yeni := `{"fsid":"x","health":{"status":"HEALTH_WARN","checks":{
	 "PG_DEGRADED":{"severity":"HEALTH_WARN","summary":{"message":"Degraded data redundancy"}},
	 "OSD_DOWN":{"severity":"HEALTH_WARN","summary":{"message":"1 osds down"}},
	 "MON_DISK_CRIT":{"severity":"HEALTH_ERR","summary":{"message":"mon disk crit"}}}},
	 "osdmap":{"epoch":5,"num_osds":3,"num_up_osds":2,"num_in_osds":3}}`
	c, ok := parseCeph([]byte(yeni))
	if !ok || c.Health != "HEALTH_WARN" || c.OSDs != 3 || c.OSDUp != 2 || c.OSDIn != 3 || c.OSDDown() != 1 || c.Level() != 1 {
		t.Fatalf("yeni: %+v %v", c, ok)
	}
	if len(c.Checks) != 3 || c.Checks[0] != "MON_DISK_CRIT" || c.Checks[1] != "OSD_DOWN" || c.Summary != "mon disk crit" {
		t.Fatalf("checks: %+v", c)
	}
	eski := `{"health":{"overall_status":"HEALTH_ERR"},"osdmap":{"osdmap":{"num_osds":12,"num_up_osds":12,"num_in_osds":11}}}`
	c, ok = parseCeph([]byte(eski))
	if !ok || c.Level() != 2 || c.OSDs != 12 || c.OSDDown() != 0 || c.OSDIn != 11 || c.Checks != nil {
		t.Fatalf("eski: %+v %v", c, ok)
	}
	c, ok = parseCeph([]byte(`{"health":{"status":"HEALTH_OK","checks":{}},"osdmap":{"num_osds":0}}`))
	if !ok || c.Level() != 0 || c.OSDDown() != 0 {
		t.Fatalf("ok: %+v", c)
	}
	for _, bad := range []string{"", "bozuk", `{"health":{}}`, `{"health":{"status":"ok"}}`} {
		if _, ok := parseCeph([]byte(bad)); ok {
			t.Errorf("%q kabul edilmemeli", bad)
		}
	}
	s := Sample{Stats: &Stats{Ceph: &Ceph{Health: "HEALTH_OK", OSDs: 2, OSDUp: 5, Checks: []string{" ", "A"}}}}
	s.Sanitize()
	if s.Stats.Ceph == nil || s.Stats.Ceph.OSDUp != 2 || len(s.Stats.Ceph.Checks) != 1 {
		t.Fatalf("sanitize: %+v", s.Stats.Ceph)
	}
}
