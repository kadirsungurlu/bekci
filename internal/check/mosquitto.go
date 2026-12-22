package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Mosquitto izleyicisi: broker'a bağlanıp $SYS/broker/version,
// $SYS/broker/clients/connected (eski sürümlerde clients/active) ve
// $SYS/broker/load/messages/received/1min konularına abone olur. Mosquitto
// $SYS iletilerini kalıcı (retained) yayınlar, abonelikten hemen sonra gelir.
// Sürüm gelmezse ($SYS kapalı, sys_interval 0 ya da ACL izin vermiyor) down.
// Bağlı istemci min_clients altına iner ya da max_clients üstüne çıkarsa
// (0 = kapalı) down. Yalnız okuma: yayın yapılmaz.

type MosquittoConfig struct {
	BrokerURL  string `json:"broker_url"` // tcp://, ssl://, tls://, ws://, wss://
	Username   string `json:"username"`
	Password   string `json:"password"`
	MinClients int    `json:"min_clients"`
	MaxClients int    `json:"max_clients"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

const (
	mosqTopicVersion  = "$SYS/broker/version"
	mosqTopicClients  = "$SYS/broker/clients/connected"
	mosqTopicActive   = "$SYS/broker/clients/active"
	mosqTopicReceived = "$SYS/broker/load/messages/received/1min"
)

// mosqGrace kalıcı iletilerin abonelikten sonra beklenme süresi.
var mosqGrace = 3 * time.Second

type mosquittoChecker struct{}

func init() { Register("mosquitto", mosquittoChecker{}) }

func (mosquittoChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c MosquittoConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.BrokerURL = strings.TrimSpace(c.BrokerURL)
	u, err := url.Parse(c.BrokerURL)
	if err != nil || !mqttSchemes[u.Scheme] || u.Host == "" || u.User != nil {
		return nil, invalid("Geçerli bir broker adresi girin (tcp://, ssl://, ws:// veya wss://)")
	}
	if c.MinClients < 0 || c.MinClients > 1000000 || c.MaxClients < 0 || c.MaxClients > 1000000 {
		return nil, invalid("Mosquitto istemci sınırları 0-1000000 olmalı")
	}
	if c.MaxClients > 0 && c.MinClients > c.MaxClients {
		return nil, invalid("Mosquitto en az istemci sayısı en çok sayıdan büyük olamaz")
	}
	return encode(c), nil
}

func (mosquittoChecker) Target(raw json.RawMessage) string {
	var c MosquittoConfig
	json.Unmarshal(raw, &c)
	return c.BrokerURL
}

// mosqStats $SYS konularından okunan değerler.
type mosqStats struct {
	Version  string
	Clients  int // -1: gelmedi
	Received string
}

// mosquittoVerdict değerleri sınırlarla karşılaştırır (saf).
func mosquittoVerdict(c MosquittoConfig, s mosqStats) (bool, string) {
	if s.Version == "" {
		return false, "Mosquitto $SYS bilgisi gelmedi: $SYS kapalı (sys_interval 0), kullanıcının $SYS/# okuma izni yok ya da broker Mosquitto değil"
	}
	ver := truncate(strings.TrimSpace(strings.TrimPrefix(s.Version, "mosquitto version ")), 40)
	load := truncate(strings.TrimSpace(s.Received), 20)
	if s.Clients < 0 {
		if c.MinClients > 0 || c.MaxClients > 0 {
			return false, fmt.Sprintf("Mosquitto %s: bağlı istemci sayısı okunamadı", ver)
		}
		return true, fmt.Sprintf("Mosquitto %s çalışıyor", ver)
	}
	if c.MinClients > 0 && s.Clients < c.MinClients {
		return false, fmt.Sprintf("Mosquitto %s: %d bağlı istemci, en az %d bekleniyor", ver, s.Clients, c.MinClients)
	}
	if c.MaxClients > 0 && s.Clients > c.MaxClients {
		return false, fmt.Sprintf("Mosquitto %s: %d bağlı istemci, sınır %d", ver, s.Clients, c.MaxClients)
	}
	if load != "" {
		return true, fmt.Sprintf("Mosquitto %s: %d bağlı istemci, dakikada %s ileti alındı", ver, s.Clients, load)
	}
	return true, fmt.Sprintf("Mosquitto %s: %d bağlı istemci", ver, s.Clients)
}

func (mosquittoChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c MosquittoConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	timeout := 30 * time.Second
	if dl, ok := ctx.Deadline(); ok {
		timeout = time.Until(dl)
	}
	if timeout <= 0 {
		return down("Zaman aşımı")
	}
	opts := mqtt.NewClientOptions().
		AddBroker(c.BrokerURL).
		SetClientID(fmt.Sprintf("bekci-%d", time.Now().UnixNano())).
		SetConnectTimeout(timeout).
		SetAutoReconnect(false).
		SetCleanSession(true).
		SetDialer(netguard.Dialer(net.Dialer{Timeout: timeout}))
	if c.Username != "" {
		opts.SetUsername(c.Username)
	}
	if c.Password != "" {
		opts.SetPassword(c.Password)
	}
	if strings.HasPrefix(c.BrokerURL, "ssl://") || strings.HasPrefix(c.BrokerURL, "tls://") || strings.HasPrefix(c.BrokerURL, "wss://") {
		opts.SetTLSConfig(&tls.Config{InsecureSkipVerify: c.IgnoreTLS})
	}
	if host, _ := urlHostPort(c.BrokerURL, mqttDefaultPorts); host != "" {
		if err := netguard.CheckHost(ctx, host); errors.Is(err, netguard.ErrBlocked) {
			return down(err.Error())
		}
	}
	start := time.Now()
	client := mqtt.NewClient(opts)
	if timedOut, err := mqttConnect(ctx, client); timedOut {
		return down("Zaman aşımı")
	} else if err != nil {
		return down("Bağlanılamadı: " + err.Error())
	}
	defer client.Disconnect(250)
	ping := msSince(start)

	var mu sync.Mutex
	vals := map[string]string{}
	got := make(chan struct{}, 8)
	topics := map[string]byte{mosqTopicVersion: 0, mosqTopicClients: 0, mosqTopicActive: 0, mosqTopicReceived: 0}
	tok := client.SubscribeMultiple(topics, func(_ mqtt.Client, m mqtt.Message) {
		mu.Lock()
		if _, ok := vals[m.Topic()]; !ok {
			vals[m.Topic()] = truncate(string(m.Payload()), 200)
		}
		mu.Unlock()
		select {
		case got <- struct{}{}:
		default:
		}
	})
	subDone := make(chan error, 1)
	go func() {
		tok.Wait()
		subDone <- tok.Error()
	}()
	select {
	case err := <-subDone:
		if err != nil {
			return Result{PingMs: ping, Message: "Abonelik hatası: " + err.Error()}
		}
	case <-ctx.Done():
		return Result{PingMs: ping, Message: "Abonelik zaman aşımına uğradı"}
	}
	// Kalıcı iletiler hemen gelir; sürüm ve istemci sayısı (ya da eski
	// clients/active) ile yük gelince ya da kısa bekleme dolunca dur.
	grace := time.NewTimer(mosqGrace)
	defer grace.Stop()
	complete := func() bool {
		mu.Lock()
		defer mu.Unlock()
		_, v := vals[mosqTopicVersion]
		_, cl := vals[mosqTopicClients]
		_, ac := vals[mosqTopicActive]
		_, rc := vals[mosqTopicReceived]
		return v && (cl || ac) && rc
	}
wait:
	for !complete() {
		select {
		case <-got:
		case <-grace.C:
			break wait
		case <-ctx.Done():
			break wait
		}
	}
	mu.Lock()
	s := mosqStats{Version: vals[mosqTopicVersion], Clients: -1, Received: vals[mosqTopicReceived]}
	cl, ok := vals[mosqTopicClients]
	if !ok {
		cl, ok = vals[mosqTopicActive]
	}
	mu.Unlock()
	if ok {
		if n, err := strconv.Atoi(strings.TrimSpace(cl)); err == nil && n >= 0 {
			s.Clients = n
		}
	}
	up, msg := mosquittoVerdict(c, s)
	return Result{Up: up, PingMs: ping, Message: msg}
}
