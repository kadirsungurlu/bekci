package check

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestProxySQLNormalize(t *testing.T) {
	ch := proxysqlChecker{}
	out, err := ch.Normalize(json.RawMessage(`{"host":" px ","username":"stats","hostgroups":" 10 , ,20,10 "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c ProxySQLConfig
	json.Unmarshal(out, &c)
	if c.Host != "px" || c.Port != 6032 || c.Hostgroups != "10,20" {
		t.Fatalf("normalize: %+v", c)
	}
	for _, bad := range []string{
		`{"username":"u"}`,
		`{"host":"h"}`,
		`{"host":"h","username":"u","port":70000}`,
		`{"host":"h","username":"u","hostgroups":"a"}`,
		`{"host":"h","username":"u","hostgroups":"-1"}`,
		`{"host":"h","username":"u","max_unhealthy":-1}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("hata bekleniyordu: %s", bad)
		}
	}
}

func TestProxySQLVerdict(t *testing.T) {
	bs := []proxysqlBackend{
		{10, "db1", 3306, "ONLINE"},
		{10, "db2", 3306, "SHUNNED"},
		{20, "db3", 3306, "ONLINE"},
		{30, "db4", 3306, "OFFLINE_SOFT"},
	}
	cases := []struct {
		cfg  ProxySQLConfig
		ok   bool
		want string
	}{
		{ProxySQLConfig{Hostgroups: "10,20"}, false, "sağlıksız arka uç sayısı 1"},
		{ProxySQLConfig{Hostgroups: "10,20", MaxUnhealthy: 1}, true, "2/3 arka uç ONLINE, 2 hostgroup"},
		{ProxySQLConfig{Hostgroups: "20"}, true, "1/1"},
		{ProxySQLConfig{Hostgroups: "30"}, false, "ONLINE arka uç yok: 30"},
		{ProxySQLConfig{Hostgroups: "99"}, false, "hostgroup bulunamadı: 99"},
		{ProxySQLConfig{MaxUnhealthy: 5}, false, "ONLINE arka uç yok: 30"},
		{ProxySQLConfig{Hostgroups: "10", CountOfflineSoft: true}, false, "hg10 db2:3306 SHUNNED"},
	}
	for i, tc := range cases {
		msg, ok := proxysqlVerdict(tc.cfg, bs)
		if ok != tc.ok || !strings.Contains(msg, tc.want) {
			t.Errorf("%d: ok=%v msg=%q", i, ok, msg)
		}
	}
	if msg, ok := proxysqlVerdict(ProxySQLConfig{}, nil); ok || !strings.Contains(msg, "tanımlı arka uç yok") {
		t.Errorf("boş: %q", msg)
	}
}

// BEKCI_TEST_PROXYSQL=host:port gerçek ProxySQL yönetim arayüzüne karşı (admin-stats_credentials içinde bekci:gizli1).
func TestProxySQLLive(t *testing.T) {
	addr := os.Getenv("BEKCI_TEST_PROXYSQL")
	if addr == "" {
		t.Skip("BEKCI_TEST_PROXYSQL yok")
	}
	h, p, _ := strings.Cut(addr, ":")
	raw, err := proxysqlChecker{}.Normalize(json.RawMessage(`{"host":"` + h + `","port":` + p + `,"username":"bekci","password":"gizli1","hostgroups":"` + os.Getenv("BEKCI_TEST_PROXYSQL_HG") + `"}`))
	if err != nil {
		t.Fatal(err)
	}
	r := proxysqlChecker{}.Check(context.Background(), raw)
	t.Logf("up=%v msg=%s", r.Up, r.Message)
	bad, _ := proxysqlChecker{}.Normalize(json.RawMessage(`{"host":"` + h + `","port":` + p + `,"username":"stats","password":"yanlis"}`))
	r = proxysqlChecker{}.Check(context.Background(), bad)
	t.Logf("yanlış parola up=%v msg=%s", r.Up, r.Message)
}
