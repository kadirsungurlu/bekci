package check

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"
)

// sahteZk her bağlantıda dört harfli komutu okur, yanit(komut) yazar ve kapatır.
func sahteZk(t *testing.T, yanit func(cmd string) string) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				b := make([]byte, 4)
				if _, err := bufio.NewReader(c).Read(b); err != nil {
					return
				}
				c.Write([]byte(yanit(string(b))))
			}(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

const zkMntrLeader = "zk_version\t3.9.3-c26634f34490bb0ea7a09cc51e05ede3b4e320ee, built on 2024-10-17 23:21 UTC\n" +
	"zk_server_state\tleader\nzk_outstanding_requests\t3\nzk_synced_followers\t2\nzk_followers\t2\n"

const zkSrvrFollower = "Zookeeper version: 3.8.4-9316c2a7a97e1666d8f4593f34dd6fc36ecc436c, built on 2024-02-12 22:16 UTC\n" +
	"Latency min/avg/max: 0/0.0/0\nReceived: 5\nSent: 4\nConnections: 1\nOutstanding: 0\nZxid: 0x100000000\nMode: follower\nNode count: 5\n"

func zkRun(t *testing.T, cfg map[string]any) Result {
	t.Helper()
	raw, _ := json.Marshal(cfg)
	n, err := zookeeperChecker{}.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return zookeeperChecker{}.Check(ctx, n)
}

func TestZooKeeperNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"host":"a","port":70000}`, `{"host":"a","mode":"boss"}`, `{"host":"a","max_outstanding":-1}`, `{"host":"a","min_followers":101}`} {
		if _, err := (zookeeperChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("%s kabul edildi", bad)
		}
	}
	n, err := zookeeperChecker{}.Normalize(json.RawMessage(`{"host":" zk ","mode":"Leader"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c ZooKeeperConfig
	json.Unmarshal(n, &c)
	if c.Host != "zk" || c.Port != 2181 || c.Mode != "leader" {
		t.Fatalf("%+v", c)
	}
}

func TestZooKeeperCheck(t *testing.T) {
	mntr := sahteZk(t, func(cmd string) string {
		if cmd == "mntr" {
			return zkMntrLeader
		}
		return "?"
	})
	r := zkRun(t, map[string]any{"host": "127.0.0.1", "port": mntr})
	if !r.Up || r.Message != "ZooKeeper 3.9.3 leader: 2 takipçi, 3 bekleyen istek" {
		t.Fatalf("%+v", r)
	}
	if r = zkRun(t, map[string]any{"host": "127.0.0.1", "port": mntr, "min_followers": 3}); r.Up || !strings.Contains(r.Message, "Eşitlenmiş takipçi 2") {
		t.Fatalf("takipçi: %+v", r)
	}
	if r = zkRun(t, map[string]any{"host": "127.0.0.1", "port": mntr, "max_outstanding": 2}); r.Up || r.Message != "3 bekleyen istek, sınır 2" {
		t.Fatalf("bekleyen: %+v", r)
	}
	if r = zkRun(t, map[string]any{"host": "127.0.0.1", "port": mntr, "mode": "follower"}); r.Up || r.Message != "Rol leader, beklenen follower" {
		t.Fatalf("rol: %+v", r)
	}

	// 3.5+ varsayılanı: yalnız srvr izinli.
	srvr := sahteZk(t, func(cmd string) string {
		if cmd == "srvr" {
			return zkSrvrFollower
		}
		return cmd + " is not executed because it is not in the whitelist.\n"
	})
	if r = zkRun(t, map[string]any{"host": "127.0.0.1", "port": srvr, "mode": "follower"}); !r.Up || r.Message != "ZooKeeper 3.8.4 follower: 0 bekleyen istek" {
		t.Fatalf("srvr: %+v", r)
	}

	hicbiri := sahteZk(t, func(cmd string) string { return cmd + " is not executed because it is not in the whitelist.\n" })
	if r = zkRun(t, map[string]any{"host": "127.0.0.1", "port": hicbiri}); r.Up || !strings.Contains(r.Message, "4lw.commands.whitelist") {
		t.Fatalf("izinsiz: %+v", r)
	}
	cogunluk := sahteZk(t, func(string) string { return "This ZooKeeper instance is not currently serving requests\n" })
	if r = zkRun(t, map[string]any{"host": "127.0.0.1", "port": cogunluk}); r.Up || !strings.Contains(r.Message, "çoğunluk") {
		t.Fatalf("çoğunluk: %+v", r)
	}
	bozuk := sahteZk(t, func(string) string { return "merhaba\n" })
	if r = zkRun(t, map[string]any{"host": "127.0.0.1", "port": bozuk}); r.Up || r.Message != "Yanıt ZooKeeper protokolüne uymuyor" {
		t.Fatalf("bozuk: %+v", r)
	}
}

func TestZooKeeperVerdictLeaderSrvr(t *testing.T) {
	// srvr ile lider: takipçi bilinmiyor, min_followers istenirse açık ileti.
	r := zkVerdict(ZooKeeperConfig{MinFollowers: 1}, zkStat{state: "leader", followers: -1}, 1)
	if r.Up || !strings.Contains(r.Message, "mntr") {
		t.Fatalf("%+v", r)
	}
	r = zkVerdict(ZooKeeperConfig{Mode: "follower"}, zkStat{state: "observer", followers: -1, version: "3.9.3"}, 1)
	if !r.Up {
		t.Fatalf("observer: %+v", r)
	}
}
