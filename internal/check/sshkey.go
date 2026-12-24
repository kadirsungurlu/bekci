package check

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"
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
// SHA256:... parmak izi) verilirse sunucunun anahtarlarından biri listede
// olmalıdır (OpenSSH'de ed25519, ecdsa ve rsa birlikte bulunur; ilk sunulan
// tutmazsa kalan türler ayrı bağlantıyla istenir);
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

// refused sunucu el sıkışmadan önce bağlantıyı kendisi geri çevirdiyse doğrudur
// (OpenSSH PerSourcePenalties ve MaxStartups).
func (b *bannerConn) refused() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return bytes.HasPrefix(b.buf.Bytes(), []byte("Not allowed at this time")) ||
		bytes.HasPrefix(b.buf.Bytes(), []byte("Exceeded MaxStartups"))
}

var (
	errSSHKeySeen = errors.New("host key seen")
	errSSHRefused = errors.New("connection refused by sshd limits")
)

// sshHostKeyAlgos denenmiş anahtar türleri dışında kalan algoritmalar. İletide
// gösterilen parmak izi hep aynı olsun diye sıra sabit: önce ed25519.
func sshHostKeyAlgos(tried []string) []string {
	var out []string
	for _, a := range []string{ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384,
		ssh.KeyAlgoECDSA521, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSA} {
		typ := a
		if a == ssh.KeyAlgoRSASHA512 || a == ssh.KeyAlgoRSASHA256 {
			typ = ssh.KeyAlgoRSA
		}
		if !slices.Contains(tried, typ) {
			out = append(out, a)
		}
	}
	return out
}

// sshNoCommonHostKey sunucunun istenen türlerde anahtarı olmadığını söyler.
func sshNoCommonHostKey(err error) bool {
	return err != nil && strings.Contains(err.Error(), "no common algorithm for host key")
}

type sshDialErr struct{ err error }

func (e *sshDialErr) Error() string { return e.err.Error() }

// sshHostKey verilen algoritmalarla el sıkışıp sunucu anahtarını ve sürüm
// satırını alır, giriş denemeden bağlantıyı kapatır. Anahtar alınamadıysa hata döner.
func sshHostKey(ctx context.Context, addr string, algos []string) (key ssh.PublicKey, ver string, err error) {
	nc, err := netguard.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, "", &sshDialErr{err}
	}
	defer nc.Close()
	if dl, ok := ctx.Deadline(); ok {
		nc.SetDeadline(dl)
	} else {
		nc.SetDeadline(time.Now().Add(30 * time.Second))
	}
	conn := &bannerConn{Conn: nc}
	sc, _, _, err := ssh.NewClientConn(conn, addr, &ssh.ClientConfig{
		User:              "bekci",
		HostKeyAlgorithms: algos,
		HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
			key = k
			return errSSHKeySeen // giriş denemeden kes
		},
	})
	if sc != nil {
		sc.Close()
	}
	if key != nil {
		return key, conn.version(), nil
	}
	if conn.refused() {
		err = errSSHRefused
	} else if err == nil {
		err = errors.New("no host key")
	}
	return nil, conn.version(), err
}

func (sshChecker) Check(ctx context.Context, raw json.RawMessage) (res Result) {
	var c SSHConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	dg := newDiag("ssh", raw, addr).network(c.Host, c.Port, true)
	defer dg.attach(ctx, &res)

	want := sshKeyList(c.HostKey)
	var key ssh.PublicKey
	var ver, seen string // seen: sunucunun ilk sunduğu anahtarın parmak izi
	var ms int64
	var tried []string // sabitlenenlerle uyuşmayan anahtar türleri
	for {
		start := time.Now()
		var err error
		key, ver, err = sshHostKey(ctx, addr, sshHostKeyAlgos(tried))
		ms = time.Since(start).Milliseconds()
		if ver != "" {
			dg.banner = ver
		}
		var de *sshDialErr
		if errors.As(err, &de) {
			dg.failDial(ctx, de.err)
			return down(describeErr(ctx, de.err))
		}
		if key == nil {
			if len(tried) > 0 && sshNoCommonHostKey(err) {
				break // sunucunun başka türde anahtarı yok
			}
			if errors.Is(err, errSSHRefused) {
				dg.failClass(PhaseHandshake, ClassProtocol)
				return down("SSH sunucusu bu adresten gelen bağlantıları geçici olarak reddediyor (PerSourcePenalties ya da MaxStartups sınırı)")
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
		if seen == "" {
			seen = fp
		}
		if len(want) == 0 || slices.Contains(want, fp) {
			break
		}
		// Sabitlenen, sunucunun başka türdeki anahtarı olabilir: kalan türleri iste.
		typ := key.Type()
		key = nil
		if slices.Contains(tried, typ) {
			break
		}
		if tried = append(tried, typ); len(sshHostKeyAlgos(tried)) == 0 {
			break
		}
	}
	if key == nil {
		dg.failClass(PhaseHandshake, ClassMismatch)
		return down(fmt.Sprintf("Sunucu anahtarı değişmiş: %s (beklenen %s)", seen, c.HostKey))
	}
	fp := ssh.FingerprintSHA256(key)
	if c.Banner != "" && !strings.Contains(ver, c.Banner) {
		dg.failClass(PhaseQuery, ClassMismatch)
		return down(fmt.Sprintf("Sürüm satırı beklenen ifadeyi içermiyor: %s", ver))
	}
	if c.HostKey != "" {
		return Result{Up: true, PingMs: ms, Message: fmt.Sprintf("Sunucu anahtarı eşleşti (%s), %s", key.Type(), ver)}
	}
	return Result{Up: true, PingMs: ms, Message: fmt.Sprintf("Sunucu anahtarı %s (%s), %s", fp, key.Type(), ver)}
}
