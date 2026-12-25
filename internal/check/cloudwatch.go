package check

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS CloudWatch alarm durumu izleyicisi. Sorgu API'si
// (GET https://monitoring.{bölge}.amazonaws.com/?Action=DescribeAlarms
// &Version=2010-08-01&AlarmNames.member.N=… ya da AlarmNamePrefix=…) AWS
// imza sürümü 4 ile (hizmet monitoring) imzalanır; yanıt XML. Ölçüm ve
// bileşik alarmlar birlikte okunur. ALARM durumundaki her alarm izleyiciyi
// düşürür (ilk 3 ad + StateReason iletide); INSUFFICIENT_DATA
// insufficient_down açıkken düşer, değilse iletide yazılır. Adı verilen ama
// bulunamayan alarm da düşürür. Alarm: ad listesi (satır ya da virgülle,
// en çok 100), önek ya da konsol adresi (…/cloudwatch/home?region=x
// #alarmsV2:alarm/ad). Yalnız okunur (cloudwatch:DescribeAlarms izni yeter);
// yönlendirme izlenmez.

const cwMaxAlarms = 100

type CloudWatchConfig struct {
	Alarms           string `json:"alarms,omitempty"` // satır başına bir ad
	Prefix           string `json:"prefix,omitempty"`
	Region           string `json:"region"`
	AccessKey        string `json:"access_key"`
	SecretKey        string `json:"secret_key"`
	SessionToken     string `json:"session_token,omitempty"`
	InsufficientDown bool   `json:"insufficient_down"`
	APIURL           string `json:"api_url,omitempty"`
	IgnoreTLS        bool   `json:"ignore_tls"`
}

type cloudWatchChecker struct{}

func init() { Register("aws_cloudwatch", cloudWatchChecker{}) }

// cwFromURL konsol adresinden alarm adını ve bölgeyi ayıklar
// (#alarmsV2:alarm/<ad>).
func cwFromURL(s string) (name, region string, ok bool) {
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
	i := strings.Index(f, "alarm/")
	if i < 0 {
		return "", "", false
	}
	f = f[i+len("alarm/"):]
	if j := strings.IndexAny(f, "?&"); j >= 0 {
		f = f[:j]
	}
	if n, err := url.PathUnescape(f); err == nil {
		f = n
	}
	f = strings.TrimSpace(f)
	return f, region, f != ""
}

func cwEndpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://monitoring." + region + ".amazonaws.com.cn"
	}
	return "https://monitoring." + region + ".amazonaws.com"
}

