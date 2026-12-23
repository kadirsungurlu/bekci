package api

import (
	"slices"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/check"
)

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
	// Hep denenmiş sayılan türler deneysel görünmemeli.
	for _, k := range []string{"http", "apisix", "proxysql"} {
		if v, ok := got[k]; !ok || v {
			t.Errorf("%s: experimental=%v (var=%v), beklenen false", k, v, ok)
		}
	}
	// Uç, tek listeyi (check/deneysel.go) aynen yansıtmalı. Deneysel tür adı
	// elle yazılmaz: tür gerçek serviste denenince listeden çıkar.
	if len(got) != len(check.Types()) {
		t.Errorf("tür sayısı %d, beklenen %d", len(got), len(check.Types()))
	}
	for _, k := range check.Types() {
		if v, ok := got[k]; !ok || v != check.Experimental(k) {
			t.Errorf("%s: experimental=%v (var=%v), beklenen %v", k, v, ok, check.Experimental(k))
		}
	}
	if !slices.Equal(out.Experimental, check.ExperimentalTypes()) {
		t.Errorf("deneysel liste check.ExperimentalTypes ile aynı değil: %d / %d", len(out.Experimental), len(check.ExperimentalTypes()))
	}
	if len(out.Experimental) == 0 {
		t.Error("deneysel liste boş")
	}
}
