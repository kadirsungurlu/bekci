package check

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS DynamoDB tablo durumu izleyicisi. Tablo DynamoDB_20120810.DescribeTable
// (JSON 1.0 POST, AWS imza sürümü 4, hizmet dynamodb) ile okunur. ACTIVE
// başarılı; CREATING ve UPDATING beklenir; DELETING, ARCHIVING, ARCHIVED ve
// INACCESSIBLE_ENCRYPTION_CREDENTIALS düşürür (ArchivalReason iletide).
// Küresel tablo kopyalarından CREATION_FAILED, REGION_DISABLED ya da
// INACCESSIBLE_ENCRYPTION_CREDENTIALS durumundaki varsa düşer. Oluşturulan
// küresel ikincil dizin (GSI) iletide yazılır. pitr seçiliyse
// DescribeContinuousBackups ile zamana göre geri yükleme (PITR) okunur, kapalıysa
// düşer. Tablo: ad, ARN (arn:aws:dynamodb:<bölge>:<hesap>:table/<ad>) ya da
// konsol adresi. Yalnız okunur (dynamodb:DescribeTable,
// dynamodb:DescribeContinuousBackups); yönlendirme izlenmez.

var ddbNameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,255}$`)

type DynamoDBConfig struct {
	Region       string `json:"region"`
	Table        string `json:"table"`
	PITR         bool   `json:"pitr,omitempty"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type dynamoDBChecker struct{}

func init() { Register("aws_dynamodb", dynamoDBChecker{}) }

// ddbFromRef ARN'den ya da konsol adresinden (…/dynamodbv2/home?region=x#table?name=<ad>
// ya da #item-explorer?table=<ad>) tablo adını ve bölgeyi ayıklar.
func ddbFromRef(s string) (name, region string, ok bool) {
	if strings.HasPrefix(s, "arn:") {
		p := strings.SplitN(s, ":", 6)
		if len(p) != 6 || p[2] != "dynamodb" || !strings.HasPrefix(p[5], "table/") {
			return "", "", false
		}
		n := strings.SplitN(strings.TrimPrefix(p[5], "table/"), "/", 2)[0]
		if !ddbNameRe.MatchString(n) {
			return "", "", false
		}
		return n, p[3], true
	}
	u, err := url.Parse(s)
	if err != nil || !strings.Contains(u.Hostname(), "console.aws.amazon.com") {
		return "", "", false
	}
	f := u.Fragment
	q := ""
	if i := strings.IndexByte(f, '?'); i >= 0 {
		q = f[i+1:]
	}
	v, _ := url.ParseQuery(q)
	n := v.Get("name")
	if n == "" {
		n = v.Get("table")
	}
	if n == "" {
		n = u.Query().Get("table")
	}
	if !ddbNameRe.MatchString(n) {
		return "", "", false
	}
	region = u.Query().Get("region")
	if region == "" {
		if h := strings.SplitN(u.Hostname(), ".", 2); len(h) == 2 && strings.HasPrefix(h[1], "console.aws.amazon.com") && awsRegionRe.MatchString(h[0]) {
			region = h[0]
		}
	}
	return n, region, true
}

