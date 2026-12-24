package check

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// SFTP izleyicisi: SSH bağlantısı + giriş (parola ya da özel anahtar), sftp
// alt sistemi açılır; path verilirse SSH_FXP_STAT ile varlığı denetlenir.
// SFTP istemcisi kendi en küçük uygulamamız (INIT + STAT), ek bağımlılık yok.
// host_key (SHA256:...) verilirse sunucu anahtarı ona eşit olmalıdır; boşsa
// her anahtar kabul edilir ve parmak izi iletide gösterilir (sabitlemek için).
// Sunucuda birden çok anahtar türü olabilir (OpenSSH: ed25519, rsa, ecdsa);
// sabitlenen, ilk anlaşılan türden değilse kalan türlerle yeniden bağlanılır.
type SFTPConfig struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	PrivateKey string `json:"private_key"` // PEM (OpenSSH/PKCS#8)
	Passphrase string `json:"passphrase"`
	HostKey    string `json:"host_key"` // SHA256:... parmak izi; boş = denetlenmez
	Path       string `json:"path"`     // boş değilse var olmalı
}

type sftpChecker struct{}

func init() { Register("sftp", sftpChecker{}) }

func (sftpChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c SFTPConfig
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
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" {
		return nil, invalid("Kullanıcı adı gerekli")
	}
	if c.Password == "" && strings.TrimSpace(c.PrivateKey) == "" {
		return nil, invalid("Parola ya da özel anahtar gerekli")
	}
	if len(c.PrivateKey) > 16384 {
		return nil, invalid("Özel anahtar çok uzun")
	}
	c.HostKey = strings.TrimSpace(c.HostKey)
	if c.HostKey != "" && !strings.HasPrefix(c.HostKey, "SHA256:") {
		return nil, invalid("Sunucu anahtarı parmak izi SHA256: ile başlamalı")
	}
	c.Path = strings.TrimSpace(c.Path)
	if len(c.Path) > 1024 {
		return nil, invalid("Yol çok uzun")
	}
	return encode(c), nil
}

