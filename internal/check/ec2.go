package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS EC2 örnek durum denetimleri izleyicisi. Sorgu API'si
// (GET https://ec2.{bölge}.amazonaws.com/?Action=DescribeInstanceStatus
// &Version=2016-11-15&IncludeAllInstances=true) AWS imza sürümü 4 ile
// (hizmet ec2) imzalanır; yanıt XML. Örnekler InstanceId.N ile istenir;
// liste boşsa bölgedeki tüm örnekler okunur (NextToken ile en çok 5 sayfa x
// 100). running dışındaki durumlar düşürür (pending beklenir; stopped/stopping
// stopped_ok açıkken başarılı sayılır). Sistem, örnek ya da bağlı EBS durum
// denetimi impaired ise düşürür; initializing ve insufficient-data beklenir.
// Zamanlanmış olaylar (ör. system-reboot, instance-retirement) bilgi olarak
// iletide yazılır; [Completed]/[Canceled] olaylar sayılmaz. Adı verilen ama
// bulunamayan örnek de düşürür. Örnek: kimlik (i-…), ARN
// (arn:aws:ec2:<bölge>:<hesap>:instance/i-…) ya da konsol adresi
// (…/ec2/home?region=x#InstanceDetails:instanceId=i-…). Yalnız okunur
// (ec2:DescribeInstanceStatus izni yeter); yönlendirme izlenmez.

const (
	ec2MaxInstances = 100
	ec2Pages        = 5
)

var ec2IDRe = regexp.MustCompile(`^i-([0-9a-f]{8}|[0-9a-f]{17})$`)

type EC2Config struct {
	Instances    string `json:"instances,omitempty"` // satır başına bir kimlik; boş = bölgedeki tümü
	Region       string `json:"region"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	StoppedOK    bool   `json:"stopped_ok"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type ec2Checker struct{}

func init() { Register("aws_ec2_status", ec2Checker{}) }

// ec2FromRef ARN ya da konsol adresinden örnek kimliğini ve bölgeyi ayıklar.
func ec2FromRef(s string) (id, region string, ok bool) {
	if strings.HasPrefix(s, "arn:") {
		p := strings.Split(s, ":")
		if len(p) != 6 || p[2] != "ec2" || !strings.HasPrefix(p[5], "instance/") {
			return "", "", false
		}
		id = strings.TrimPrefix(p[5], "instance/")
		return id, p[3], id != ""
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", "", false
	}
	if m := amplifyConsoleRe.FindStringSubmatch(strings.ToLower(u.Hostname())); m != nil {
		region = m[1]
	}
	if r := u.Query().Get("region"); r != "" {
		region = r
	}
	f := u.Fragment
	i := strings.Index(f, "instanceId=")
	if i < 0 {
		return "", "", false
	}
	f = f[i+len("instanceId="):]
	if j := strings.IndexAny(f, ";&?"); j >= 0 {
		f = f[:j]
	}
	f = strings.TrimSpace(f)
	return f, region, f != ""
}

func ec2Endpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://ec2." + region + ".amazonaws.com.cn"
	}
	return "https://ec2." + region + ".amazonaws.com"
}

