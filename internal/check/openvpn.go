package check

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// OpenVPN yönetim arayüzü izleyicisi (ÜRÜN-240): `management <ip> <port> [parola dosyası]`.
//   - parola verilmişse "ENTER PASSWORD:" istemine yanıt verilir; yanlışsa down,
//   - "state" CONNECTED değilse (istemcide RECONNECTING/WAIT/AUTH, sunucuda başlatılıyor) down,
//   - sunucu kipinde "status 3" CLIENT_LIST satırları sayılır: min_clients / max_clients
//     sınırları ve clients listesindeki her Common Name bağlı olmalı (yoksa down),
//   - istemci kipinde (CLIENT_LIST başlığı yok) yalnız tünel durumu ve uzak adres iletilir.
// Yönetim arayüzü aynı anda tek bağlantı kabul eder; bağlantı "quit" ile hemen kapatılır.

type OpenVPNConfig struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Password   string `json:"password,omitempty"`
	MinClients int    `json:"min_clients,omitempty"`
	MaxClients int    `json:"max_clients,omitempty"`
	Clients    string `json:"clients,omitempty"`
}

type openvpnChecker struct{}

func init() { Register("openvpn", openvpnChecker{}) }

func ovpnNames(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

func (openvpnChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c OpenVPNConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	if c.Port == 0 {
		c.Port = 7505
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	if strings.ContainsAny(c.Password, "\r\n") || len(c.Password) > 256 {
		return nil, invalid("Parola en çok 256 karakter olmalı ve satır sonu içermemeli")
	}
	if c.MinClients < 0 || c.MinClients > 100000 || c.MaxClients < 0 || c.MaxClients > 100000 {
		return nil, invalid("İstemci sınırları 0-100000 arasında olmalı")
	}
	if c.MaxClients > 0 && c.MinClients > c.MaxClients {
		return nil, invalid("En az istemci sayısı en çok istemci sayısından büyük olamaz")
	}
	names := ovpnNames(c.Clients)
	if len(names) > 50 {
		return nil, invalid("En çok 50 istemci adı girilebilir")
	}
	for _, n := range names {
		if len(n) > 128 || strings.ContainsAny(n, "\t\r\n") {
			return nil, invalid("Geçersiz istemci adı: %s", n)
		}
	}
	c.Clients = strings.Join(names, ",")
	return encode(c), nil
}

func (openvpnChecker) Target(raw json.RawMessage) string {
	var c OpenVPNConfig
	json.Unmarshal(raw, &c)
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

var (
	errOvpnNeedPass = errors.New("ovpn-needpass")
	errOvpnBadPass  = errors.New("ovpn-badpass")
	errOvpnProto    = errors.New("ovpn-proto")
)

// ovpnReadLine satır ya da satır sonu olmayan "ENTER PASSWORD:" istemini okur.
func ovpnReadLine(r *bufio.Reader) (string, error) {
	var b strings.Builder
	for b.Len() < 64<<10 {
		ch, err := r.ReadByte()
		if err != nil {
			return "", err
		}
		if ch == '\n' {
			return strings.TrimRight(b.String(), "\r"), nil
		}
		b.WriteByte(ch)
		if b.String() == "ENTER PASSWORD:" {
			return b.String(), nil
		}
	}
	return "", errOvpnProto
}

// ovpnHello parola istemini yanıtlar ve ">INFO:" karşılamasını bekler.
func ovpnHello(r *bufio.Reader, w io.Writer, password string) (string, error) {
	sent := false
	for i := 0; i < 20; i++ {
		line, err := ovpnReadLine(r)
		if err != nil {
			return "", err
		}
		switch {
		case line == "ENTER PASSWORD:":
			if password == "" {
				return "", errOvpnNeedPass
			}
			// OpenVPN yanlış parolada istemi yeniden gönderir (3 denemede bağlantıyı keser).
			if sent {
				return "", errOvpnBadPass
			}
			sent = true
			if _, err := io.WriteString(w, password+"\n"); err != nil {
				return "", err
			}
		case strings.HasPrefix(line, "SUCCESS: password"):
		case strings.HasPrefix(line, "ERROR: bad password"):
			return "", errOvpnBadPass
		case strings.HasPrefix(line, ">INFO:"):
			return strings.TrimPrefix(line, ">INFO:"), nil
		case strings.HasPrefix(line, ">"):
		default:
			return "", errOvpnProto
		}
	}
	return "", errOvpnProto
}

// ovpnCmd komutu gönderir, "END" satırına kadar okur; ">" ile başlayan anlık bildirimler atlanır.
func ovpnCmd(r *bufio.Reader, w io.Writer, cmd string) ([]string, error) {
	if _, err := io.WriteString(w, cmd+"\n"); err != nil {
		return nil, err
	}
	var out []string
	for len(out) < 20000 {
		line, err := ovpnReadLine(r)
		if err != nil {
			return nil, err
		}
		if strings.HasPrefix(line, ">") {
			continue
		}
		if line == "END" {
			return out, nil
		}
		if strings.HasPrefix(line, "ERROR:") {
			return nil, fmt.Errorf("ovpn-error:%s", strings.TrimSpace(strings.TrimPrefix(line, "ERROR:")))
		}
		out = append(out, line)
	}
	return nil, errOvpnProto
}

type ovpnStatus struct {
	state   string // CONNECTED, RECONNECTING ...
	remote  string // istemcide uzak sunucu adresi
	server  bool   // CLIENT_LIST başlığı görüldü
	clients []string
	title   string
}

// parseOvpnState "state" yanıtı: zaman,durum,açıklama,yerel ip,uzak ip,...
func parseOvpnState(lines []string) (state, remote string) {
	for _, l := range lines {
		f := strings.Split(l, ",")
		if len(f) >= 2 {
			state = f[1]
			if len(f) >= 5 {
				remote = f[4]
			}
		}
	}
	return
}

// parseOvpnStatus3 "status 3" (sekmeyle ayrılmış) yanıtı.
func parseOvpnStatus3(lines []string, st *ovpnStatus) {
	for _, l := range lines {
		f := strings.Split(l, "\t")
		switch f[0] {
		case "TITLE":
			if len(f) > 1 {
				st.title = f[1]
			}
		case "HEADER":
			if len(f) > 1 && f[1] == "CLIENT_LIST" {
				st.server = true
			}
		case "CLIENT_LIST":
			st.server = true
			if len(f) > 1 {
				st.clients = append(st.clients, f[1])
			}
		}
	}
}

func (openvpnChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c OpenVPNConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	start := time.Now()
	conn, err := netguard.DialContext(ctx, "tcp", addr)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	r := bufio.NewReader(conn)
	fail := func(err error) Result {
		res := Result{Up: false, PingMs: msSince(start)}
		switch {
		case errors.Is(err, errOvpnNeedPass):
			res.Message = "OpenVPN yönetim arayüzü parola istiyor"
		case errors.Is(err, errOvpnBadPass):
			res.Message = "OpenVPN yönetim parolası yanlış"
		case errors.Is(err, errOvpnProto):
			res.Message = "Yanıt OpenVPN yönetim protokolüne uymuyor"
		case strings.HasPrefix(err.Error(), "ovpn-error:"):
			res.Message = fmt.Sprintf("OpenVPN komut hatası: %s", strings.TrimPrefix(err.Error(), "ovpn-error:"))
		default:
			return down(describeErr(ctx, err))
		}
		return res
	}
	if _, err := ovpnHello(r, conn, c.Password); err != nil {
		// Arayüz doluyken çekirdek bağlantıyı kabul eder ama karşılama gelmez.
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() && !errors.Is(ctx.Err(), context.Canceled) {
			return Result{Up: false, PingMs: -1, Message: "OpenVPN yönetim arayüzü yanıt vermedi (zaman aşımı): başka bir yönetim bağlantısı açık ya da port yanlış olabilir"}
		}
		return fail(err)
	}
	ping := msSince(start)
	stLines, err := ovpnCmd(r, conn, "state")
	if err != nil {
		return fail(err)
	}
	var st ovpnStatus
	st.state, st.remote = parseOvpnState(stLines)
	lines, err := ovpnCmd(r, conn, "status 3")
	if err != nil {
		return fail(err)
	}
	parseOvpnStatus3(lines, &st)
	io.WriteString(conn, "quit\n")
	return ovpnVerdict(c, st, ping)
}

func ovpnVerdict(c OpenVPNConfig, st ovpnStatus, ping int64) Result {
	if st.state == "" {
		return Result{Up: false, PingMs: ping, Message: "Yanıt OpenVPN yönetim protokolüne uymuyor"}
	}
	if st.state != "CONNECTED" {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("OpenVPN tüneli bağlı değil: %s", st.state)}
	}
	if !st.server {
		if c.MinClients > 0 || c.MaxClients > 0 || c.Clients != "" {
			return Result{Up: false, PingMs: ping, Message: "OpenVPN istemci kipinde; istemci sınırları yalnız sunucu kipinde denetlenir"}
		}
		if st.remote != "" {
			return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("OpenVPN istemcisi bağlı: %s", st.remote)}
		}
		return Result{Up: true, PingMs: ping, Message: "OpenVPN istemcisi bağlı"}
	}
	n := len(st.clients)
	if c.MinClients > 0 && n < c.MinClients {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("OpenVPN: %d bağlı istemci (en az %d)", n, c.MinClients)}
	}
	if c.MaxClients > 0 && n > c.MaxClients {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("OpenVPN: %d bağlı istemci (en çok %d)", n, c.MaxClients)}
	}
	have := map[string]bool{}
	for _, cn := range st.clients {
		have[cn] = true
	}
	var missing []string
	for _, want := range ovpnNames(c.Clients) {
		if !have[want] {
			missing = append(missing, want)
		}
	}
	if len(missing) > 0 {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("OpenVPN: bağlı olmayan istemci: %s", strings.Join(missing, ", "))}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("OpenVPN sunucusu: %d bağlı istemci", n)}
}