func (sftpChecker) Target(raw json.RawMessage) string {
	var c SFTPConfig
	json.Unmarshal(raw, &c)
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

func (sftpChecker) Check(ctx context.Context, raw json.RawMessage) (res Result) {
	var c SFTPConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	dg := newDiag("sftp", raw, addr).network(c.Host, c.Port, true)
	defer dg.attach(ctx, &res)

	var auths []ssh.AuthMethod
	if strings.TrimSpace(c.PrivateKey) != "" {
		var signer ssh.Signer
		var err error
		if c.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(c.PrivateKey), []byte(c.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(c.PrivateKey))
		}
		if err != nil {
			dg.failClass(PhaseConfig, ClassConfig)
			return down("Özel anahtar okunamadı: " + err.Error())
		}
		auths = append(auths, ssh.PublicKeys(signer))
	}

	start := time.Now()
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = start.Add(30 * time.Second)
	}

	var seenKey string // kabul edilen ya da ilk görülen sunucu anahtarı
	var tried []string // sabitlenenle uyuşmayan anahtar türleri
	var sc ssh.Conn
	var chans <-chan ssh.NewChannel
	var reqs <-chan *ssh.Request
	for {
		conn, err := netguard.DialContext(ctx, "tcp", addr)
		if err != nil {
			dg.failDial(ctx, err)
			return down(describeErr(ctx, err))
		}
		defer conn.Close()
		conn.SetDeadline(deadline)

		mismatch := ""
		cfg := &ssh.ClientConfig{
			User:              c.Username,
			Auth:              auths,
			HostKeyAlgorithms: sftpHostKeyAlgos(tried),
			HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
				fp := ssh.FingerprintSHA256(key)
				if c.HostKey != "" && fp != c.HostKey {
					mismatch = key.Type()
					if seenKey == "" {
						seenKey = fp
					}
					return errors.New("host key mismatch")
				}
				seenKey = fp
				return nil
			},
		}
		if c.Password != "" {
			cfg.Auth = append(slices.Clone(auths), sftpPasswordAuths(c.Password)...)
		}
		sc, chans, reqs, err = ssh.NewClientConn(conn, addr, cfg)
		if err == nil {
			break
		}
		conn.Close()
		if mismatch != "" && !slices.Contains(tried, mismatch) {
			tried = append(tried, mismatch)
			if len(sftpHostKeyAlgos(tried)) > 0 {
				continue
			}
		}
		switch {
		case mismatch != "", len(tried) > 0 && strings.Contains(err.Error(), "no common algorithm for host key"):
			dg.failClass(PhaseHandshake, ClassMismatch)
			return down(fmt.Sprintf("Sunucu anahtarı değişmiş: %s (beklenen %s)", seenKey, c.HostKey))
		case strings.Contains(err.Error(), "unable to authenticate"), errors.Is(err, errSFTPPrompt):
			dg.failClass(PhaseAuth, ClassAuth)
			return down("Giriş reddedildi (kullanıcı adı, parola ya da anahtar)")
		}
		dg.fail(ctx, PhaseHandshake, err)
		return down("SSH bağlantısı kurulamadı: " + describeErr(ctx, err))
	}
	client := ssh.NewClient(sc, chans, reqs)
	defer client.Close()
	banner := string(sc.ServerVersion())
	dg.banner = banner

	sess, err := client.NewSession()
	if err != nil {
		dg.fail(ctx, PhaseHandshake, err)
		return down("SSH oturumu açılamadı: " + describeErr(ctx, err))
	}
	defer sess.Close()
	w, err := sess.StdinPipe()
	if err != nil {
		return down("SSH oturumu açılamadı: " + err.Error())
	}
	r, err := sess.StdoutPipe()
	if err != nil {
		return down("SSH oturumu açılamadı: " + err.Error())
	}
	if err := sess.RequestSubsystem("sftp"); err != nil {
		dg.failClass(PhaseHandshake, ClassProtocol)
		return down("Sunucu SFTP alt sistemini açmadı")
	}
	if err := sftpInit(w, r); err != nil {
		dg.fail(ctx, PhaseHandshake, err)
		if errors.Is(err, errSFTPPacket) {
			dg.failClass(PhaseHandshake, ClassProtocol)
			return down("Sunucu SFTP yerine başka bir çıktı gönderdi (kabuk açılış iletisi ya da zorunlu komut olabilir)")
		}
		return down("SFTP başlatılamadı: " + describeErr(ctx, err))
	}

	msg := "SFTP girişi tamam"
	if c.HostKey == "" && seenKey != "" {
		msg = fmt.Sprintf("SFTP girişi tamam (sunucu anahtarı %s)", seenKey)
	}
	if c.Path != "" {
		st, err := sftpStat(w, r, c.Path)
		if err != nil {
			var se *sftpStatusErr
			if errors.As(err, &se) {
				dg.failClass(PhaseQuery, ClassNotFound)
				switch se.Code {
				case 2:
					return down("Yol bulunamadı: " + truncate(c.Path, 120))
				case 3:
					return down("Yola erişim izni yok: " + truncate(c.Path, 120))
				}
				return down(fmt.Sprintf("Yol denetlenemedi (SFTP durum %d): %s", se.Code, truncate(se.Msg, 120)))
			}
			dg.fail(ctx, PhaseQuery, err)
			return down("Yol denetlenemedi: " + describeErr(ctx, err))
		}
		switch {
		case st.dir:
			msg = "SFTP girişi tamam, klasör var: " + truncate(c.Path, 80)
		case st.hasSize:
			msg = fmt.Sprintf("SFTP girişi tamam, dosya var: %s (%d bayt)", truncate(c.Path, 80), st.size)
		default:
			msg = "SFTP girişi tamam, dosya var: " + truncate(c.Path, 80)
		}
	}
	return Result{Up: true, PingMs: time.Since(start).Milliseconds(), Message: msg}
}

