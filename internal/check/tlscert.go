package check

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/kadirsungurlu/bekci/internal/netguard"
	"net"
	"strconv"
	"strings"
	"time"
)

// TLSCertConfig salt sertifika kontrolü ayarı: HTTP olmayan TLS servisleri
// (posta sunucuları, veritabanları vb.) için sertifikanın geçerliliğini ve
// bitiş tarihini izler.
type TLSCertConfig struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	IgnoreTLS  bool   `json:"ignore_tls"`          // sertifika doğrulaması yapılmadan da bağlanılsın mı
	ServerName string `json:"server_name"`         // SNI; boşsa Host kullanılır
	IPFamily   string `json:"ip_family,omitempty"` // "" (auto) | "4" | "6"
	// MinTLS "" | "1.2" | "1.3": sunucu daha düşük sürümle el sıkışmayı
	// kabul ediyorsa DOWN (ÜRÜN-25).
	MinTLS string `json:"min_tls,omitempty"`
	// OCSP iptal denetimi (ÜRÜN-25b): staple varsa o, yoksa sertifikadaki
	// yanıtçıya sorulur; iptal edilmişse DOWN, sorulamazsa iletide not.
	OCSP bool `json:"ocsp,omitempty"`
}

// tlsVersions min_tls değerinin tls sabiti ve görünen adı.
var tlsVersions = map[string]uint16{"1.2": tls.VersionTLS12, "1.3": tls.VersionTLS13}

func tlsVersionName(v uint16) string {
	switch v {
	case tls.VersionTLS10:
		return "TLS 1.0"
	case tls.VersionTLS11:
		return "TLS 1.1"
	case tls.VersionTLS12:
		return "TLS 1.2"
	case tls.VersionTLS13:
		return "TLS 1.3"
	}
	return fmt.Sprintf("0x%04x", v)
}

type tlsCertChecker struct{}

func init() { Register("tlscert", tlsCertChecker{}) }

func (tlsCertChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c TLSCertConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	c.ServerName = strings.TrimSpace(c.ServerName)
	if _, ok := tlsVersions[c.MinTLS]; c.MinTLS != "" && !ok {
		return nil, invalid("En düşük TLS sürümü 1.2 ya da 1.3 olmalı")
	}
	var err error
	if c.IPFamily, err = normIPFamily(c.IPFamily); err != nil {
		return nil, err
	}
	return encode(c), nil
}

