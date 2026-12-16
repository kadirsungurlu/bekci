# VM kabulü 741-752 (2026-11-13)

Ortam: Proxmox test VM'i `bk` (10.0.0.36, Ubuntu 24.04, systemd 255), panel Pro yapısı (`pro-f0fc20c`) systemd hizmeti
+ TimescaleDB 2.31.0-pg18 kapsayıcısı; ajan iki biçimde: systemd hizmeti (panelin kurulum komutu, `bk-host`) ve
Docker ajanı (`bk-docker`). Windows: bkz. aşağıdaki Windows bölümü.

## Sonuçlar

| Madde | Denenen | Sonuç |
|---|---|---|
| 741 denetim sonuçları | migration 54-56 Timescale üzerinde; sonuç -> durum -> olay -> kapanış; Denetimler sekmesi verisi | GEÇTİ (düzeltmeyle, bulgu 3) |
| 741 eklenti uçtan uca | `scripts/eklentiler/mdadm` + loop RAID1: anahtar-uret, imzala, ajanda anahtar/izin, panele zarf+gövde yükleme; OK -> disk `--fail` -> kritik olay -> `--add` sonrası kapanış; systemd-run kafesi (systemd 255) | GEÇTİ (küçük düzeltme, bulgu 5) |
| 743 yerleşik altyapı | `noop` lisanssız panelde oluşturulup çalıştı; `/api/check-kinds` kilitli türleri gösteriyor | GEÇTİ |
| 744 posta kuyruğu | exim4, 5 ileti (1 donmuş): systemd birimi altında komut düşüyordu | GEÇTİ (düzeltmeyle, bulgu 1): total 5, hold 1, deferred 4, oldest_min |
| 745 MySQL | MariaDB 10.11 soket otomatik, bağlantı/çalışan metrikleri | GEÇTİ |
| 746 MSSQL | Windows Server 2025 + SQL Server Express (2025, 17.0.1000.7), ajan LocalSystem, kimlik boş (tümleşik): metrikler (PLE, grants, work_queue, bellek, Express sınırı notu); hizmet durdurulunca critical ("cannot find the file") ve olay, başlatınca kapandı | GEÇTİ (Windows bölümüne bak) |
| 747 web sunucusu | Apache prefork busy_pct %97 (yavaş istemci), nginx dropped olayı | GEÇTİ (Apache busy olayının 5 dk süresi beklenmedi; metrik doğru) |
| 747 LiteSpeed (2026-12-03) | OpenLiteSpeed 1.9.5 (resmi depo), `litespeed` denetimi panelden eklendi: metrikler (plain/ssl_conn, max_conn, req_*, conn_pct), 400 açık bağlantıyla conn_pct kuralı olay açtı, `lshttpd` durdurulunca rapor 2 dk sonra bayat -> critical | GEÇTİ (düzeltmeyle, bulgu 6) |
| 748 yedek klasörü | backup_file size_drop_pct olayı; dir_size 1 milyon dosyada partial uyarısı (8,3 sn); `/usr` okuma | GEÇTİ |
| 749 mount/süreç | NFS 5 sn takılma critical, OK, bağlı değil; process php-fpm | GEÇTİ |
| 750 inode/zombi | inode % = `df -i`; inode ve zombi olayları; Docker ajanında zombi sayısı host'unki | GEÇTİ |
| 751 Windows görev + sertifika deposu | `win_task` `\Bekci\` klasörü: bir görev 0x1 ile başarısız -> critical + olay, düzeltince kapandı; depo: LocalMachine\My sunucu sertifikası envanterde (12 günlük sertifika shortLived kuralıyla elendi, 355 gün önceden başlayan 10 günlüğü `sertifikasının bitmesine 9 gün kaldı` olayı açtı) | GEÇTİ |
| 752 filo güvenlik raporu | bayraksız 404; BEKCI_FILO_RAPOR=1 ile JSON + CSV (apt, Timescale) | GEÇTİ (sistemde güvenlik paketi yoktu: ciddiyet süzgeci ve Excel'de Türkçe karakter denenmedi) |
| 752 ciddiyet süzgeci (2026-12-03) | gerçek bekleyen güvenlik paketleri (noble-security: git, jq, libssl3t64, openssl, rsyslog; git/jq sürüm düşürülerek), API + CSV + arayüz (1440 ve 390 px, #/pro/filo-guvenlik/rapor), Windows kabul ajanının KB satırları aynı tabloda | GEÇTİ (düzeltmeyle, bulgu 7): security/low/q doğru, moderate+ apt'de 0 (apt ciddiyet vermez); ciddiyetli satır yolu yalnız birim testinde (dnf/zypper/Windows VM'i yok) |
| Lisans kapısı | deneme süresi bitmiş panel: mysql/apache/mailq PUT 402 pro_lisans, noop 200; Pro denetimleri ajana gitmiyor | GEÇTİ (bkz. açık konu) |
| Docker ajanı | sunucu dosyası isteyen yerleşik denetimler | GEÇTİ (düzeltmeyle, bulgu 2) |

## Bulgular ve düzeltmeler

1. **744 systemd birimi altında posta kuyruğu okunamıyordu.** `CapabilityBoundingSet=CAP_NET_RAW` + `NoNewPrivileges`
   ile `exim -bpc` "setgroups() failed", `postqueue` "showq: Permission denied". Düzeltme: birim
   `CAP_DAC_READ_SEARCH` (salt okuma) alır (açık depo 059e3c7); komut düşerse kuyruk klasörü doğrudan okunur
   (exim `-H` başlıkları, postfix kuyruk dosyası T kaydı; bekci-pro f0fc20c `mailq_spool.go`). Test: `TestMailqSpoolYedek`.
   Eski kurulumlar: birim dosyası elle düzeltilir (belge 08-sunucu-ajani#yetki).
2. **Docker ajanında** yedek/posta/mount denetimleri kapsayıcının dosya sistemine bakıyordu ("klasör bulunamadı").
   Düzeltme: `denetim.Tur.YalnizSunucu`; Docker ajanı bu türleri açık iletiyle unknown döner. Test: `TestYerlesikKapsayici`.
3. **KRİTİK: denetim olayları her dakika kapanıp yeniden açılıyordu.** Metrik değerlendirmesi (`servers/alerts.go evaluate`)
   `metric=check` kurallarını değeri yok sayıp kapatıyordu. Düzeltme 8173c72; test `TestCheckIncidentSurvivesMetrics`.
   VM'de düzeltme sonrası olaylar dakikalarca açık kaldı.
4. **Güvenlik duvarı kartı birim altında hep "son sorgu başarısız"** (nft/ufw CAP_NET_ADMIN ister). Yalnız belgelendi; karar bekliyor.
5. `uptime betik eklenti imzala` izin komutunu `<ad>` yer tutucusuyla yazıyordu; artık manifest id'si. Test `TestManifestID`.
6. **LiteSpeed raporu ajan birimi altında görünmüyordu.** Ajan birimi `PrivateTmp=yes`; OpenLiteSpeed `/tmp/lshttpd/.rtreport*`
   dosyalarını yalnız `/dev/shm/ols/status` dosyalarına sembolik bağ olarak koyar, birimin özel /tmp'sinde yok: "rapor yok" (unknown).
   Düzeltme (bekci-pro a0e512a): `/tmp/lshttpd`, `/dev/shm/ols/status`, `/dev/shm/lsws/status` sırayla aranır. Test `TestLitespeedDosya`.
   LiteSpeed Enterprise gerçek dosyayı /tmp/lshttpd'ye yazar: PrivateTmp altında ya birime `BindReadOnlyPaths=-/tmp/lshttpd` ya da
   `PrivateTmp` kaldırılmalı (denenmedi, açık konu).
7. **752: ciddiyet süzgeci apt paketlerini düşürüyordu.** apt ciddiyet bildirmez (boş); `ciddiyet=low` ("en az Low") yine de
   `sira("") >= 1` yanlış olduğundan tüm güvenlik paketlerini gizliyordu. Düzeltme: low ciddiyeti boş güvenlik paketlerini de kapsar;
   arayüzde ciddiyet seçenekleri yalnız verideki ciddiyet listesi doluysa gösterilir. Test `TestRaporCiddiyetsizGuvenlik`.

## Açık konular

- Lisans bitince açık Pro denetim olayları (ör. nfs kritik) açık kalıyor, güncellenmiyor; lisans dönünce sürüyor. Kapatılsın mı karar.
- Windows (733/734/746/748 junction/751) kabulü ayrı (Windows kabul ajanı bu panele bağlı). LiteSpeed Enterprise + PrivateTmp, ciddiyetli (dnf/zypper) gerçek satırlarla 752 süzgeci denenmedi.
- VM notu: unattended-upgrades ve apt-daily zamanlayıcıları maskelendi (kabul verisi sabit kalsın); VM saati kabul sırasında ileri atladı.

## Windows kabulü (2026-12-03)

Ortam: Proxmox VM 143 `bekci-win` (10.0.0.37, Windows Server 2025 Standard 24H2 masaüstü, 4 GB / 4 çekirdek, SeaBIOS, virtio disk+ağ;
autounattend ISO'dan gözetimsiz kurulum; Administrator parolası bu makinede /root/.config/bekci/win-kabul.txt). Ajan: Pro ikilisi
(`GOOS=windows ... go build ./cmd/bekci`, sürüm `dev`) `uptime.exe service install` ile LocalSystem hizmeti; kabul paneli VM 142 sunucu 3.
Panel Windows ikilisini AGENT_DIR'de barındırmadığı için panelin tek satırlık komutu yerine ikili scp ile kopyalandı. SQL Express, WU taraması
ve Defender imza güncellemesi için VM'in internet çıkışı var (DNS'e 1.1.1.1 eklendi; 10.0.0.1 ad çözmüyor).

| Madde | Denenen | Sonuç |
|---|---|---|
| 733 Defender, güvenlik duvarı, oturumlar | imza sürümü/tarihi (Update-MpSignature sonrası değişti), gerçek zamanlı koruma, 3 güvenlik duvarı profili + bağlı ağ, WTS oturumu (Console, Active); Güvenlik sekmesi verisi | GEÇTİ |
| 734 Windows Update | 5 bekleyen KB (2 güvenlik) panelde; imza güncellemesi sonrası `sec_updates_installed`; Defender imzası güvenlik sayılmıyor | GEÇTİ |
| 734 4625 / 4740 | yanlış parolayla SSH (11) + `net use` (3): saatlik sayı 14; hesap kilitleme ilkesiyle `kilitli` hesabı kilitlendi: zaman çizelgesinde `account_locked` | GEÇTİ (bulgu 1) |
| 735 kurallar | `av_signature_age` (442 gün) olay açtı, imza güncellenince kapandı; `av_off` (gerçek zamanlı koruma kapatıldı) ve `firewall_off` (Özel profil kapatıldı) olay açtı, geri alınca kapandı; çizelgede av_changed/firewall_changed | GEÇTİ; `wu_failed` denenmedi |
| 746 MSSQL | yukarıdaki satır | GEÇTİ |
| 748 junction | `C:\yedek` içinde `mklink /J` ve `/D` (hedefte 15 MiB, z.bak): dir_size 1 dosya / 1 MiB, backup_file recursive yalnız a.bak (1 dosya) | GEÇTİ |
| 751 | yukarıdaki satır | GEÇTİ |

Windows bulguları (düzeltme gerekmedi):

1. OpenSSH sunucusunun başarısız girişleri 4625'te `TargetUserName=NOUSER`, `LogonType=8`, `IpAddress=-` yazar (Windows OpenSSH özelliği);
   sayı doğru artar ama kullanıcı/IP dökümü yalnız SMB/RDP gibi yerel kimlik doğrulamalarda dolar. Belgelendi, kod değişmedi.
2. Kural eşik/olay mantığı beklenen gibi: yeni SQL Express kapanırken `threadpool_wait_ms_per_min` anlık 6,47 gördü (gerçek bekleme) ve
   olayı 1 dakikada kapandı; varsayılan eşik (>=1, 1 dk) kapanış anlarında gürültü üretebilir, karar bekliyor.
3. Güvenlik raporu 15 dakikalık turda gider; hizmet yeniden başlayınca hemen yeni tur çalışır. Envanter ilk gönderimi başlangıçtan 5 dk sonradır
   (yeniden başlatma sayacı sıfırlar).

Açık: `wu_failed` (başarısız KB kurulumu üretilemedi), IIS/MSSQL sertifika bağlama kullanımı (IIS yok), LiteSpeed, 752 ciddiyet süzgeci.

## GUV2-O4b B3b-2 parça 1: Ubuntu 24.04 kafes kabulü (2026-12-16)
Ortam: VM 142 `bk` (Ubuntu 24.04, çekirdek 6.8, systemd 255, cgroup v2), panel eski Pro yapısı (f0fc20c), ajan gelistirme 59fc9c7
(açık yapı, `go build ./cmd/uptime`). Birim metni api/servers.go serverSetupCommands ile birebir (Delegate=yes, CAP_SYS_ADMIN/SETUID/
SETGID/SETPCAP/KILL, ProtectSystem=strict + ReadWritePaths). Eski birim ve ikili /root/yedek-b3b2/ altında.

| Senaryo | Sonuç |
|---|---|
| Yeni birim: ajan devredilen cgroup'ta yaprağa geçer | GEÇTİ: `/proc/<ajan>/cgroup` = `/system.slice/uptime-agent.service/ajan` (ilk eklenti çalışmasından sonra) |
| Eklenti (mdadm, imzalı, pin'li) kafeste çalışır | GEÇTİ: süreç `/proc/self/exe __bekci-kafes nobody 10 0`, uid 65534, mount ve pid ad alanı ajandan ayrı; sonuç panele geldi (check_state last_run ilerledi, `RAID UNKNOWN: md dizisi yok`) |
| Her çalıştırma kafes-N alt grubunda sınırlı | GEÇTİ: kafes-2/kafes-3 memory.max 134217728, memory.swap.max 0, pids.max 64, cpu.max "100000 100000" |
| Yeni birimde systemd-run kullanılmaz | GEÇTİ: journal'da `bekci-eklenti-*` geçici birimi yok |
| Eski birim (Delegate/SYS_ADMIN yok) -> systemd-run geri dönüşü | GEÇTİ: `Started bekci-eklenti-mdadm-754f5cf2.service`, çıkış 3 (Nagios UNKNOWN) panele iletildi; ajan cgroup'u yaprak açmadı |
| Yerleşik denetim | noop1 ok (süreç içi, kafes gerekmez); Pro türleri açık ajanda yok, Pro yapısıyla ayrı denenmeli |

Kalan (B3b-3): Debian 12, AlmaLinux 9, openSUSE (zypper /run/zypp.pid kilidi ProtectSystem=strict altında), Ubuntu 22.04 (systemd 249)
rlimit geri dönüşü; Pro yapılı ajanla yerleşik denetim.

## GUV2-O4b B3b-3 parça 1: Ubuntu 22.04 kafes kabulü (2026-12-16)
Ortam: geçici VM 145 (Ubuntu 22.04.5 cloud imajı, çekirdek 5.15.0-208, systemd 249.11, cgroup v2), ajan gelistirme 3e02355 (açık yapı,
CGO_ENABLED=0), panel VM 142 (sunucu kaydı 4, mdadm + noop1 denetimleri sunucu 1'den kopya). Birim metni VM 142'dekiyle birebir
(Delegate=yes, CAP_SYS_ADMIN/SETUID/SETGID/SETPCAP/KILL, ProtectSystem=strict). İş sonunda VM 145 ve sunucu kaydı silindi.

| Senaryo | Sonuç |
|---|---|
| Ajan devredilen cgroup'ta yaprağa geçer | GEÇTİ: `/proc/<ajan>/cgroup` = `0::/system.slice/uptime-agent.service/ajan` |
| Eklenti kafeste | GEÇTİ: `/proc/self/exe __bekci-kafes nobody 10 0`, uid 65534, mount ad alanı ajandan ayrı (mnt:[...235] / [...234]); sonuç panele geldi (`RAID UNKNOWN: md dizisi yok`) |
| kafes-N sınırları | GEÇTİ: kafes-3 memory.max 134217728, swap.max 0, pids.max 64, cpu.max "100000 100000" |
| systemd-run kullanılmaz | GEÇTİ: journal'da `bekci-eklenti-*` 0 |
| Beklenen "systemd 249 rlimit geri dönüşü" | GEREKMEDİ: 5.15 çekirdek KafesHazir (5.12+) koşulunu karşılıyor, systemd 249 Delegate=yes'i uyguluyor; 22.04'te tam kafes + cgroup çalışır. rlimit yolu yalnız devir olmayan birimde (B3b-2'de eski birimle görüldü) |

Not: pid ad alanı okuması süreç çıktığı için boş döndü (gözlem anı); 24.04'te ayrı pid ns doğrulanmıştı, kod yolu aynı.
Kalan (B3b-4): Debian 12, AlmaLinux 9, openSUSE Leap (zypper /run/zypp.pid), Pro yapılı ajanla yerleşik denetim.

## GUV2-O4b B3b-4 parça 1: Debian 12 kafes kabulü (2026-12-16)
Ortam: geçici VM 145 (Debian 12.15 genericcloud imajı, çekirdek 6.1.0-58-cloud, systemd 252, cgroup v2), ajan gelistirme 9f640da
(açık yapı, CGO_ENABLED=0), panel VM 142 (sunucu kaydı 5, mdadm + noop1 + usr denetimleri sunucu 1'den kopya). Birim ve /etc/bekci
VM 142'dekiyle birebir. İş sonunda VM 145 ve sunucu kaydı silindi, VM 142 kapatıldı.

| Senaryo | Sonuç |
|---|---|
| Ajan devredilen cgroup'ta yaprağa geçer | GEÇTİ: `0::/system.slice/uptime-agent.service/ajan` |
| Eklenti kafeste | GEÇTİ: `/proc/self/exe __bekci-kafes nobody 10 0`, uid 65534, mount ad alanı ajandan ayrı (mnt:[...233] / [...232]); sonuç panele geldi (`RAID UNKNOWN: /proc/mdstat okunamadı`: cloud çekirdeğinde md modülü yüklü değil) |
| kafes-N sınırları | GEÇTİ: kafes-4 memory.max 134217728, swap.max 0, pids.max 64, cpu.max "100000 100000" |
| systemd-run kullanılmaz | GEÇTİ: journal'da `bekci-eklenti-*` 0 |
| Pro yapılı ajan (pro 2862011 + ust gelistirme, ./cmd/bekci) | Ajan çalıştı, noop1 ok; dir_size (usr) DENENEMEDİ: VM 142 panelinin deneme lisansı bitmiş, Pro türleri ajana gönderilmiyor (sunucu 1'in dir_size son çalışması 2026-12-04) |

Kalan (B3b-5): AlmaLinux 9, openSUSE Leap (zypper /run/zypp.pid), Pro yerleşik denetim (VM 142 paneline `bekci-lisans uret` ile kısa süreli test lisansı gerekir).

## GUV2-O4b B3b-5 parça 1: AlmaLinux 9 kafes kabulü (2026-12-16)
Ortam: geçici VM 145 (AlmaLinux 9.9 GenericCloud, çekirdek 5.14.0-741.27.1.el9_9, systemd 252, cgroup v2, SELinux Enforcing),
ajan gelistirme 5126257 (açık yapı, CGO_ENABLED=0, /usr/local/bin/uptime + restorecon), panel VM 142 (sunucu kaydı 6, mdadm + noop1 + usr
denetimleri sunucu 1'den kopya). Birim ve /etc/bekci VM 142'dekiyle birebir. İş sonunda VM 145 ve sunucu kaydı silindi, VM 142 kapatıldı.

| Senaryo | Sonuç |
|---|---|
| Ajan devredilen cgroup'ta yaprağa geçer | GEÇTİ: `0::/system.slice/uptime-agent.service/ajan` |
| Eklenti kafeste | GEÇTİ: `/proc/self/exe __bekci-kafes nobody 10 0`, mount ve pid ad alanı ajandan ayrı (mnt:[...309] / [...371], pid:[...312] / [...836]); sonuç panele geldi (`RAID UNKNOWN: md dizisi yok`, 60 sn'de bir). nobody'ye geçiş anı yakalanamadı (süreç ~ms ömürlü); kod yolu 24.04/Debian 12'de uid 65534 ile doğrulananla aynı |
| kafes-N sınırları | GEÇTİ: kafes-8 memory.max 134217728, swap.max 0, pids.max 64, cpu.max "100000 100000" |
| systemd-run kullanılmaz | GEÇTİ: journal'da `bekci-eklenti-*` 0 |
| SELinux Enforcing | GEÇTİ: audit.log'da avc denied 0 (bin_t etiketli ikili, ajan unconfined_service_t) |
| 5.14 (RHEL) çekirdek KafesHazir | GEÇTİ: sürüm 5.14 < 5.12 değil; CLONE_INTO_CGROUP RHEL 9 çekirdeğinde çalışıyor |

Kalan (B3b-6): openSUSE Leap (zypper /run/zypp.pid), Pro yerleşik denetim (VM 142 paneline `bekci-lisans uret` ile kısa süreli test lisansı).

## GUV2-O4b B3b-6 parça 1: openSUSE Leap 16 kafes kabulü + zypper kilidi (2026-12-16)
Ortam: geçici VM 145 (openSUSE Leap 16.0 Minimal-VM Cloud, çekirdek 6.12.0-160000.42, systemd 257, cgroup v2, SELinux Enforcing;
Leap 16 x86-64-v2 ister: Proxmox varsayılan kvm64 CPU'da init çöker, `--cpu x86-64-v2-AES` gerekir), ajan gelistirme 804324e + düzeltme
(açık yapı, CGO_ENABLED=0, restorecon), panel VM 142 (sunucu kaydı 7, mdadm + noop1 + usr denetimleri sunucu 1'den kopya). Birim ve
/etc/bekci VM 142'dekiyle birebir. İş sonunda VM 145 ve sunucu kaydı silindi, VM 142 kapatıldı.

| Senaryo | Sonuç |
|---|---|
| Ajan devredilen cgroup'ta yaprağa geçer | GEÇTİ: `0::/system.slice/uptime-agent.service/ajan` |
| Eklenti kafeste | GEÇTİ: `/proc/self/exe __bekci-kafes nobody 10 0`, uid 65534, mount ad alanı ajandan ayrı (mnt:[...236] / [...235]); sonuç panele geldi (`RAID UNKNOWN: /proc/mdstat okunamadı`) |
| kafes-N sınırları | GEÇTİ: kafes-5 memory.max 134217728, swap.max 0, pids.max 64, cpu.max "100000 100000" |
| systemd-run kullanılmaz / SELinux | GEÇTİ: journal'da `bekci-eklenti-*` 0, çekirdek günlüğünde avc denied 0 |
| zypper /run/zypp.pid (ProtectSystem=strict) | KALDI -> DÜZELTİLDİ: /run salt okunur, `zypper ... list-updates` çıkış 4 `Cant open /run/zypp.pid`, güvenlik sekmesi notes.updates=failed. Düzeltme metrics/security_linux.go zypperCmd: /run yazılamıyorsa `env ZYPP_LOCKFILE_ROOT=$TMPDIR/bekci-zypp zypper ...` (birimde PrivateTmp); sonrası panelde updates.manager=zypper, not yok. Test TestZypperLockFallback |

Not: kilit ajanın geçici dizininde olduğundan yönetici zypper'ıyla eşgüdüm yok; sorgular --no-refresh salt okunur listeleme (yalnız önbellek).
Kalan (B3b-7): Pro yerleşik denetim (VM 142 paneline `bekci-lisans uret` ile kısa süreli test lisansı + Pro ajan).

## GUV2-O4b B3b-7: Pro yerleşik denetimler yeni birim altında (2026-12-16)
Ortam: VM 142 `bk` (Ubuntu 24.04, yeni birim: Delegate=yes, ProtectSystem=strict, PrivateTmp, CapEff 0x2021e4 =
DAC_READ_SEARCH/KILL/SETGID/SETUID/SETPCAP/NET_RAW/SYS_ADMIN). Panel eski Pro yapısı (f0fc20c) + kısa süreli test lisansı
(`bekci-lisans uret --tur omur-cevrimdisi`, cihaz kimliğine bağlı; PUT /api/license, iş sonunda DELETE, panel yeniden "deneme_bitti").
Ajan Pro yapısı (pro 2862011 + ust gelistirme d49538b, overlay, CGO_ENABLED=0, ./cmd/bekci). Geçici yönetici API anahtarı DB'ye
elle yazıldı, sonra silindi. İş sonunda ajan açık yapıya döndü, VM 142 kapatıldı.

| Senaryo | Sonuç |
|---|---|
| Lisanssız panel -> açık ajan | Pro türleri `ajan bu denetim türünü tanımıyor` (beklenen, açık yapı) |
| dir_size (usr) | GEÇTİ: `2.3 GiB in 95333 file(s), 13128 folder(s)`; büyük ağaçta (buyuk) partial warning beklendiği gibi |
| mysql, apache, nginx, litespeed, mailq (exim), process, backup_file | GEÇTİ: hepsi ok, sonuç panele geldi; litespeed PrivateTmp altında okundu, exim kuyruğu CAP_DAC_READ_SEARCH ile |
| mount (kucuk, nfs) | Doğru durum: VM yeniden açıldığından loop/NFS bağlı değil -> critical `/mnt/... is not mounted` (ortam, tür çalışıyor) |
| Yerleşik denetim yürütme yeri | Süreç içi (eklentiajan runBuiltin -> Tur.Yurut): kafes-N alt grubu açmaz, ajanın birim kum havuzunda çalışır; ayrı kafes beklenmez |

Sonuç: B3b serisi kapandı; yeni birim Pro yerleşik denetimleri bozmuyor.