// sftpHostKeyAlgos denenmiş anahtar türleri dışında kalan algoritmalar.
// İlk denemede nil: kütüphanenin olağan sırası.
func sftpHostKeyAlgos(tried []string) []string {
	if len(tried) == 0 {
		return nil
	}
	var out []string
	for _, a := range []string{ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384,
		ssh.KeyAlgoECDSA521, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256} {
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

var errSFTPPrompt = errors.New("sftp: password already used")

// sftpPasswordAuths parolayı "password" yöntemiyle, sunucu yalnız
// "keyboard-interactive" (PAM) sunuyorsa onunla verir. Parola bir denetimde
// en çok bir kez gönderilir: yanlış parola iki başarısız giriş sayılmasın ve
// ikinci adımın (tek kullanımlık kod) sorusuna parola yazılmasın.
func sftpPasswordAuths(pass string) []ssh.AuthMethod {
	used := false
	return []ssh.AuthMethod{
		ssh.PasswordCallback(func() (string, error) {
			used = true
			return pass, nil
		}),
		ssh.KeyboardInteractive(func(_, _ string, questions []string, echos []bool) ([]string, error) {
			if len(questions) == 0 {
				return nil, nil // yalnız bilgi iletisi
			}
			if used || len(questions) != 1 || echos[0] {
				return nil, errSFTPPrompt
			}
			used = true
			return []string{pass}, nil
		}),
	}
}

// ---- en küçük SFTP istemcisi (draft-ietf-secsh-filexfer-02, sürüm 3) ----

const (
	sftpFxpInit    = 1
	sftpFxpVersion = 2
	sftpFxpStat    = 17
	sftpFxpStatus  = 101
	sftpFxpAttrs   = 105
	sftpMaxPacket  = 256 * 1024
)

var errSFTPPacket = errors.New("sftp: invalid packet length")

type sftpStatusErr struct {
	Code uint32
	Msg  string
}

func (e *sftpStatusErr) Error() string { return fmt.Sprintf("sftp status %d: %s", e.Code, e.Msg) }

func sftpWrite(w io.Writer, typ byte, payload []byte) error {
	b := make([]byte, 5+len(payload))
	binary.BigEndian.PutUint32(b, uint32(1+len(payload)))
	b[4] = typ
	copy(b[5:], payload)
	_, err := w.Write(b)
	return err
}

func sftpRead(r io.Reader) (byte, []byte, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n < 1 || n > sftpMaxPacket {
		return 0, nil, errSFTPPacket
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return 0, nil, err
	}
	return b[0], b[1:], nil
}

func sftpInit(w io.Writer, r io.Reader) error {
	if err := sftpWrite(w, sftpFxpInit, binary.BigEndian.AppendUint32(nil, 3)); err != nil {
		return err
	}
	typ, _, err := sftpRead(r)
	if err != nil {
		return err
	}
	if typ != sftpFxpVersion {
		return fmt.Errorf("sftp: unexpected reply %d", typ)
	}
	return nil
}

type sftpAttrs struct {
	size    uint64
	hasSize bool
	dir     bool
}

func sftpString(b []byte) (string, []byte, bool) {
	if len(b) < 4 {
		return "", nil, false
	}
	n := binary.BigEndian.Uint32(b)
	if uint64(len(b)-4) < uint64(n) {
		return "", nil, false
	}
	return string(b[4 : 4+n]), b[4+n:], true
}

func sftpStat(w io.Writer, r io.Reader, path string) (sftpAttrs, error) {
	var a sftpAttrs
	const id = 1
	p := binary.BigEndian.AppendUint32(nil, id)
	p = binary.BigEndian.AppendUint32(p, uint32(len(path)))
	p = append(p, path...)
	if err := sftpWrite(w, sftpFxpStat, p); err != nil {
		return a, err
	}
	typ, b, err := sftpRead(r)
	if err != nil {
		return a, err
	}
	if len(b) < 4 || binary.BigEndian.Uint32(b) != id {
		return a, errors.New("sftp: unexpected request id")
	}
	b = b[4:]
	switch typ {
	case sftpFxpStatus:
		if len(b) < 4 {
			return a, errors.New("sftp: short status packet")
		}
		se := &sftpStatusErr{Code: binary.BigEndian.Uint32(b)}
		se.Msg, _, _ = sftpString(b[4:])
		return a, se
	case sftpFxpAttrs:
		if len(b) < 4 {
			return a, errors.New("sftp: short attrs packet")
		}
		flags := binary.BigEndian.Uint32(b)
		b = b[4:]
		if flags&0x1 != 0 && len(b) >= 8 {
			a.size, a.hasSize = binary.BigEndian.Uint64(b), true
			b = b[8:]
		}
		if flags&0x2 != 0 && len(b) >= 8 {
			b = b[8:]
		}
		if flags&0x4 != 0 && len(b) >= 4 {
			a.dir = binary.BigEndian.Uint32(b)&0170000 == 0040000
		}
		return a, nil
	}
	return a, fmt.Errorf("sftp: unexpected reply %d", typ)
}