func (dynamoDBChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c DynamoDBConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Table = strings.TrimSpace(c.Table)
	if c.Table == "" {
		return nil, invalid("DynamoDB tablo adı gerekli")
	}
	if strings.HasPrefix(c.Table, "arn:") || strings.Contains(c.Table, "://") {
		n, r, ok := ddbFromRef(c.Table)
		if !ok {
			return nil, invalid("DynamoDB tablo ARN'si ya da konsol adresinden alınamadı")
		}
		c.Table = n
		if strings.TrimSpace(c.Region) == "" {
			c.Region = r
		}
	}
	if !ddbNameRe.MatchString(c.Table) {
		return nil, invalid("DynamoDB tablo adı geçersiz")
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
			return nil, invalid("DynamoDB uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (dynamoDBChecker) Target(raw json.RawMessage) string {
	var c DynamoDBConfig
	json.Unmarshal(raw, &c)
	return "DynamoDB " + c.Table + " (" + c.Region + ")"
}

type ddbTable struct {
	TableName       string `json:"TableName"`
	TableStatus     string `json:"TableStatus"`
	ArchivalSummary *struct {
		ArchivalReason string `json:"ArchivalReason"`
	} `json:"ArchivalSummary"`
	GlobalSecondaryIndexes []struct {
		IndexName   string `json:"IndexName"`
		IndexStatus string `json:"IndexStatus"`
	} `json:"GlobalSecondaryIndexes"`
	Replicas []struct {
		RegionName    string `json:"RegionName"`
		ReplicaStatus string `json:"ReplicaStatus"`
	} `json:"Replicas"`
}

// ddbVerdict tablo ayrıntısını değerlendirir (saf). pitr: nil = denetlenmedi.
func ddbVerdict(t ddbTable, pitr *bool) (bool, string) {
	name := t.TableName
	st := strings.ToUpper(strings.TrimSpace(t.TableStatus))
	switch st {
	case "ACTIVE":
	case "CREATING":
		return true, fmt.Sprintf("DynamoDB: %s tablosu oluşturuluyor, bekleniyor", name)
	case "UPDATING":
		return true, fmt.Sprintf("DynamoDB: %s tablosu güncelleniyor, bekleniyor", name)
	default:
		if t.ArchivalSummary != nil {
			if why := firstLine(strings.TrimSpace(t.ArchivalSummary.ArchivalReason)); why != "" {
				return false, fmt.Sprintf("DynamoDB: %s tablosu %s durumunda (%s)", name, st, why)
			}
		}
		return false, fmt.Sprintf("DynamoDB: %s tablosu %s durumunda", name, st)
	}
	for _, r := range t.Replicas {
		rs := strings.ToUpper(strings.TrimSpace(r.ReplicaStatus))
		if rs == "CREATION_FAILED" || rs == "REGION_DISABLED" || rs == "INACCESSIBLE_ENCRYPTION_CREDENTIALS" {
			return false, fmt.Sprintf("DynamoDB: %s tablosunun %s bölgesindeki kopyası %s durumunda", name, r.RegionName, rs)
		}
	}
	if pitr != nil && !*pitr {
		return false, fmt.Sprintf("DynamoDB: %s tablosunda zamana göre geri yükleme (PITR) kapalı", name)
	}
	n := len(t.GlobalSecondaryIndexes)
	for _, g := range t.GlobalSecondaryIndexes {
		if strings.EqualFold(g.IndexStatus, "CREATING") {
			return true, fmt.Sprintf("DynamoDB: %s tablosu etkin, %s dizini oluşturuluyor", name, g.IndexName)
		}
	}
	if pitr != nil {
		return true, fmt.Sprintf("DynamoDB: %s tablosu etkin, %d küresel dizin, PITR açık", name, n)
	}
	return true, fmt.Sprintf("DynamoDB: %s tablosu etkin, %d küresel dizin", name, n)
}

func (dynamoDBChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c DynamoDBConfig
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
		ep = "https://dynamodb." + c.Region + ".amazonaws.com"
		if strings.HasPrefix(c.Region, "cn-") {
			ep += ".cn"
		}
	}
	body, _ := json.Marshal(map[string]string{"TableName": c.Table})
	// call işlemi çağırır; bulunamazsa notFound=true, diğer hatalar ileti olur.
	call := func(op string, out any) (notFound bool, msg string) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep+"/", bytes.NewReader(body))
		if err != nil {
			return false, describeErr(ctx, err)
		}
		req.Header.Set("Content-Type", "application/x-amz-json-1.0")
		req.Header.Set("X-Amz-Target", "DynamoDB_20120810."+op)
		awsSignV4(req, body, c.Region, "dynamodb", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
		resp, err := client.Do(req)
		if err != nil {
			return false, describeErr(ctx, err)
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return false, fmt.Sprintf("DynamoDB yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode)
		}
		if resp.StatusCode != http.StatusOK {
			switch typ := sfnErrType(resp, b); typ {
			case "ResourceNotFoundException", "TableNotFoundException":
				return true, ""
			case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "IncompleteSignatureException", "ExpiredTokenException", "InvalidClientTokenId", "MissingAuthenticationToken":
				return false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ)
			case "AccessDeniedException":
				return false, "AWS erişim reddi: kimlikte dynamodb:DescribeTable (PITR için dynamodb:DescribeContinuousBackups) izni olmalı"
			case "ThrottlingException", "RequestLimitExceeded", "LimitExceededException":
				return false, "AWS istek sınırı aşıldı: denetim aralığını artırın"
			}
			return false, fmt.Sprintf("Yanıt DynamoDB API'si gibi görünmüyor (HTTP %d)", resp.StatusCode)
		}
		if json.Unmarshal(b, out) != nil {
			return false, fmt.Sprintf("Yanıt DynamoDB API'si gibi görünmüyor (HTTP %d)", resp.StatusCode)
		}
		return false, ""
	}
	var dt struct {
		Table *ddbTable `json:"Table"`
	}
	if nf, m := call("DescribeTable", &dt); nf {
		return res(false, fmt.Sprintf("DynamoDB: %s tablosu %s bölgesinde bulunamadı", c.Table, c.Region))
	} else if m != "" {
		return res(false, m)
	}
	if dt.Table == nil || dt.Table.TableStatus == "" {
		return res(false, "Yanıt DynamoDB API'si gibi görünmüyor (HTTP 200)")
	}
	if dt.Table.TableName == "" {
		dt.Table.TableName = c.Table
	}
	if !c.PITR || !strings.EqualFold(dt.Table.TableStatus, "ACTIVE") {
		return res(ddbVerdict(*dt.Table, nil))
	}
	var cb struct {
		Desc *struct {
			PITR *struct {
				Status string `json:"PointInTimeRecoveryStatus"`
			} `json:"PointInTimeRecoveryDescription"`
		} `json:"ContinuousBackupsDescription"`
	}
	if nf, m := call("DescribeContinuousBackups", &cb); nf {
		return res(false, fmt.Sprintf("DynamoDB: %s tablosu %s bölgesinde bulunamadı", c.Table, c.Region))
	} else if m != "" {
		return res(false, m)
	}
	if cb.Desc == nil {
		return res(false, "Yanıt DynamoDB API'si gibi görünmüyor (HTTP 200)")
	}
	on := cb.Desc.PITR != nil && strings.EqualFold(cb.Desc.PITR.Status, "ENABLED")
	return res(ddbVerdict(*dt.Table, &on))
}