func (ec2Checker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c EC2Config
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	var ids []string
	seen := map[string]bool{}
	for _, p := range strings.FieldsFunc(c.Instances, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' }) {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, "arn:") || strings.Contains(p, "://") {
			n, r, ok := ec2FromRef(p)
			if !ok {
				return nil, invalid("EC2 örnek kimliği ARN ya da konsol adresinden alınamadı (…#InstanceDetails:instanceId=i-…)")
			}
			p = n
			if strings.TrimSpace(c.Region) == "" {
				c.Region = r
			}
		}
		p = strings.ToLower(p)
		if !ec2IDRe.MatchString(p) {
			return nil, invalid("EC2 örnek kimliği geçersiz (i- ve 8 ya da 17 onaltılık karakter)")
		}
		if !seen[p] {
			seen[p] = true
			ids = append(ids, p)
		}
	}
	if len(ids) > ec2MaxInstances {
		return nil, invalid("En çok %d EC2 örneği yazılabilir", ec2MaxInstances)
	}
	c.Instances = strings.Join(ids, "\n")
	c.Region = strings.ToLower(strings.TrimSpace(c.Region))
	if !awsRegionRe.MatchString(c.Region) {
		return nil, invalid("AWS bölgesi geçersiz (ör. eu-central-1)")
	}
	c.AccessKey = strings.TrimSpace(c.AccessKey)
	if !awsAccessKeyRe.MatchString(c.AccessKey) {
		return nil, invalid("AWS erişim anahtarı geçersiz")
	}
	c.SecretKey = strings.TrimSpace(c.SecretKey)
	if c.SecretKey == "" {
		return nil, invalid("AWS gizli anahtarı gerekli")
	}
	if len(c.SecretKey) > 200 || strings.ContainsAny(c.SecretKey, " \t\r\n") {
		return nil, invalid("AWS gizli anahtarı geçersiz")
	}
	c.SessionToken = strings.TrimSpace(c.SessionToken)
	if len(c.SessionToken) > 4096 || strings.ContainsAny(c.SessionToken, " \t\r\n") {
		return nil, invalid("AWS oturum belirteci geçersiz")
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("EC2 uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func ec2IDs(c EC2Config) []string {
	if c.Instances == "" {
		return nil
	}
	return strings.Split(c.Instances, "\n")
}

func (ec2Checker) Target(raw json.RawMessage) string {
	var c EC2Config
	json.Unmarshal(raw, &c)
	ids := ec2IDs(c)
	switch len(ids) {
	case 0:
		return "EC2 (" + c.Region + ")"
	case 1:
		return ids[0] + " (" + c.Region + ")"
	}
	return ids[0] + " +" + strconv.Itoa(len(ids)-1) + " (" + c.Region + ")"
}

type ec2Event struct {
	Code        string `xml:"code"`
	Description string `xml:"description"`
	NotBefore   string `xml:"notBefore"`
}

type ec2Status struct {
	ID     string     `xml:"instanceId"`
	State  string     `xml:"instanceState>name"`
	System string     `xml:"systemStatus>status"`
	Inst   string     `xml:"instanceStatus>status"`
	EBS    string     `xml:"attachedEbsStatus>status"`
	Events []ec2Event `xml:"eventsSet>item"`
}

// ec2Problem örneğin sorununu döndürür: kind "down", "wait" ya da "" (sağlıklı).
func ec2Problem(x ec2Status, stoppedOK bool) (kind, why string) {
	switch x.State {
	case "running":
	case "pending":
		return "wait", "pending"
	case "stopped", "stopping":
		if stoppedOK {
			return "wait", x.State
		}
		return "down", x.State
	case "":
		return "down", "?"
	default: // shutting-down, terminated
		return "down", x.State
	}
	var bad, wait []string
	for _, s := range []struct{ name, v string }{{"system", x.System}, {"instance", x.Inst}, {"ebs", x.EBS}} {
		switch s.v {
		case "impaired":
			bad = append(bad, s.name+" impaired")
		case "initializing", "insufficient-data":
			wait = append(wait, s.name+" "+s.v)
		}
	}
	if len(bad) > 0 {
		return "down", strings.Join(bad, ", ")
	}
	if len(wait) > 0 {
		return "wait", strings.Join(wait, ", ")
	}
	return "", ""
}

// ec2Scheduled tamamlanmamış/iptal edilmemiş zamanlanmış olayları yazar.
func ec2Scheduled(insts []ec2Status) []string {
	var out []string
	for _, x := range insts {
		for _, e := range x.Events {
			d := strings.TrimSpace(e.Description)
			if strings.HasPrefix(d, "[Completed]") || strings.HasPrefix(d, "[Canceled]") || e.Code == "" {
				continue
			}
			s := x.ID + " " + e.Code
			if t, err := time.Parse(time.RFC3339, strings.TrimSpace(e.NotBefore)); err == nil {
				s += " " + t.UTC().Format("2006-01-02 15:04") + " UTC"
			}
			out = append(out, s)
		}
	}
	return out
}

func ec2Join(parts []string) string {
	if len(parts) > 3 {
		return strings.Join(parts[:3], "; ") + fmt.Sprintf("; +%d", len(parts)-3)
	}
	return strings.Join(parts, "; ")
}

// ec2Verdict örnek durumlarını değerlendirir (saf).
func ec2Verdict(insts []ec2Status, c EC2Config) (bool, string) {
	ids := ec2IDs(c)
	if len(insts) == 0 {
		if len(ids) == 0 {
			return false, fmt.Sprintf("EC2: %s bölgesinde örnek yok", c.Region)
		}
		return false, fmt.Sprintf("EC2: örnek %s bölgesinde bulunamadı: %s", c.Region, strings.Join(ids, ", "))
	}
	var missing []string
	if len(ids) > 0 {
		have := map[string]bool{}
		for _, x := range insts {
			have[x.ID] = true
		}
		for _, n := range ids {
			if !have[n] {
				missing = append(missing, n)
			}
		}
	}
	var bad, wait []string
	stopped := 0
	for _, x := range insts {
		switch k, why := ec2Problem(x, c.StoppedOK); k {
		case "down":
			bad = append(bad, x.ID+" ("+why+")")
		case "wait":
			wait = append(wait, x.ID+" ("+why+")")
			if why == "stopped" || why == "stopping" {
				stopped++
			}
		}
	}
	ev := ec2Join(ec2Scheduled(insts))
	switch {
	case len(bad) > 0 && ev != "":
		return false, fmt.Sprintf("EC2: %d/%d örnek sorunlu: %s; zamanlanmış olay: %s", len(bad), len(insts), ec2Join(bad), ev)
	case len(bad) > 0:
		return false, fmt.Sprintf("EC2: %d/%d örnek sorunlu: %s", len(bad), len(insts), ec2Join(bad))
	case len(missing) > 0:
		return false, fmt.Sprintf("EC2: örnek %s bölgesinde bulunamadı: %s", c.Region, strings.Join(missing, ", "))
	case len(wait) > 0 && ev != "":
		return true, fmt.Sprintf("EC2: %d örnek sağlıklı, %d örnek bekleniyor: %s; zamanlanmış olay: %s", len(insts)-len(wait), len(wait), ec2Join(wait), ev)
	case len(wait) > 0 && len(wait) == stopped:
		return true, fmt.Sprintf("EC2: %d örnek sağlıklı, %d örnek durdurulmuş (izinli): %s", len(insts)-len(wait), len(wait), ec2Join(wait))
	case len(wait) > 0:
		return true, fmt.Sprintf("EC2: %d örnek sağlıklı, %d örnek bekleniyor: %s", len(insts)-len(wait), len(wait), ec2Join(wait))
	case ev != "":
		return true, fmt.Sprintf("EC2: %d örnek sağlıklı; zamanlanmış olay: %s", len(insts), ev)
	case len(insts) == 1:
		return true, fmt.Sprintf("EC2: %s çalışıyor, durum denetimleri ok", insts[0].ID)
	}
	return true, fmt.Sprintf("EC2: %d örneğin tümü çalışıyor, durum denetimleri ok", len(insts))
}

func (ec2Checker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c EC2Config
	json.Unmarshal(raw, &c)
	client := &http.Client{
		Transport: &http.Transport{
			Proxy:             http.ProxyFromEnvironment,
			DialContext:       netguard.DialContext,
			DisableKeepAlives: true,
			TLSClientConfig:   &tls.Config{InsecureSkipVerify: c.IgnoreTLS},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	start := time.Now()
	res := func(up bool, m string) Result {
		return Result{Up: up, PingMs: time.Since(start).Milliseconds(), Message: m}
	}
	ep := c.APIURL
	if ep == "" {
		ep = ec2Endpoint(c.Region)
	}
	ids := ec2IDs(c)
	var insts []ec2Status
	token := ""
	for page := 0; page < ec2Pages; page++ {
		q := url.Values{}
		q.Set("Action", "DescribeInstanceStatus")
		q.Set("Version", "2016-11-15")
		q.Set("IncludeAllInstances", "true")
		if len(ids) > 0 {
			// MaxResults kimlik listesiyle birlikte kullanılamaz.
			for i, n := range ids {
				q.Set("InstanceId."+strconv.Itoa(i+1), n)
			}
		} else {
			q.Set("MaxResults", "100")
		}
		if token != "" {
			q.Set("NextToken", token)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep+"/?"+strings.ReplaceAll(q.Encode(), "+", "%20"), nil)
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		awsSignV4(req, nil, c.Region, "ec2", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
		resp, err := client.Do(req)
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return res(false, fmt.Sprintf("EC2 yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
		}
		if resp.StatusCode != http.StatusOK {
			var e struct {
				Code string `xml:"Errors>Error>Code"`
			}
			xml.Unmarshal(b, &e)
			typ := e.Code
			switch {
			case typ == "AuthFailure", typ == "InvalidClientTokenId", typ == "SignatureDoesNotMatch", typ == "IncompleteSignature",
				typ == "ExpiredToken", typ == "RequestExpired", typ == "AuthFailure.ServiceLinkedRoleCreationNotPermitted":
				return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
			case typ == "UnauthorizedOperation", typ == "AccessDenied", typ == "AccessDeniedException",
				typ == "" && resp.StatusCode == http.StatusForbidden:
				return res(false, "AWS erişim reddi: kimlikte ec2:DescribeInstanceStatus izni olmalı")
			case typ == "RequestLimitExceeded", typ == "Throttling", resp.StatusCode == http.StatusTooManyRequests:
				return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
			case typ == "InvalidInstanceID.NotFound", typ == "InvalidInstanceID.Malformed":
				return res(false, fmt.Sprintf("EC2: örnek %s bölgesinde bulunamadı: %s", c.Region, strings.Join(ids, ", ")))
			}
			return res(false, fmt.Sprintf("Yanıt EC2 API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
		}
		var out struct {
			XMLName xml.Name    `xml:"DescribeInstanceStatusResponse"`
			Set     []ec2Status `xml:"instanceStatusSet>item"`
			Next    string      `xml:"nextToken"`
		}
		if xml.Unmarshal(b, &out) != nil {
			return res(false, fmt.Sprintf("Yanıt EC2 API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
		}
		insts = append(insts, out.Set...)
		token = strings.TrimSpace(out.Next)
		if token == "" {
			break
		}
	}
	return res(ec2Verdict(insts, c))
}
