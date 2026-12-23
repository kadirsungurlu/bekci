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
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Amazon EFS dosya sistemi durumu izleyicisi. Dosya sistemi
// GET /2015-02-01/file-systems?FileSystemId=… (REST JSON, AWS imza sürümü 4,
// hizmet elasticfilesystem) ile okunur. LifeCycleState available başarılı;
// creating ve updating beklenir (transient_max_min verilirse bundan uzun süren
// durum düşürür); error, deleting ve deleted düşürür. Ardından
// GET /2015-02-01/mount-targets?FileSystemId=… ile bağlama noktaları okunur:
// error durumundaki bağlama noktası düşürür (kullanılabilirlik bölgesi ve
// alt ağ iletide), deleting/deleted iletide not olarak geçer, hiç bağlama
// noktası yoksa iletide belirtilir (min_mount_targets verilirse düşürür).
// Dosya sistemi: fs-… kimliği + bölge, ARN
// (arn:aws:elasticfilesystem:<bölge>:<hesap>:file-system/fs-…) ya da konsol
// adresi. Yalnız okunur (elasticfilesystem:DescribeFileSystems,
// DescribeMountTargets); yönlendirme izlenmez.

var efsARNRe = regexp.MustCompile(`^arn:aws[a-z-]*:elasticfilesystem:([a-z]{2}(?:-[a-z]+)+-[0-9]{1,2}):[0-9]{12}:file-system/(fs-[0-9a-f]{8,17})$`)

