package api

import "testing"

func TestMonitorTypesExperimental(t *testing.T) {
	e := newEnv(t)
	e.mustDo("GET", "/api/monitor-types", nil, nil, 401)
	e.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	var out struct {
		Types []struct {
			Type         string `json:"type"`
			Experimental bool   `json:"experimental"`
		} `json:"types"`
		Experimental []string `json:"experimental"`
	}
	e.mustDo("GET", "/api/monitor-types", nil, &out, 200)
	got := map[string]bool{}
	for _, tp := range out.Types {
		got[tp.Type] = tp.Experimental
	}
	for k, want := range map[string]bool{"http": false, "apisix": false, "proxysql": false, "aws_kms": true, "rabbitmq": true} {
		if v, ok := got[k]; !ok || v != want {
			t.Errorf("%s: experimental=%v (var=%v), beklenen %v", k, v, ok, want)
		}
	}
	if len(out.Experimental) < 200 {
		t.Errorf("deneysel liste kısa: %d", len(out.Experimental))
	}
}
