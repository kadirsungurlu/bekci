package check

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// SSH izleyicisi (ÜRÜN-162): kimliksiz el sıkışma. Anahtar değişimi biter
// bitmez sunucu anahtarı alınır ve bağlantı giriş denemeden kapatılır (sunucu
// günlüğünde başarısız giriş kaydı oluşmaz). host_key (bir ya da birkaç
// SHA256:... parmak izi) verilirse sunucu anahtarı bunlardan biri olmalıdır;
// boşsa parmak izi iletide gösterilir (sabitlemek için). banner verilirse
// sunucunun sürüm satırı (SSH-2.0-OpenSSH_9.6 ...) bu ifadeyi içermelidir.
type SSHConfig struct {
	Host    string `json:"host"`
	Port    int    `json:"port"`
	HostKey string `json:"host_key"` // virgül/boşluk ile ayrılmış SHA256:... listesi
	Banner  string `json:"banner"`   // sürüm satırında aranan ifade; boş = denetlenmez
}

const sshMaxKeys = 8

type sshChecker struct{}

func init() { Register("ssh", sshChecker{}) }

func sshKeyList(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' || r == ';' })
}

func (sshChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c SSHConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	if c.Port == 0 {
		c.Port = 22
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	keys := sshKeyList(c.HostKey)
	if len(keys) > sshMaxKeys {
		return nil, invalid("En çok %d sunucu anahtarı girilebilir", sshMaxKeys)
	}
	for _, k := range keys {
		if !strings.HasPrefix(k, "SHA256:") || len(k) > 100 {
			return nil, invalid("Sunucu anahtarı parmak izi SHA256: ile başlamalı")
		}
	}
	c.HostKey = strings.Join(keys, ", ")
	c.Banner = strings.TrimSpace(c.Banner)
	if len(c.Banner) > 200 {
		return nil, invalid("Sürüm satırı ifadesi çok uzun")
	}
	return encode(c), nil
}

func (sshChecker) Target(raw json.RawMessage) string {
	var c SSHConfig
	json.Unmarshal(raw, &c)
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// bannerConn ilk okunan baytları (en çok 1 KB) saklar: sunucu sürüm satırı
// el sıkışma yarıda kesilse de okunabilsin diye.
type bannerConn struct {
	net.Conn
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *bannerConn) Read(p []byte) (int, error) {
	n, err := b.Conn.Read(p)
	if n > 0 {
		b.mu.Lock()
		if room := 1024 - b.buf.Len(); room > 0 {
			b.buf.Write(p[:min(n, room)])
		}
		b.mu.Unlock()
	}
	return n, err
}

// version sunucunun "SSH-" ile başlayan sürüm satırını döndürür.
func (b *bannerConn) version() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, line := range strings.Split(b.buf.String(), "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.HasPrefix(line, "SSH-") {
			return truncate(line, 200)
		}
	}
	return ""
}

var errSSHKeySeen = errors.New("host key seen")

func (sshChecker) Check(ctx context.Context, raw json.RawMessage) (res Result) {
	var c SSHConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	dg := newDiag("ssh", raw, addr).network(c.Host, c.Port, true)
	defer dg.attach(ctx, &res)

	start := time.Now()
	nc, err := netguard.DialContext(ctx, "tcp", addr)
	if err != nil {
		dg.failDial(ctx, err)
		return down(describeErr(ctx, err))
	}
	defer nc.Close()
	if dl, ok := ctx.Deadline(); ok {
		nc.SetDeadline(dl)
	} else {
		nc.SetDeadline(time.Now().Add(30 * time.Second))
	}
	conn := &bannerConn{Conn: nc}

	var key ssh.PublicKey
	cfg := &ssh.ClientConfig{
		User: "bekci",
		// Sabitlenen parmak izi belirli olsun diye sıra sabit: önce ed25519.
		HostKeyAlgorithms: []string{
			ssh.KeyAlgoED25519,
			ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521,
			ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSA,
		},
		HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
			key = k
			return errSSHKeySeen // giriş denemeden kes
		},
	}
	sc, _, _, err := ssh.NewClientConn(conn, addr, cfg)
	if sc != nil {
		sc.Close()
	}
	ms := time.Since(start).Milliseconds()
	ver := conn.version()
	dg.banner = ver
	if key == nil {
		if err == nil {
			err = errors.New("no host key")
		}
		if ver != "" {
			// Sunucu yanıt verdi ama anahtar değişimi bitmedi (ortak algoritma yok vb.).
			dg.failClass(PhaseHandshake, ClassProtocol)
		} else {
			dg.fail(ctx, PhaseHandshake, err)
		}
		return down("SSH bağlantısı kurulamadı: " + describeErr(ctx, err))
	}
	fp := ssh.FingerprintSHA256(key)
	if want := sshKeyList(c.HostKey); len(want) > 0 {
		ok := false
		for _, w := range want {
			if w == fp {
				ok = true
				break
			}
		}
		if !ok {
			dg.failClass(PhaseHandshake, ClassMismatch)
			return down(fmt.Sprintf("Sunucu anahtarı değişmiş: %s (beklenen %s)", fp, c.HostKey))
		}
	}
	if c.Banner != "" && !strings.Contains(ver, c.Banner) {
		dg.failClass(PhaseQuery, ClassMismatch)
		return down(fmt.Sprintf("Sürüm satırı beklenen ifadeyi içermiyor: %s", ver))
	}
	if c.HostKey != "" {
		return Result{Up: true, PingMs: ms, Message: fmt.Sprintf("Sunucu anahtarı eşleşti (%s), %s", key.Type(), ver)}
	}
	return Result{Up: true, PingMs: ms, Message: fmt.Sprintf("Sunucu anahtarı %s (%s), %s", fp, key.Type(), ver)}
}