type EFSConfig struct {
	FileSystem      string `json:"file_system"`
	Region          string `json:"region"`
	AccessKey       string `json:"access_key"`
	SecretKey       string `json:"secret_key"`
	SessionToken    string `json:"session_token,omitempty"`
	MinMountTargets int    `json:"min_mount_targets,omitempty"`
	TransientMaxMin int    `json:"transient_max_min,omitempty"`
	APIURL          string `json:"api_url,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type efsChecker struct{}

func init() { Register("aws_efs", efsChecker{}) }

// efsRef dosya sistemi kimliğini ve (varsa) bölgeyi döndürür.
func efsRef(s string) (id, region string, ok bool) {
	if strings.HasPrefix(s, "arn:") {
		m := efsARNRe.FindStringSubmatch(s)
		if m == nil {
			return "", "", false
		}
		return m[2], m[1], true
	}
	return fsxRef(s)
}

func (efsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c EFSConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.FileSystem = strings.TrimSpace(c.FileSystem)
	if c.FileSystem == "" {
		return nil, invalid("EFS dosya sistemi kimliği gerekli")
	}
	id, region, ok := efsRef(c.FileSystem)
	if !ok {
		return nil, invalid("EFS dosya sistemi kimliği, ARN ya da konsol adresinden alınamadı (ör. fs-0123456789abcdef0)")
	}
	c.FileSystem = id
	c.Region = strings.ToLower(strings.TrimSpace(c.Region))
	if c.Region == "" {
		c.Region = region
	}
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
	if c.MinMountTargets < 0 || c.MinMountTargets > 50 {
		return nil, invalid("En az bağlama noktası 0 ile 50 arasında olmalı")
	}
	if c.TransientMaxMin < 0 || c.TransientMaxMin > 10080 {
		return nil, invalid("Geçici durum sınırı 0 ile 10080 dakika arasında olmalı")
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL != "" {
		u, err := url.Parse(c.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return nil, invalid("EFS uç noktası http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
		}
	}
	return encode(c), nil
}

func (efsChecker) Target(raw json.RawMessage) string {
	var c EFSConfig
	json.Unmarshal(raw, &c)
	return "EFS " + c.FileSystem + " (" + c.Region + ")"
}

type efsFileSystem struct {
	FileSystemId         string `json:"FileSystemId"`
	Name                 string `json:"Name"`
	LifeCycleState       string `json:"LifeCycleState"`
	NumberOfMountTargets *int   `json:"NumberOfMountTargets"`
}

type efsMountTarget struct {
	MountTargetId        string `json:"MountTargetId"`
	LifeCycleState       string `json:"LifeCycleState"`
	AvailabilityZoneName string `json:"AvailabilityZoneName"`
	SubnetId             string `json:"SubnetId"`
}

// efsTransient beklenen geçici durumlar.
var efsTransient = map[string]string{
	"creating": "oluşturuluyor",
	"updating": "güncelleniyor",
}

func efsMTName(m efsMountTarget) string {
	n := smReason(m.MountTargetId)
	var ex []string
	if z := smReason(m.AvailabilityZoneName); z != "" {
		ex = append(ex, z)
	}
	if s := smReason(m.SubnetId); s != "" {
		ex = append(ex, s)
	}
	if len(ex) > 0 {
		n += " (" + strings.Join(ex, ", ") + ")"
	}
	return n
}

// efsVerdict dosya sistemi ve bağlama noktası durumunu değerlendirir (saf).
// mts nil ise bağlama noktaları okunmamıştır. since: geçici durumun ilk
// görülme anı (sıfır = bilinmiyor).
func efsVerdict(f efsFileSystem, mts []efsMountTarget, c EFSConfig, since, now time.Time) (bool, string) {
	name := c.FileSystem
	if n := smReason(f.Name); n != "" {
		name = n + " (" + c.FileSystem + ")"
	}
	st := strings.ToLower(strings.TrimSpace(f.LifeCycleState))
	if st != "available" {
		if efsTransient[st] != "" {
			if c.TransientMaxMin > 0 && !since.IsZero() {
				if d := now.Sub(since); d >= time.Duration(c.TransientMaxMin)*time.Minute {
					return false, fmt.Sprintf("EFS: %s dosya sistemi %d dakikadır %s durumunda (%s)", name, int(d.Minutes()), st, efsTransient[st])
				}
			}
			return true, fmt.Sprintf("EFS: %s dosya sistemi %s (%s), bekleniyor", name, efsTransient[st], st)
		}
		return false, fmt.Sprintf("EFS: %s dosya sistemi %s durumunda", name, st)
	}
	var bad, gone []string
	ok := 0
	for _, m := range mts {
		switch strings.ToLower(strings.TrimSpace(m.LifeCycleState)) {
		case "error":
			bad = append(bad, efsMTName(m))
		case "deleting", "deleted":
			gone = append(gone, efsMTName(m))
		default:
			ok++
		}
	}
	sort.Strings(bad)
	if len(bad) > 0 {
		return false, fmt.Sprintf("EFS: %s dosya sisteminin %d bağlama noktası hata durumunda: %s", name, len(bad), strings.Join(bad, ", "))
	}
	if c.MinMountTargets > 0 && ok < c.MinMountTargets {
		return false, fmt.Sprintf("EFS: %s dosya sisteminde %d bağlama noktası var, en az %d gerekli", name, ok, c.MinMountTargets)
	}
	if ok == 0 {
		return true, fmt.Sprintf("EFS: %s dosya sistemi kullanılabilir, bağlama noktası yok", name)
	}
	if len(gone) > 0 {
		return true, fmt.Sprintf("EFS: %s dosya sistemi kullanılabilir, %d bağlama noktası (%d siliniyor)", name, ok, len(gone))
	}
	return true, fmt.Sprintf("EFS: %s dosya sistemi kullanılabilir, %d bağlama noktası", name, ok)
}

var efsSince = &mskClock{m: map[string]mskSeen{}}

func (efsChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c EFSConfig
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
	if !fsxIDRe.MatchString(c.FileSystem) || !awsRegionRe.MatchString(c.Region) {
		return res(false, "EFS dosya sistemi kimliği geçersiz")
	}
	ep := c.APIURL
	if ep == "" {
		ep = "https://elasticfilesystem." + c.Region + ".amazonaws.com"
	}
	notFound := fmt.Sprintf("EFS: %s dosya sistemi %s bölgesinde bulunamadı", c.FileSystem, c.Region)
	foreign := func(code int) Result {
		return res(false, fmt.Sprintf("Yanıt EFS API'si gibi görünmüyor (HTTP %d)", code))
	}
	// get çağrıyı yapar; hata durumunda dolu Result döner.
	get := func(path string, out any) *Result {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep+path+"?FileSystemId="+url.QueryEscape(c.FileSystem), nil)
		if err != nil {
			r := res(false, describeErr(ctx, err))
			return &r
		}
		awsSignV4(req, nil, c.Region, "elasticfilesystem", c.AccessKey, c.SecretKey, c.SessionToken, time.Now())
		resp, err := client.Do(req)
		if err != nil {
			r := res(false, describeErr(ctx, err))
			return &r
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			r := res(false, fmt.Sprintf("EFS yönlendirme döndürdü (HTTP %d): uç noktayı denetleyin", resp.StatusCode))
			return &r
		}
		if resp.StatusCode != http.StatusOK {
			typ := sfnErrType(resp, b)
			if typ == "" {
				var e struct {
					ErrorCode string `json:"ErrorCode"`
				}
				json.Unmarshal(b, &e)
				typ = e.ErrorCode
			}
			var r Result
			switch typ {
			case "FileSystemNotFound", "ResourceNotFoundException":
				r = res(false, notFound)
			case "UnrecognizedClientException", "InvalidSignatureException", "SignatureDoesNotMatch", "IncompleteSignature", "IncompleteSignatureException", "ExpiredTokenException", "InvalidClientTokenId", "MissingAuthenticationToken":
				r = res(false, fmt.Sprintf("AWS kimlik bilgisi reddedildi (%s): erişim anahtarını, gizli anahtarı ve oturum belirtecini denetleyin", typ))
			case "AccessDeniedException":
				r = res(false, "AWS erişim reddi: kimlikte elasticfilesystem:DescribeFileSystems ve DescribeMountTargets izinleri olmalı")
			case "ThrottlingException", "RequestLimitExceeded", "LimitExceededException":
				r = res(false, "AWS istek sınırı aşıldı: denetim aralığını artırın")
			default:
				r = foreign(resp.StatusCode)
			}
			return &r
		}
		if json.Unmarshal(b, out) != nil {
			r := foreign(resp.StatusCode)
			return &r
		}
		return nil
	}
	var fsOut struct {
		FileSystems *[]efsFileSystem `json:"FileSystems"`
	}
	if r := get("/2015-02-01/file-systems", &fsOut); r != nil {
		return *r
	}
	if fsOut.FileSystems == nil {
		return foreign(http.StatusOK)
	}
	var fs *efsFileSystem
	for i := range *fsOut.FileSystems {
		if (*fsOut.FileSystems)[i].FileSystemId == c.FileSystem {
			fs = &(*fsOut.FileSystems)[i]
			break
		}
	}
	if fs == nil {
		return res(false, notFound)
	}
	st := strings.ToLower(strings.TrimSpace(fs.LifeCycleState))
	if st == "" {
		return foreign(http.StatusOK)
	}
	var mts []efsMountTarget
	if st == "available" && (fs.NumberOfMountTargets == nil || *fs.NumberOfMountTargets > 0) {
		var mtOut struct {
			MountTargets *[]efsMountTarget `json:"MountTargets"`
		}
		if r := get("/2015-02-01/mount-targets", &mtOut); r != nil {
			return *r
		}
		if mtOut.MountTargets == nil {
			return foreign(http.StatusOK)
		}
		mts = *mtOut.MountTargets
	}
	now := time.Now()
	since := efsSince.mark(c.Region+"/"+c.FileSystem, st, efsTransient[st] != "", now)
	return res(efsVerdict(*fs, mts, c, since, now))
}
