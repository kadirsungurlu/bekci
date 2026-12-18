package check

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMongoDBNormalize(t *testing.T) {
	c, _ := Get("mongodb")
	bad := []string{
		`{}`,
		`{"uri":""}`,
		`{"uri":"http://x"}`,
		`{"uri":"mongodb://x","bilinmeyen":1}`,
	}
	for _, b := range bad {
		if _, err := c.Normalize(json.RawMessage(b)); err == nil {
			t.Errorf("%s: doğrulama hatası bekleniyordu", b)
		} else {
			var ve ValidationError
			if !errors.As(err, &ve) {
				t.Errorf("%s: ValidationError bekleniyordu, %v geldi", b, err)
			}
		}
	}
	norm, err := c.Normalize(json.RawMessage(`{"uri":"mongodb://kadir:gizli@db.local:27017"}`))
	if err != nil {
		t.Fatal(err)
	}
	target := c.Target(norm)
	if strings.Contains(target, "gizli") || strings.Contains(target, "kadir") {
		t.Errorf("kimlik bilgisi hedefe sızdı: %s", target)
	}
	if !strings.Contains(target, "db.local:27017") {
		t.Errorf("hedef host içermiyor: %s", target)
	}

	// mongodb+srv de kabul edilir.
	if _, err := c.Normalize(json.RawMessage(`{"uri":"mongodb+srv://cluster.example/"}`)); err != nil {
		t.Errorf("mongodb+srv kabul edilmeliydi: %v", err)
	}
}

func TestMongoDBConnRefused(t *testing.T) {
	c, _ := Get("mongodb")
	norm, err := c.Normalize(json.RawMessage(`{"uri":"mongodb://127.0.0.1:1"}`))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r := c.Check(ctx, norm)
	if r.Up {
		t.Errorf("bağlanamama bekleniyordu: %+v", r)
	}
}

// TestMongoDBLive gerçek bir MongoDB sunucusuna karşı çalışır.
// UPTIME_IT_MONGODB tam bir mongodb:// URI'si olarak beklenir.
func TestMongoDBLive(t *testing.T) {
	uri := os.Getenv("UPTIME_IT_MONGODB")
	if uri == "" {
		t.Skip("UPTIME_IT_MONGODB ayarlı değil, canlı test atlanıyor")
	}
	c, _ := Get("mongodb")
	norm, err := c.Normalize(json.RawMessage(`{"uri":"` + uri + `"}`))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r := c.Check(ctx, norm)
	if !r.Up || r.Message != "Ping başarılı" {
		t.Errorf("canlı MongoDB kontrolü başarısız: %+v", r)
	}
}

func TestMongoReplVerdict(t *testing.T) {
	now := time.Now()
	m := func(name string, state int, health float64, lag int) mongoReplMember {
		ss := map[int]string{1: "PRIMARY", 2: "SECONDARY", 7: "ARBITER", 8: "(not reachable/healthy)", 3: "RECOVERING"}[state]
		return mongoReplMember{Name: name, State: state, StateStr: ss, Health: health, OptimeDate: now.Add(-time.Duration(lag) * time.Second)}
	}
	set := &mongoReplStatus{Members: []mongoReplMember{m("a", 1, 1, 0), m("b", 2, 1, 5), m("c", 2, 1, 40)}}
	down1 := &mongoReplStatus{Members: []mongoReplMember{m("a", 1, 1, 0), m("b", 8, 0, 0), m("c", 2, 1, 1)}}
	noPrim := &mongoReplStatus{Members: []mongoReplMember{m("a", 2, 1, 0), m("b", 2, 1, 0)}}
	cases := []struct {
		name string
		c    MongoDBConfig
		h    mongoHello
		st   *mongoReplStatus
		ok   bool
		want string
	}{
		{"rol uyar", MongoDBConfig{Role: "primary"}, mongoHello{SetName: "rs0", IsWritablePrimary: true}, nil, true, "primary"},
		{"eski ismaster", MongoDBConfig{Role: "primary"}, mongoHello{SetName: "rs0", IsMaster: true}, nil, true, "primary"},
		{"rol farklı", MongoDBConfig{Role: "primary"}, mongoHello{SetName: "rs0", Secondary: true}, nil, false, "MongoDB rolü secondary"},
		{"set yok", MongoDBConfig{Role: "secondary"}, mongoHello{IsWritablePrimary: true}, nil, false, "replika setinde değil"},
		{"sağlıklı", MongoDBConfig{ReplsetCheck: true}, mongoHello{}, set, true, "3 üye, 0 sağlıksız"},
		{"sağlıksız", MongoDBConfig{ReplsetCheck: true}, mongoHello{}, down1, false, "Sağlıksız üye 1 (en çok 0): b (not reachable/healthy)"},
		{"sağlıksız izinli", MongoDBConfig{ReplsetCheck: true, MaxUnhealthy: 1}, mongoHello{}, down1, true, "1 sağlıksız"},
		{"birincil yok", MongoDBConfig{ReplsetCheck: true}, mongoHello{}, noPrim, false, "birincil yok"},
		{"gecikme aşar", MongoDBConfig{ReplsetCheck: true, MaxLagSec: 30}, mongoHello{}, set, false, "Replika gecikmesi 40 sn (c, sınır 30 sn)"},
		{"gecikme içinde", MongoDBConfig{ReplsetCheck: true, MaxLagSec: 60}, mongoHello{}, set, true, "gecikme 40 sn"},
		{"rol + durum", MongoDBConfig{Role: "secondary", ReplsetCheck: true}, mongoHello{SetName: "rs0", Secondary: true}, set, true, "secondary; 3 üye"},
	}
	for _, tc := range cases {
		msg, ok := mongoReplVerdict(tc.c, tc.h, tc.st)
		if ok != tc.ok || !strings.Contains(msg, tc.want) {
			t.Errorf("%s: (%q, %v), beklenen %q %v", tc.name, msg, ok, tc.want, tc.ok)
		}
	}
}

func TestMongoDBNormalizeReplset(t *testing.T) {
	c, _ := Get("mongodb")
	for _, b := range []string{`{"uri":"mongodb://x","role":"arbiter"}`, `{"uri":"mongodb://x","max_lag_sec":90000}`, `{"uri":"mongodb://x","max_unhealthy":51}`} {
		if _, err := c.Normalize(json.RawMessage(b)); err == nil {
			t.Errorf("%s: hata bekleniyordu", b)
		}
	}
	norm, err := c.Normalize(json.RawMessage(`{"uri":"mongodb://x","max_lag_sec":30}`))
	if err != nil || !strings.Contains(string(norm), `"replset_check":true`) {
		t.Errorf("max_lag_sec replset_check açmalı: %s %v", norm, err)
	}
}
