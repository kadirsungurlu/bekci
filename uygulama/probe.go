package uygulama

import (
	"context"
	"errors"
	"github.com/kadirsungurlu/bekci/internal/eklentiajan"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/kadirsungurlu/bekci/internal/agentupdate"
	"github.com/kadirsungurlu/bekci/internal/probe"
)

// runProbe "uptime probe" komutu: uzak kontrol noktası / sunucu ajanı modu.
// Veritabanı açılmaz; atanan monitörler ana sunucudan alınır, sonuçlar oraya
// gönderilir. Ana sunucu isterse bulunduğu sunucunun metrikleri (CPU, RAM,
// disk, ağ, sıcaklık, Docker konteynerleri) de gönderilir.
//
// Ortam değişkenleri:
//
//	PROBE_SERVER           ana sunucunun adresi, ör. https://bekci.alanadi.com
//	PROBE_TOKEN            arayüzde (Ayarlar → Kontrol noktaları) verilen token (upr_…)
//	MAX_CONCURRENT_CHECKS  aynı anda en fazla kontrol (varsayılan 20)
//	PROBE_ALLOW_INSECURE   "1" ise şifrelenmemiş http ana sunucuya izin verilir (önerilmez)
//	MESH_ADDR              kontrol noktaları arası bağlantı (mesh) TCP dinleme adresi
//	                       (varsayılan :7480; "-" ise dinlemez, yalnız dinleyen eşlere bağlanır)
//	ADDR                   sağlık kontrolü (/healthz) adresi (varsayılan :8080; "-" ise kapalı)
//	METRICS                "0" ise sunucu metrikleri hiç toplanmaz, ana sunucu istese de
//	HOST_PROC, HOST_SYS,   Docker içinde çalışırken host'un /proc, /sys, /etc ve kök
//	HOST_ETC, HOST_ROOT    dizinlerinin bağlandığı yerler (ör. /host/proc … /host).
//	                       Konteynerde HOST_PROC yoksa metrik toplanmaz (konteynerin
//	                       kendi değerleri yanıltır), ana sunucuya neden bildirilir.
//	DOCKER_HOST            Docker API adresi (varsayılan unix:///var/run/docker.sock);
//	                       erişilebilirse konteyner istatistikleri de gönderilir
//	PROBE_STATE_DIR        ajanın durum dizini (varsayılan program dizini): ana sunucunun
//	                       son bilinen IP'leri uptime.dns.json dosyasında saklanır; DNS
//	                       çözülemezse ajan bu IP'lerle bağlanmaya devam eder
//	PROBE_OOB_IFACE        OOB (ikinci hat) IP'sinin ağ arayüzü (ör. eth1); boşsa panelde
//	                       girilen OOB IP'sine göre otomatik bulunur (NAT arkasında gerekir)
//	AUTO_UPDATE            "0" ise ajan panelin sunduğu imzalı sürüme kendini
//	                       güncellemez (varsayılan açık; bkz. internal/agentupdate)
//
// Docker kurulumu (host ağı ve süreçleri, kök dizin salt okunur). Token
// süreç argümanlarında görünmesin diye 0600 izinli bir env dosyasından
// verilir (panel komutu dosyayı heredoc ile yazar):
//
//	docker run -d --name uptime-agent --restart unless-stopped --network host --pid host \
//	  -v /:/host:ro,rslave -v /var/run/docker.sock:/var/run/docker.sock:ro \
//	  -e HOST_PROC=/host/proc -e HOST_SYS=/host/sys -e HOST_ETC=/host/etc -e HOST_ROOT=/host \
//	  -e ADDR=- --env-file /etc/uptime-agent.env …   # PROBE_SERVER=…, PROBE_TOKEN=upr_…
//
// Windows'ta aynı komut hizmet olarak da çalışır (service_windows.go): kurulum
// "uptime service install", ayarlar %ProgramFiles%\Uptime\agent.env dosyasından.
func runProbe(log *slog.Logger) error {
	if ok, err := runProbeService(); ok { // Windows hizmet yöneticisi başlattıysa
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return probeMain(ctx, log)
}

// probeMain ajanı ctx bitene kadar çalıştırır (konsolda ve Windows hizmetinde ortak).
func probeMain(ctx context.Context, log *slog.Logger) error {
	maxChecks, _ := strconv.Atoi(env("MAX_CONCURRENT_CHECKS", "20"))
	// Kendini güncelleme: önceki güncellemenin sonucu (geri dönüş gerekiyorsa
	// burada yapılır ve süreç yeniden başlatılmak üzere çıkar).
	updater := agentupdate.New(version, log)
	if slices.Contains([]string{"0", "false", "off", "no"}, strings.ToLower(env("AUTO_UPDATE", "1"))) {
		updater.Disabled = "off"
	}
	report, err := updater.Startup()
	if err != nil {
		return err
	}
	mesh := newMeshRunner(ctx, env("MESH_ADDR", ":7480"), log)
	client, err := probe.New(probe.Config{
		MeshSource:    mesh,
		OnMeshPeers:   mesh.onPeers,
		OnMeshTiming:  mesh.onTiming,
		Server:        env("PROBE_SERVER", ""),
		Token:         env("PROBE_TOKEN", ""),
		Version:       version,
		MaxConcurrent: maxChecks,
		NoMetrics:     slices.Contains([]string{"0", "false", "off", "no"}, strings.ToLower(env("METRICS", "1"))),
		NoInventory:   slices.Contains([]string{"0", "false", "off", "no"}, strings.ToLower(env("INVENTORY", "1"))),
		NoSecurity:    slices.Contains([]string{"0", "false", "off", "no"}, strings.ToLower(env("SECURITY", "1"))),
		StateDir:      probeStateDir(),
		OOBIface:      env("PROBE_OOB_IFACE", ""),
		AllowInsecure: slices.Contains([]string{"1", "true", "on", "yes"}, strings.ToLower(env("PROBE_ALLOW_INSECURE", ""))),
		Log:           log,
		Updater:       updater,
		UpdateReport:  report,
		Extension:     newAgentExtension(log),
		Checks:        newCheckRunner(log),
	})
	if err != nil {
		return err
	}
	go mesh.leaderLoop(client)

	// İmajdaki HEALTHCHECK /healthz'i yoklar; kontrol noktası modunda da yanıt verilir.
	if addr := env("ADDR", ":8080"); addr != "-" {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			io.WriteString(w, "ok")
		})
		srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
		go func() {
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Warn("sağlık kontrolü adresi dinlenemedi", "adres", addr, "hata", err)
			}
		}()
		defer srv.Close()
	}
	return client.Run(ctx)
}

// probeStateDir PROBE_STATE_DIR ya da (verilmemişse) programın bulunduğu dizin.
// Dizin yazılabilir değilse DNS önbelleği yalnızca bellekte tutulur.
func probeStateDir() string {
	if d := env("PROBE_STATE_DIR", ""); d != "" {
		return d
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return filepath.Dir(exe)
}

// newCheckRunner özel metrik eklentisi zamanlayıcısı (739). PLUGINS=0 kapatır;
// Linux + systemd >= 254 değilse zamanlayıcı yine kurulur, öğeleri "platform"
// koduyla reddeder (panel nedenini gösterir).
func newCheckRunner(log *slog.Logger) probe.CheckRunner {
	if slices.Contains([]string{"0", "false", "off", "no"}, strings.ToLower(env("PLUGINS", "1"))) {
		return nil
	}
	return eklentiajan.NewScheduler(log)
}
