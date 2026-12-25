package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// AWS Backup iş sonucu izleyicisi.
// GET https://backup.{bölge}.amazonaws.com/backup-jobs/ (ListBackupJobs, AWS
// imza sürümü 4, hizmet backup) ile pencere içinde oluşturulan yedek işleri
// okunur. Her kaynağın biten en yeni işine bakılır: FAILED, ABORTED ya da
// EXPIRED ise çalışmıyor (StatusMessage iletide); PARTIAL seçimli; süren işler
// beklenmez. max_age_h verilirse son başarılı yedek o süreden eskiyse
// çalışmıyor. Kasa, kaynak türü ve kaynak ARN ile süzülebilir. Yalnız okunur
// (backup:ListBackupJobs izni yeter); yönlendirme izlenmez.

var (
	backupVaultRe   = regexp.MustCompile(`^[A-Za-z0-9_.-]{2,50}$`)
	backupResTypeRe = regexp.MustCompile(`^[A-Za-z0-9 ._-]{1,50}$`)
	backupArnRe     = regexp.MustCompile(`^arn:aws[a-z-]*:[a-z0-9-]+:[a-z0-9-]*:[0-9]*:\S+$`)
)

const (
	backupPageSize = 200
	backupMaxPages = 5
)

type AWSBackupConfig struct {
	Region       string `json:"region"`
	Vault        string `json:"vault,omitempty"`
	ResourceType string `json:"resource_type,omitempty"`
	ResourceARN  string `json:"resource_arn,omitempty"`
	AccessKey    string `json:"access_key"`
	SecretKey    string `json:"secret_key"`
	SessionToken string `json:"session_token,omitempty"`
	PartialDown  bool   `json:"partial_down"`
	MaxAgeH      int    `json:"max_age_h"`
	APIURL       string `json:"api_url,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type awsBackupChecker struct{}

func init() { Register("aws_backup", awsBackupChecker{}) }

// backupVaultFromRef kasa ARN'sinden (arn:aws:backup:{bölge}:{hesap}:backup-vault:{ad})
// ya da konsol adresinden (…/backup/home?region=x#/backupvaults/details/{ad})
// kasa adını ve bölgeyi ayıklar.
func backupVaultFromRef(s string) (name, region string, ok bool) {
	if strings.HasPrefix(s, "arn:") {
		p := strings.Split(s, ":")
		if len(p) != 7 || p[2] != "backup" || p[5] != "backup-vault" || !backupVaultRe.MatchString(p[6]) {
			return "", "", false
		}
		return p[6], p[3], true
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", "", false
	}
	frag := u.Fragment
	if i := strings.IndexByte(frag, '?'); i >= 0 {
		frag = frag[:i]
	}
	p := strings.Split(strings.Trim(frag, "/"), "/")
	if len(p) < 3 || p[0] != "backupvaults" || p[1] != "details" {
		return "", "", false
	}
	n, _ := url.PathUnescape(p[2])
	if !backupVaultRe.MatchString(n) {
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

func backupEndpoint(region string) string {
	if strings.HasPrefix(region, "cn-") {
		return "https://backup." + region + ".amazonaws.com.cn"
	}
	return "https://backup." + region + ".amazonaws.com"
}

func (awsBackupChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c AWSBackupConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Region = strings.ToLower(strings.TrimSpace(c.Region))
	c.Vault = strings.TrimSpace(c.Vault)
	if strings.HasPrefix(c.Vault, "arn:") || strings.Contains(c.Vault, "://") {
		n, r, ok := backupVaultFromRef(c.Vault)
		if !ok {
			return nil, invalid("Yedek kasası ARN ya da konsol adresinden alınamadı")
		}
		c.Vault = n
		if c.Region == "" {
			c.Region = r
		}
	}
	if c.Vault != "" && !backupVaultRe.MatchString(c.Vault) {
		return nil, invalid("Yedek kasası adı geçersiz (2-50 harf, rakam, tire, alt çizgi ya da nokta)")
	}
	c.ResourceARN = strings.TrimSpace(c.ResourceARN)
	if c.ResourceARN != "" {
		if len(c.ResourceARN) > 1600 || !backupArnRe.MatchString(c.ResourceARN) {
			return nil, invalid("Kaynak ARN geçersiz (arn:aws:… ile başlamalı)")
		}
		if p := strings.Split(c.ResourceARN, ":"); c.Region == "" && awsRegionRe.MatchString(p[3]) {
			c.Region = p[3]
		}
	}
	c.ResourceType = strings.TrimSpace(c.ResourceType)
	if c.ResourceType != "" && !backupResTypeRe.MatchString(c.ResourceType) {
		return nil, invalid("Kaynak türü geçersiz (ör. EC2, RDS, EBS, S3, DynamoDB)")
	}
	if !awsRegionRe.MatchString(c.Region) {
		return nil, invalid("AWS bölgesi geçersiz (ör. eu-central-1)")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("Son başarılı yedek süresi 0 ile 8760 saat arasında olmalı")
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
			return nil, invalid("AWS Backup uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (awsBackupChecker) Target(raw json.RawMessage) string {
	var c AWSBackupConfig
	json.Unmarshal(raw, &c)
	if sc := backupScope(c); sc != c.Region {
		return sc + " (" + c.Region + ")"
	}
	return c.Region
}

// backupScope iletide kullanılacak kısa kapsam adını verir.
func backupScope(c AWSBackupConfig) string {
	switch {
	case c.ResourceARN != "":
		return backupResName(c.ResourceARN)
	case c.Vault != "" && c.ResourceType != "":
		return c.Vault + "/" + c.ResourceType
	case c.Vault != "":
		return c.Vault
	case c.ResourceType != "":
		return c.ResourceType
	}
	return c.Region
}

// backupResName ARN'nin son parçasını (kaynak adı ya da kimliği) verir.
func backupResName(arn string) string {
	if i := strings.LastIndexAny(arn, ":/"); i >= 0 && i < len(arn)-1 {
		return arn[i+1:]
	}
	return arn
}

type backupJob struct {
	BackupJobID     string  `json:"BackupJobId"`
	BackupVaultName string  `json:"BackupVaultName"`
	ResourceArn     string  `json:"ResourceArn"`
	ResourceName    string  `json:"ResourceName"`
	ResourceType    string  `json:"ResourceType"`
	State           string  `json:"State"`
	StatusMessage   string  `json:"StatusMessage"`
	CreationDate    awsTime `json:"CreationDate"`
	CompletionDate  awsTime `json:"CompletionDate"`
}

func (j backupJob) when() time.Time {
	if !j.CompletionDate.T.IsZero() {
		return j.CompletionDate.T
	}
	return j.CreationDate.T
}

func (j backupJob) name() string {
	if j.ResourceName != "" {
		return j.ResourceName
	}
	if j.ResourceArn != "" {
		return backupResName(j.ResourceArn)
	}
	return j.BackupJobID
}

// backupVerdict işleri değerlendirir (saf). Her kaynağın biten en yeni işi sayılır.
func backupVerdict(jobs []backupJob, c AWSBackupConfig, now time.Time) (bool, string) {
	scope := backupScope(c)
	sort.SliceStable(jobs, func(a, b int) bool { return jobs[a].when().After(jobs[b].when()) })
	seen := map[string]bool{}
	var bad, partial []backupJob
	var lastOK time.Time
	done := 0
	for _, j := range jobs {
		st := strings.ToUpper(j.State)
		switch st {
		case "COMPLETED", "FAILED", "ABORTED", "EXPIRED", "PARTIAL":
		default:
			continue
		}
		if st == "COMPLETED" && j.when().After(lastOK) {
			lastOK = j.when()
		}
		key := j.ResourceArn
		if key == "" {
			key = j.BackupJobID
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		done++
		switch st {
		case "FAILED", "ABORTED", "EXPIRED":
			bad = append(bad, j)
		case "PARTIAL":
			partial = append(partial, j)
		}
	}
	if c.PartialDown {
		bad = append(bad, partial...)
		partial = nil
	}
	if len(bad) > 0 {
		j := bad[0]
		age := now.Sub(j.when())
		why := cpFirstLine(j.StatusMessage)
		switch {
		case len(bad) > 1 && why != "":
			return false, fmt.Sprintf("AWS Backup: %s yedeği %s, %s önce: %s (+%d kaynak daha)", j.name(), j.State, ghAgo(age), why, len(bad)-1)
		case len(bad) > 1:
			return false, fmt.Sprintf("AWS Backup: %s yedeği %s, %s önce (+%d kaynak daha)", j.name(), j.State, ghAgo(age), len(bad)-1)
		case why != "":
			return false, fmt.Sprintf("AWS Backup: %s yedeği %s, %s önce: %s", j.name(), j.State, ghAgo(age), why)
		}
		return false, fmt.Sprintf("AWS Backup: %s yedeği %s, %s önce", j.name(), j.State, ghAgo(age))
	}
	if c.MaxAgeH > 0 {
		if lastOK.IsZero() {
			return false, fmt.Sprintf("AWS Backup: %s için son %d sa içinde başarılı yedek yok", scope, c.MaxAgeH)
		}
		if age := now.Sub(lastOK); age > time.Duration(c.MaxAgeH)*time.Hour {
			return false, fmt.Sprintf("AWS Backup: %s son başarılı yedek %s önce, en fazla %d sa olmalı", scope, ghAgo(age), c.MaxAgeH)
		}
	}
	if done == 0 {
		return false, fmt.Sprintf("AWS Backup: %s için biten yedek işi yok", scope)
	}
	if len(partial) > 0 {
		return true, fmt.Sprintf("AWS Backup: %d kaynağın yedeği başarılı, %s yedeği kısmen tamamlandı (PARTIAL)", done-len(partial), partial[0].name())
	}
	return true, fmt.Sprintf("AWS Backup: %d kaynağın son yedeği başarılı, en yenisi %s önce", done, ghAgo(now.Sub(lastOK)))
}

// backupLookback ListBackupJobs için byCreatedAfter penceresi.
func backupLookback(c AWSBackupConfig) time.Duration {
	d := 7 * 24 * time.Hour
	if w := time.Duration(c.MaxAgeH+24) * time.Hour; c.MaxAgeH > 0 && w > d {
		d = w
	}
	if d > 90*24*time.Hour {
		d = 90 * 24 * time.Hour
	}
	return d
}

func (awsBackupChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c AWSBackupConfig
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
		ep = backupEndpoint(c.Region)
	}
	now := time.Now()
	var jobs []backupJob
	next := ""
	for page := 0; page < backupMaxPages; page++ {
		q := url.Values{}
		q.Set("maxResults", strconv.Itoa(backupPageSize))
		q.Set("createdAfter", now.Add(-backupLookback(c)).UTC().Format(time.RFC3339))
		if c.Vault != "" {
			q.Set("backupVaultName", c.Vault)
		}
		if c.ResourceType != "" {
			q.Set("resourceType", c.ResourceType)
		}
		if c.ResourceARN != "" {
			q.Set("resourceArn", c.ResourceARN)
		}
		if next != "" {
			q.Set("nextToken", next)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep+"/backup-jobs/?"+strings.ReplaceAll(q.Encode(), "+", "%20"), nil)
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		req.Header.Set("Accept", "application/json")
		awsSignV4(req, nil, c.Region, "backup", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
		resp, err := client.Do(req)
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			return res(false, fmt.Sprintf("AWS Backup yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
		}
		if resp.StatusCode != http.StatusOK {
			typ := resp.Header.Get("X-Amzn-Errortype")
			if typ == "" {
				var e struct {
					Type string `json:"__type"`
					Code string `json:"Code"`
				}
				json.Unmarshal(b, &e)
				typ = e.Type
				if typ == "" {
					typ = e.Code
				}
			}
			if i := strings.IndexByte(typ, ':'); i >= 0 {
				typ = typ[:i]
			}
			if i := strings.LastIndex(typ, "#"); i >= 0 {
				typ = typ[i+1:]
			}
			switch {
			case typ == "ResourceNotFoundException":
				if c.Vault == "" && c.ResourceType == "" && c.ResourceARN == "" {
					return res(false, fmt.Sprintf("AWS Backup: %s bölgesinde iş listesi bulunamadı", c.Region))
				}
				return res(false, fmt.Sprintf("AWS Backup: %s %s bölgesinde bulunamadı", backupScope(c), c.Region))
			case typ == "" && resp.StatusCode == http.StatusNotFound:
				// ListBackupJobs liste ucudur: hata türsüz 404 yanlış uç noktadır (SAĞLAM-81).
				return res(false, "AWS Backup API ucu bulunamadı (HTTP 404): bölgeyi ve uç noktayı denetleyin")
			case typ == "UnrecognizedClientException", typ == "InvalidSignatureException", typ == "SignatureDoesNotMatch", typ == "IncompleteSignatureException",
				typ == "ExpiredTokenException", typ == "InvalidClientTokenId":
				return res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
			case typ == "AccessDeniedException" || (typ == "" && resp.StatusCode == http.StatusForbidden):
				return res(false, "AWS erişim reddi: kimlikte backup:ListBackupJobs izni olmalı")
			case typ == "TooManyRequestsException", typ == "ThrottlingException", resp.StatusCode == http.StatusTooManyRequests:
				return res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
			}
			return res(false, fmt.Sprintf("Yanıt AWS Backup API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
		}
		var out struct {
			BackupJobs *[]backupJob `json:"BackupJobs"`
			NextToken  string       `json:"NextToken"`
		}
		if json.Unmarshal(b, &out) != nil || out.BackupJobs == nil {
			return res(false, fmt.Sprintf("Yanıt AWS Backup API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
		}
		jobs = append(jobs, *out.BackupJobs...)
		if out.NextToken == "" {
			break
		}
		next = out.NextToken
	}
	up, m := backupVerdict(jobs, c, now)
	return res(up, m)
}
