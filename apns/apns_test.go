package apns

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testKey(t *testing.T) (*ecdsa.PrivateKey, string) {
	t.Helper()
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(k)
	p := filepath.Join(t.TempDir(), "AuthKey.p8")
	os.WriteFile(p, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600)
	return k, p
}

func TestClientSend(t *testing.T) {
	key, file := testKey(t)
	var got struct {
		path, auth, topic, typ, prio, collapse string
		body                                   string
		proto                                  int
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got.path, got.auth, got.topic = r.URL.Path, r.Header.Get("authorization"), r.Header.Get("apns-topic")
		got.typ, got.prio, got.collapse = r.Header.Get("apns-push-type"), r.Header.Get("apns-priority"), r.Header.Get("apns-collapse-id")
		got.body, got.proto = string(b), r.ProtoMajor
		if strings.HasSuffix(r.URL.Path, "/dead") {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"reason":"BadDeviceToken"}`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/busy") {
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte(`{"reason":"TooManyRequests"}`))
			return
		}
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()

	c, err := New(Config{KeyFile: file, KeyID: "ABC123DEFG", TeamID: "TEAM123456"})
	if err != nil {
		t.Fatal(err)
	}
	c.HTTP = srv.Client()
	c.Host = func(string) string { return srv.URL }

	err = c.Send(context.Background(), Notification{Token: "aabb", Env: "sandbox", Payload: json.RawMessage(`{"aps":{}}`), CollapseID: "inc-7"})
	if err != nil {
		t.Fatal(err)
	}
	if got.proto != 2 {
		t.Fatalf("HTTP/2 beklenirdi, %d", got.proto)
	}
	if got.path != "/3/device/aabb" || got.topic != DefaultTopic || got.typ != "alert" || got.prio != "10" || got.collapse != "inc-7" {
		t.Fatalf("başlıklar: %+v", got)
	}
	if !strings.HasPrefix(got.auth, "bearer ") || !VerifyJWT(&key.PublicKey, strings.TrimPrefix(got.auth, "bearer ")) {
		t.Fatalf("JWT doğrulanamadı: %q", got.auth)
	}
	first := got.auth
	c.Send(context.Background(), Notification{Token: "aabb", Payload: json.RawMessage(`{}`)})
	if got.auth != first {
		t.Fatal("JWT önbellekten gelmeliydi")
	}
	c.Now = func() time.Time { return time.Now().Add(time.Hour) }
	c.Send(context.Background(), Notification{Token: "aabb", Payload: json.RawMessage(`{}`)})
	if got.auth == first {
		t.Fatal("JWT 40 dk sonra yenilenmeliydi")
	}

	err = c.Send(context.Background(), Notification{Token: "dead", Payload: json.RawMessage(`{}`)})
	if !errors.Is(err, ErrBadToken) {
		t.Fatalf("ErrBadToken beklenirdi: %v", err)
	}
	err = c.Send(context.Background(), Notification{Token: "busy", Payload: json.RawMessage(`{}`)})
	if err == nil || errors.Is(err, ErrBadToken) {
		t.Fatalf("geçici hata beklenirdi: %v", err)
	}
}

func TestNewRejectsBadConfig(t *testing.T) {
	_, file := testKey(t)
	if _, err := New(Config{KeyFile: file, KeyID: "x", TeamID: "TEAM123456"}); err == nil {
		t.Fatal("geçersiz key id kabul edildi")
	}
	if _, err := New(Config{KeyFile: "/yok", KeyID: "ABC123DEFG", TeamID: "TEAM123456"}); err == nil {
		t.Fatal("olmayan dosya kabul edildi")
	}
}

func TestRelaySend(t *testing.T) {
	var in RelayRequest
	var auth, panel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != RelayPath {
			http.NotFound(w, r)
			return
		}
		auth, panel = r.Header.Get("Authorization"), r.Header.Get("X-Bekci-Panel")
		json.NewDecoder(r.Body).Decode(&in)
		if in.Token == "dead" {
			w.WriteHeader(http.StatusGone)
			w.Write([]byte(`{"reason":"Unregistered"}`))
			return
		}
		w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	key := NewRelayKey()
	if len(key) < RelayKeyMinLen || key == NewRelayKey() {
		t.Fatalf("röle anahtarı: %q", key)
	}
	id := RelayID(key)
	if len(id) != 36 || id != RelayID(key) || id == RelayID(key+"x") {
		t.Fatalf("röle kimliği: %q", id)
	}
	if err := NewRelay(srv.URL, "kisa").Send(context.Background(), Notification{Token: "aa", Payload: json.RawMessage(`{"aps":{}}`)}); err == nil {
		t.Fatal("kısa anahtarla istek gitti")
	}
	r := NewRelay(srv.URL+"/", key)
	exp := time.Unix(2000000000, 0)
	if err := r.Send(context.Background(), Notification{Token: "aa", Env: "production", Payload: json.RawMessage(`{"aps":{}}`), Expiration: exp, CollapseID: "inc-1"}); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer "+key || panel != id || in.PanelID != id || in.Expiration != exp.Unix() || in.CollapseID != "inc-1" || string(in.Payload) != `{"aps":{}}` {
		t.Fatalf("röle isteği: %+v %q %q", in, auth, panel)
	}
	if err := r.Send(context.Background(), Notification{Token: "dead", Payload: json.RawMessage(`{}`)}); !errors.Is(err, ErrBadToken) {
		t.Fatalf("ErrBadToken beklenirdi: %v", err)
	}
}

func TestTopicFor(t *testing.T) {
	if got := TopicFor("app.kadir.bekci", PushTypeLiveActivity); got != "app.kadir.bekci.push-type.liveactivity" {
		t.Fatal(got)
	}
	if got := TopicFor("app.kadir.bekci.push-type.liveactivity", PushTypeLiveActivity); got != "app.kadir.bekci.push-type.liveactivity" {
		t.Fatal(got)
	}
	if got := TopicFor("app.kadir.bekci", ""); got != "app.kadir.bekci" {
		t.Fatal(got)
	}
}