func (tlsCertChecker) Target(raw json.RawMessage) string {
	var c TLSCertConfig
	json.Unmarshal(raw, &c)
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// CertExpiryEnabled bu tip için sertifika kontrolünün tüm amacı budur; her
// zaman açık kabul edilir (arayüzü uygulamak zorunlu değil ama açıkça belirtir).
func (tlsCertChecker) CertExpiryEnabled(json.RawMessage) bool { return true }

func (tlsCertChecker) Check(ctx context.Context, raw json.RawMessage) (res Result) {
	var c TLSCertConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	dg := newDiag("tlscert", raw, addr).network(c.Host, c.Port, true)
	defer dg.attach(ctx, &res)
	serverName := c.ServerName
	if serverName == "" {
		serverName = c.Host
	}
	tlsCfg := &tls.Config{InsecureSkipVerify: c.IgnoreTLS, ServerName: serverName}

	network := netFamily("tcp", c.IPFamily)
	start := time.Now()
	st, err := dialTLSState(ctx, network, addr, tlsCfg)
	var cert *CertInfo
	if st != nil {
		cert = certInfoFromState(*st)
	}
	if err != nil {
		dg.failTLSDial(ctx, err)
		if msg := missingIntermediate(ctx, network, addr, serverName, err); msg != "" {
			return down(msg)
		}
		return down(describeErr(ctx, err))
	}
	ping := msSince(start)
	if cert == nil {
		dg.failClass(PhaseTLS, ClassTLS)
		return down("Sunucu sertifika sunmadı")
	}
	if minV, ok := tlsVersions[c.MinTLS]; ok {
		if v, ok := acceptsBelow(ctx, network, addr, serverName, minV); ok {
			r := down(fmt.Sprintf("Sunucu %s kabul ediyor (en az %s isteniyor)", tlsVersionName(v), tlsVersionName(minV)))
			r.Cert = cert
			return r
		}
	}
	bitis := cert.NotAfter.Format("02.01.2006")
	if c.OCSP {
		switch rev, note := ocspStatus(ctx, st); {
		case rev != "":
			r := down(rev)
			r.Cert = cert
			return r
		case note != "":
			return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Sertifika geçerli, bitiş: %s; OCSP denetlenemedi: %s", bitis, note), Cert: cert}
		default:
			return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Sertifika geçerli, bitiş: %s; OCSP: iptal yok", bitis), Cert: cert}
		}
	}
	return Result{Up: true, PingMs: ping, Message: "Sertifika geçerli, bitiş: " + bitis, Cert: cert}
}

// acceptsBelow sunucunun minV'den düşük bir sürümle el sıkışıp sıkışmadığını
// dener (sertifika doğrulanmaz; yalnız sürüm sorulur). Kabul edilen sürümü döner.
func acceptsBelow(ctx context.Context, network, addr, serverName string, minV uint16) (uint16, bool) {
	cfg := &tls.Config{InsecureSkipVerify: true, ServerName: serverName,
		MinVersion: tls.VersionTLS10, MaxVersion: minV - 1}
	st, err := dialTLSState(ctx, network, addr, cfg)
	if err != nil || st == nil || st.Version >= minV {
		return 0, false
	}
	return st.Version, true
}

// missingIntermediate doğrulama "bilinmeyen yayımcı" ile düştüyse zinciri
// doğrulamasız yeniden alır: uç sertifika kendinden imzalı değilse ve sunucu
// yayımcısını göndermiyorsa ara sertifika eksiktir (tarayıcılar AIA ile
// tamamlayabilir, çoğu istemci tamamlamaz). Teşhis yoksa "" döner.
func missingIntermediate(ctx context.Context, network, addr, serverName string, err error) string {
	var ua x509.UnknownAuthorityError
	if !errors.As(err, &ua) || ctx.Err() != nil {
		return ""
	}
	st, e := dialTLSState(ctx, network, addr, &tls.Config{InsecureSkipVerify: true, ServerName: serverName})
	if e != nil || st == nil || len(st.PeerCertificates) == 0 {
		return ""
	}
	return chainGap(st.PeerCertificates)
}

// chainGap gönderilen zincirde uç sertifikanın yayımcısı yoksa açıklama döner.
func chainGap(chain []*x509.Certificate) string {
	leaf := chain[0]
	if bytes.Equal(leaf.RawIssuer, leaf.RawSubject) {
		return "" // kendinden imzalı: eksik ara değil
	}
	for _, c := range chain[1:] {
		if bytes.Equal(c.RawSubject, leaf.RawIssuer) {
			return ""
		}
	}
	if len(leaf.IssuingCertificateURL) > 0 {
		return fmt.Sprintf("Ara sertifika eksik: sunucu yayımcı sertifikasını göndermiyor (AIA: %s)", leaf.IssuingCertificateURL[0])
	}
	return "Ara sertifika eksik: sunucu yayımcı sertifikasını göndermiyor"
}

// dialTLSState el sıkışıp bağlantı durumunu döner (bağlantı kapatılır).
func dialTLSState(ctx context.Context, network, addr string, tlsCfg *tls.Config) (*tls.ConnectionState, error) {
	d := &tls.Dialer{NetDialer: netguard.Dialer(net.Dialer{}), Config: tlsCfg}
	conn, err := d.DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	tc, ok := conn.(*tls.Conn)
	if !ok {
		return nil, nil
	}
	st := tc.ConnectionState()
	return &st, nil
}

// dialTLSCert host:port'a TLS ile bağlanır ve sunucunun sertifika bilgisini
// döner. Bağlantı hemen kapatılır; sadece handshake ve sertifika bilgisi için
// kullanılır. grpc, smtp, websocket gibi tipler de bunu paylaşır.
func dialTLSCert(ctx context.Context, network, addr string, tlsCfg *tls.Config) (*CertInfo, error) {
	d := &tls.Dialer{NetDialer: netguard.Dialer(net.Dialer{}), Config: tlsCfg}
	conn, err := d.DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	tlsConn, ok := conn.(*tls.Conn)
	if !ok {
		return nil, nil
	}
	state := tlsConn.ConnectionState()
	if len(state.PeerCertificates) == 0 {
		return nil, nil
	}
	leaf := state.PeerCertificates[0]
	return &CertInfo{NotAfter: leaf.NotAfter, Issuer: issuerName(leaf.Issuer.Organization, leaf.Issuer.CommonName), Subject: leaf.Subject.CommonName, FP: certFP(leaf.Raw)}, nil
}

// certFP DER sertifikanın SHA-256 parmak izi (hex).
func certFP(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// certInfoFromState var olan bir TLS bağlantısından (ör. SMTP STARTTLS
// sonrası) sertifika bilgisini çıkarır.
func certInfoFromState(state tls.ConnectionState) *CertInfo {
	if len(state.PeerCertificates) == 0 {
		return nil
	}
	leaf := state.PeerCertificates[0]
	return &CertInfo{NotAfter: leaf.NotAfter, Issuer: issuerName(leaf.Issuer.Organization, leaf.Issuer.CommonName), Subject: leaf.Subject.CommonName, FP: certFP(leaf.Raw)}
}

// TLSCertConfigOf kayıtlı ayarı çözer (alan adı bitiş sorgusu için).
func TLSCertConfigOf(raw json.RawMessage) TLSCertConfig {
	var c TLSCertConfig
	json.Unmarshal(raw, &c)
	return c
}
