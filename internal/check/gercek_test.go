package check

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// TestGercekServis gerçek servise karşı elle deneme (SAĞLAM-4, docs/TUR-DENEME.md).
// BEKCI_TEST_GERCEK dosya yolu: [{"ad":"..","tur":"rabbitmq","ayar":{..},"up":true}, ..].
// "bekle_ms" satırdan önce bekletir (iki denetim arası farka bakan türler için).
// Beklenen up değeri tutmayan satır testi düşürür; iletiler yazdırılır.
func TestGercekServis(t *testing.T) {
	p := os.Getenv("BEKCI_TEST_GERCEK")
	if p == "" {
		t.Skip("BEKCI_TEST_GERCEK yok")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var list []struct {
		Ad   string          `json:"ad"`
		Tur  string          `json:"tur"`
		Ayar json.RawMessage `json:"ayar"`
		Up   bool            `json:"up"`
		Ms   int             `json:"bekle_ms"`
	}
	if err := json.Unmarshal(b, &list); err != nil {
		t.Fatal(err)
	}
	for _, d := range list {
		time.Sleep(time.Duration(d.Ms) * time.Millisecond)
		c, ok := Get(d.Tur)
		if !ok {
			t.Errorf("%s: tür yok: %s", d.Ad, d.Tur)
			continue
		}
		raw, err := c.Normalize(d.Ayar)
		if err != nil {
			t.Errorf("%s: ayar: %v", d.Ad, err)
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		r := c.Check(ctx, raw)
		cancel()
		t.Logf("%s %s: up=%v ping=%d %s", d.Tur, d.Ad, r.Up, r.PingMs, r.Message)
		if r.Up != d.Up {
			t.Errorf("%s %s: up=%v, beklenen %v", d.Tur, d.Ad, r.Up, d.Up)
		}
	}
}

// Gerçek servislerde görülen yanıtlar (SAĞLAM-4a).
func TestGercekYanitIletileri(t *testing.T) {
	// RabbitMQ 4.4.2: etiketsiz kullanıcı ile yanlış parola ikisi de 401.
	reason := "Not management user"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": "not_authorised", "reason": reason})
	}))
	defer srv.Close()
	raw, _ := json.Marshal(RabbitMQConfig{URL: srv.URL, Username: "a", Password: "b", VHost: "/"})
	if r := (rabbitmqChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "monitoring etiketi") {
		t.Errorf("etiketsiz kullanıcı: %+v", r)
	}
	reason = "Not_Authorized"
	if r := (rabbitmqChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "Kimlik doğrulama başarısız") {
		t.Errorf("yanlış parola: %+v", r)
	}

	// Kafka: SASL kapısına düz bağlantıda broker yanıtsız kapatır.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Read(make([]byte, 64<<10)) // artık veri kalırsa EOF yerine RST gider
			c.Close()
		}
	}()
	for _, tls := range []bool{false, true} {
		raw, _ := json.Marshal(KafkaConfig{Brokers: ln.Addr().String(), TLS: tls})
		if r := (kafkaChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "TLS ve SASL") {
			t.Errorf("kafka tls=%v: %+v", tls, r)
		}
	}

	for in, want := range map[string]string{
		`auth error: unable to authenticate using mechanism "SCRAM-SHA-256": (AuthenticationFailed) Authentication failed.`: "Kimlik doğrulama başarısız (kullanıcı adı ya da parola)",
		`server selection error: { Type: Unknown, Last error: dial tcp: connect: connection refused }`:                      "Bağlantı reddedildi",
	} {
		if got := mongoConnErr(context.Background(), errors.New(in)); got != want {
			t.Errorf("mongoConnErr(%q) = %q", in, got)
		}
	}
	rs := `server selection error: { Type: RSSecondary }, { Type: Unknown, Last error: connect: connection refused }`
	if got := mongoConnErr(context.Background(), errors.New(rs)); got == "Bağlantı reddedildi" {
		t.Errorf("birincilsiz küme reddedilen bağlantı sayıldı")
	}
}