func cwNameOK(s string) bool {
	if s == "" || len([]rune(s)) > 255 {
		return false
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

const cwAlarmMsg = "CloudWatch alarm adı geçersiz (1-255 karakter, denetim karakteri yok)"

func (cloudWatchChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CloudWatchConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	var names []string
	seen := map[string]bool{}
	{
		for _, p := range strings.FieldsFunc(c.Alarms, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' }) {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			if strings.Contains(p, "://") {
				n, r, ok := cwFromURL(p)
				if !ok {
					return nil, invalid("CloudWatch konsol adresinden alarm adı alınamadı (…#alarmsV2:alarm/<ad>)")
				}
				p = n
				if strings.TrimSpace(c.Region) == "" {
					c.Region = r
				}
			}
			if !cwNameOK(p) {
				return nil, invalid(cwAlarmMsg)
			}
			if !seen[p] {
				seen[p] = true
				names = append(names, p)
			}
		}
	}
	if len(names) > cwMaxAlarms {
		return nil, invalid("En çok %d alarm adı yazılabilir", cwMaxAlarms)
	}
	c.Alarms = strings.Join(names, "\n")
	c.Prefix = strings.TrimSpace(c.Prefix)
	if c.Prefix != "" && !cwNameOK(c.Prefix) {
		return nil, invalid("CloudWatch alarm öneki geçersiz (1-255 karakter, denetim karakteri yok)")
	}
	if c.Alarms == "" && c.Prefix == "" {
		return nil, invalid("Alarm adı ya da alarm öneki gerekli")
	}
	if c.Alarms != "" && c.Prefix != "" {
		return nil, invalid("Alarm adı ve alarm öneki birlikte kullanılamaz")
	}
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
			return nil, invalid("CloudWatch uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

// cwNames kayıtlı (Normalize edilmiş) ad listesini döndürür.
func cwNames(c CloudWatchConfig) []string {
	if c.Alarms == "" {
		return nil
	}
	return strings.Split(c.Alarms, "\n")
}

func (cloudWatchChecker) Target(raw json.RawMessage) string {
	var c CloudWatchConfig
	json.Unmarshal(raw, &c)
	names := cwNames(c)
	switch {
	case c.Prefix != "":
		return c.Prefix + "* (" + c.Region + ")"
	case len(names) == 1:
		return names[0] + " (" + c.Region + ")"
	case len(names) > 1:
		return names[0] + " +" + strconv.Itoa(len(names)-1) + " (" + c.Region + ")"
	}
	return c.Region
}

type cwAlarm struct {
	AlarmName   string `xml:"AlarmName"`
	StateValue  string `xml:"StateValue"`
	StateReason string `xml:"StateReason"`
}

// cwList ilk 3 alarmı (varsa nedenleriyle) ve kalan sayısını yazar.
func cwList(as []cwAlarm, reason bool) string {
	var parts []string
	for i, a := range as {
		if i == 3 {
			parts = append(parts, fmt.Sprintf("+%d", len(as)-3))
			break
		}
		p := a.AlarmName
		if why := cfnReason(a.StateReason); reason && why != "" {
			p += " (" + why + ")"
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, "; ")
}

// cloudWatchVerdict alarm durumlarını değerlendirir (saf).
func cloudWatchVerdict(alarms []cwAlarm, c CloudWatchConfig) (bool, string) {
	var missing []string
	names := cwNames(c)
	if len(names) > 0 {
		have := map[string]bool{}
		for _, a := range alarms {
			have[a.AlarmName] = true
		}
		for _, n := range names {
			if !have[n] {
				missing = append(missing, n)
			}
		}
	}
	if len(alarms) == 0 {
		if c.Prefix != "" {
			return false, fmt.Sprintf("CloudWatch: %s önekiyle başlayan alarm %s bölgesinde yok", c.Prefix, c.Region)
		}
		return false, fmt.Sprintf("CloudWatch: alarm %s bölgesinde bulunamadı: %s", c.Region, strings.Join(names, ", "))
	}
	var bad, insuf []cwAlarm
	for _, a := range alarms {
		switch a.StateValue {
		case "ALARM":
			bad = append(bad, a)
		case "INSUFFICIENT_DATA":
			insuf = append(insuf, a)
		}
	}
	switch {
	case len(bad) > 0:
		return false, fmt.Sprintf("CloudWatch: %d/%d alarm ALARM durumunda: %s", len(bad), len(alarms), cwList(bad, true))
	case len(missing) > 0:
		return false, fmt.Sprintf("CloudWatch: alarm %s bölgesinde bulunamadı: %s", c.Region, strings.Join(missing, ", "))
	case len(insuf) > 0 && c.InsufficientDown:
		return false, fmt.Sprintf("CloudWatch: %d/%d alarmda yeterli veri yok (INSUFFICIENT_DATA): %s", len(insuf), len(alarms), cwList(insuf, true))
	case len(insuf) > 0:
		return true, fmt.Sprintf("CloudWatch: %d alarm OK, %d alarmda yeterli veri yok: %s", len(alarms)-len(insuf), len(insuf), cwList(insuf, false))
	}
	if len(alarms) == 1 {
		return true, fmt.Sprintf("CloudWatch: %s OK", alarms[0].AlarmName)
	}
	return true, fmt.Sprintf("CloudWatch: %d alarmın tümü OK", len(alarms))
}

// cwPages önekle aramada izlenen en çok sayfa (100'er alarm).
const cwPages = 5

func (cloudWatchChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CloudWatchConfig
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
		ep = cwEndpoint(c.Region)
	}
	var alarms []cwAlarm
	next := ""
	for page := 0; page < cwPages; page++ {
		q := url.Values{}
		q.Set("Action", "DescribeAlarms")
		q.Set("Version", "2010-08-01")
		q.Set("MaxRecords", "100")
		q.Set("AlarmTypes.member.1", "MetricAlarm")
		q.Set("AlarmTypes.member.2", "CompositeAlarm")
		if c.Prefix != "" {
			q.Set("AlarmNamePrefix", c.Prefix)
		}
		for i, n := range cwNames(c) {
			q.Set("AlarmNames.member."+strconv.Itoa(i+1), n)
		}
		if next != "" {
			q.Set("NextToken", next)
		}
		// Query API isteği POST form gövdesiyle gider (SDK'ların yolu); GET + sorgu dizesini
		// her uyumlu uç kabul etmiyor (moto 5.2.7: 404).
		body := []byte(q.Encode())
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
		awsSignV4(req, body, c.Region, "monitoring", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
		resp, err := client.Do(req)
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return res(false, fmt.Sprintf("CloudWatch yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
		}
		if resp.StatusCode != http.StatusOK {
			var e struct {
				Code string `xml:"Error>Code"`
			}
			xml.Unmarshal(b, &e)
			typ := e.Code
			switch {
			case typ == "InvalidClientTokenId", typ == "SignatureDoesNotMatch", typ == "IncompleteSignature", typ == "ExpiredToken",
				typ == "UnrecognizedClientException", typ == "InvalidSignatureException", typ == "ExpiredTokenException":
				return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
			case typ == "AccessDenied", typ == "AccessDeniedException", typ == "UnauthorizedOperation",
				typ == "" && resp.StatusCode == http.StatusForbidden:
				return res(false, "AWS erişim reddi: kimlikte cloudwatch:DescribeAlarms izni olmalı")
			case typ == "Throttling", typ == "ThrottlingException", typ == "RequestLimitExceeded", resp.StatusCode == http.StatusTooManyRequests:
				return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
			}
			return res(false, fmt.Sprintf("Yanıt CloudWatch API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
		}
		var out struct {
			XMLName xml.Name `xml:"DescribeAlarmsResponse"`
			Result  *struct {
				Metric    []cwAlarm `xml:"MetricAlarms>member"`
				Composite []cwAlarm `xml:"CompositeAlarms>member"`
				NextToken string    `xml:"NextToken"`
			} `xml:"DescribeAlarmsResult"`
		}
		if xml.Unmarshal(b, &out) != nil || out.Result == nil {
			return res(false, fmt.Sprintf("Yanıt CloudWatch API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
		}
		alarms = append(alarms, out.Result.Metric...)
		alarms = append(alarms, out.Result.Composite...)
		next = strings.TrimSpace(out.Result.NextToken)
		if next == "" {
			break
		}
	}
	return res(cloudWatchVerdict(alarms, c))
}
