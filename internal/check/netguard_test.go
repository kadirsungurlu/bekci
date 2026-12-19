package check

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Metadata adresine HTTP izleyici bağlantı anında engellenir.
func TestHTTPBlocksMetadata(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{"url": "http://169.254.169.254/latest/meta-data/", "timeout": 2})
	r := httpChecker{}.Check(context.Background(), raw)
	if r.Up || !strings.Contains(r.Message, "blocked") {
		t.Fatalf("want blocked down, got up=%v msg=%q", r.Up, r.Message)
	}
}

// Diğer türler de metadata adresine bağlanmadan düşer: ya ileti engeli
// söyler ya da bağlantı zaman aşımını beklemeden hemen biter.
func TestOtherTypesBlockMetadata(t *testing.T) {
	const ip = "169.254.169.254"
	cases := map[string]map[string]any{
		"tcp":            {"host": ip, "port": 80},
		"dns":            {"host": "example.com", "server": ip, "port": 53, "record_type": "A"},
		"redis":          {"host": ip, "port": 6379},
		"memcached":      {"host": ip, "port": 11211},
		"zookeeper":      {"host": ip, "port": 2181},
		"haproxy":        {"url": "http://" + ip + ":8404/stats"},
		"vault":          {"url": "http://" + ip + ":8200"},
		"consul":         {"url": "http://" + ip + ":8500"},
		"patroni":        {"url": "http://" + ip + ":8008"},
		"prom_targets":   {"url": "http://" + ip + ":9090"},
		"traefik":        {"url": "http://" + ip + ":8080"},
		"powerdns":       {"url": "http://" + ip + ":8081"},
		"etcd":           {"url": "http://" + ip + ":2379"},
		"nats":           {"url": "http://" + ip + ":8222"},
		"clickhouse":     {"url": "http://" + ip + ":8123"},
		"proxmox":        {"url": "https://" + ip + ":8006", "token_id": "a@pve!b", "token_secret": "x"},
		"s3":             {"endpoint": "http://" + ip + ":9000", "bucket": "b", "path_style": true, "max_age_h": 1},
		"mysql":          {"host": ip, "port": 3306, "username": "u"},
		"postgres":       {"host": ip, "port": 5432, "username": "u"},
		"pgbouncer":      {"host": ip, "port": 6432, "username": "u"},
		"pgpool":         {"host": ip, "port": 9999, "username": "u"},
		"mssql":          {"host": ip, "port": 1433, "username": "u"},
		"mongodb":        {"uri": "mongodb://" + ip + ":27017"},
		"grpc":           {"target": ip + ":50051"},
		"websocket":      {"url": "ws://" + ip + "/"},
		"docker":         {"endpoint": "tcp://" + ip + ":2375", "container": "x"},
		"smtp":           {"host": ip, "port": 25, "security": "none"},
		"snmp":           {"host": ip, "port": 161, "version": "v2c", "community": "public", "oid": "1.3.6.1.2.1.1.1.0"},
		"mqtt":           {"broker_url": "ws://" + ip + ":80/mqtt"},
		"ping":           {"host": ip},
		"ntp":            {"host": ip},
		"udp":            {"host": ip, "port": 53},
		"sip":            {"host": ip},
		"sip-tcp":        {"host": ip, "transport": "tcp"},
		"radius":         {"host": ip, "secret": "s"},
		"ldap":           {"host": ip},
		"gameserver":     {"host": ip},
		"gameserver-a2s": {"host": ip, "protocol": "a2s"},
		"mailrt":         {"smtp_host": ip, "imap_host": ip, "from": "a@b.co", "to": "c@d.co", "imap_user": "u", "imap_password": "p"},
		"sftp":           {"host": ip, "username": "a", "password": "p"},
		"ssh":            {"host": ip},
		"ftp":            {"host": ip},
		"rabbitmq":       {"url": "http://" + ip + ":15672", "username": "u"},
		"beanstalkd":     {"host": ip},
		"openvpn":        {"host": ip},
		"unbound":        {"host": ip},
		"couchbase":      {"url": "http://" + ip + ":8091", "username": "u"},
		"alertmanager":   {"url": "http://" + ip + ":9093"},
		"rspamd":         {"url": "http://" + ip + ":11334"},
		"nextcloud":      {"url": "http://" + ip},
		"clamav":         {"host": ip},
	}
	for name, cfg := range cases {
		t.Run(name, func(t *testing.T) {
			c, ok := Get(strings.TrimSuffix(strings.TrimSuffix(name, "-tcp"), "-a2s"))
			if !ok {
				t.Fatalf("no checker %s", name)
			}
			raw, _ := json.Marshal(cfg)
			if n, err := c.Normalize(raw); err == nil {
				raw = n
			} else {
				t.Fatalf("normalize: %v", err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			start := time.Now()
			r := c.Check(ctx, raw)
			el := time.Since(start)
			if r.Up {
				t.Fatalf("want down, got up: %q", r.Message)
			}
			if !strings.Contains(r.Message, "blocked") && el > 2*time.Second {
				t.Fatalf("not blocked (%.1fs): %q", el.Seconds(), r.Message)
			}
			t.Logf("%.2fs %q", el.Seconds(), r.Message)
		})
	}
}
