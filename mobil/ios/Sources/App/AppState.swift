import Foundation
import SwiftUI
import WidgetKit
import UIKit

struct Account: Codable, Equatable {
    var address: String          // https://panel.ornek.com
    var panelName: String
    var username: String
    var role: String
    var readOnly: Bool
    var deviceId: Int
    var deviceName: String
    var panelVersion: String
    var demo: Bool
    /// Cihaz erişim düzeyi (watch | respond | manage); eski panelde ve eski kayıtta nil.
    var access: String? = nil
    /// Panel kimliği (/api/mobile/info panel_id). Bildirim eylemi yalnız yükteki panel_id bununla
    /// eşleşirse işlenir (GUV3-O2); eski kayıtta nil, ilk yenilemede doldurulur.
    var panelId: String? = nil

    /// Belirteç Keychain'de, hesap adı panel adresi.
    var keychainKey: String { address }
    /// Rol izleyici ya da "yalnız izle" ise onay, erteleme ve bakım yok.
    var canAct: Bool { !readOnly && role != "viewer" }
    /// Yönetim düzeyi: izleyici ekleme/düzenleme gibi yapılandırma değişiklikleri.
    var canManage: Bool { canAct && access == "manage" }

    /// Bildirim yükü bu hesabın paneline mi ait? İki taraf da dolu ve eşit olmalı;
    /// bilinmiyorsa eylem (onayla/ertele/olay aç) yapılmaz, yalnız uygulama açılır.
    static func pushMatches(payloadPanel: String?, accountPanel: String?) -> Bool {
        guard let p = payloadPanel, !p.isEmpty, let a = accountPanel, !a.isEmpty else { return false }
        return p == a
    }
}

@MainActor
@Observable
final class AppState {
    static let shared = AppState()

    enum Phase { case launching, signedOut, signedIn }
    enum Tab: Hashable { case status, monitors, incidents, servers, more }

    var phase: Phase = .launching
    var account: Account?
    var tab: Tab = .status
    var sessionNotice: String?
    /// Bildirimden açılacak olay (IncidentsView gezinir, sonra sıfırlar).
    var openIncidentId: Int?
    /// Derin bağlantıdan açılacak sunucu (ServersView gezinir, sonra sıfırlar).
    var openServerId: Int?
    /// Durum'daki baş harf rozeti: Daha fazla > Hesap açılır.
    var showAccount = false
    /// Açık onay alt sayfası (ConfirmSheet; tehlikeli eylem, Face ID imzası).
    var confirming: ConfirmRequest?
    /// Ekran görüntüsü için açılan düzenleme formu (-BekciEditDemo).
    var editingDemo = false
    /// 403 mobile_manage_off: "Bu cihazda yönetim kapalı" uyarısı.
    var manageOffNotice = false
    /// Daha fazla > Bu cihaz ekranını aç (yönetimi açma yolu).
    var showDevice = false
    /// Panelin bildirdiği özellikler (/api/mobile/info); eski panelde nil ya da boş.
    var features: PanelInfo.Features?
    var more: MoreInfo?

    var home: Home?
    var servers: [ServerItem] = []
    var incidents: [Incident] = []
    var monitors: [MonitorItem] = []
    var strips: [Int: [Bool?]] = [:]
    var loadedAt: Int?
    var loadFailed = false
    var isRefreshing = false

    private(set) var api: PanelAPI?
    private static let accountKey = "account.v1"

    /// Örnek panelde taslağın sabit saati (14:35), gerçek panelde duvar saati.
    var now: Int {
        if let d = api as? DemoAPI { return d.demoNow }
        return Int(Date().timeIntervalSince1970)
    }

    /// Örnek paneldeki senaryo (Hesap ekranındaki seçim).
    private(set) var demoScenario: DemoAPI.Scenario = .calm

    var canAct: Bool { account?.canAct ?? false }
    var canManage: Bool { account?.canManage ?? false }
    /// Derin bağlantı ya da Durum satırından açılacak izleyici (İzleyiciler sekmesi gezinir, sonra sıfırlar).
    var openMonitorId: Int?

    func openMonitor(_ id: Int) {
        tab = .monitors
        openMonitorId = id
    }

    // MARK: Açılış

    func bootstrap() async {
        guard phase == .launching else { return }
        Self.firstLaunchCleanup()
        Task.detached { await PendingRevoke.retry() }
        let args = ProcessInfo.processInfo.arguments
        if args.contains("-BekciDemo") {
            let scenario = DemoAPI.Scenario(rawValue: UserDefaults.standard.string(forKey: "BekciDemoScenario") ?? "") ?? .calm
            startDemo(scenario: scenario)
            return
        }
        if let data = UserDefaults.standard.data(forKey: Self.accountKey),
           let acc = try? JSONDecoder().decode(Account.self, from: data) {
            if acc.demo {
                let saved = DemoAPI.Scenario(rawValue: UserDefaults.standard.string(forKey: "BekciDemoScenario") ?? "")
                startDemo(scenario: saved ?? .calm)
                return
            }
            if let token = Keychain.get(acc.keychainKey), let url = URL(string: acc.address) {
                // 530 öncesi belirteç varsayılan grupta: widget okuyabilsin diye ortak gruba bir kez taşınır.
                if !UserDefaults.standard.bool(forKey: "BekciKeychainShared") {
                    Keychain.set(token, for: acc.keychainKey)
                    UserDefaults.standard.set(true, forKey: "BekciKeychainShared")
                }
                SharedStore.account = SharedStore.Account(address: acc.address, demo: false)
                account = acc
                MaintTime.demoLocal = false; api = BekciClient(baseURL: url, token: token)
                phase = .signedIn
                Task { await PushManager.shared.refreshIfAuthorized() }
                await refresh()
                return
            }
        }
        phase = .signedOut
    }

    /// Örnek senaryoyu değiştirir: seçim saklanır, örnek panel yeni veriyle kurulur.
    func setDemoScenario(_ scenario: DemoAPI.Scenario) {
        guard account?.demo == true, scenario != demoScenario else { return }
        UserDefaults.standard.set(scenario.rawValue, forKey: "BekciDemoScenario")
        demoScenario = scenario
        MaintTime.demoLocal = true; api = DemoAPI(scenario: scenario)
        Task { await refresh() }
    }

    func startDemo(scenario: DemoAPI.Scenario = .calm) {
        demoScenario = scenario
        let acc = Account(address: "demo", panelName: "uptime.kadir.app", username: "kadir", role: "admin",
                          readOnly: false, deviceId: 0, deviceName: "iPhone 15 Pro", panelVersion: "1.9.0", demo: true,
                          access: "manage")
        account = acc
        SharedStore.account = SharedStore.Account(address: "demo", demo: true)
        MaintTime.demoLocal = true; api = DemoAPI(scenario: scenario)
        phase = .signedIn
        Task { await refresh() }
        if ProcessInfo.processInfo.arguments.contains("-BekciEditDemo") {
            Task {
                try? await Task.sleep(for: .seconds(1.5))
                editingDemo = true
            }
        }
        if ProcessInfo.processInfo.arguments.contains("-BekciConfirmDemo") {
            Task {
                // Taslak: onay, izleyici düzenleme formunun üstünde açılır.
                try? await Task.sleep(for: .seconds(1.5))
                editingDemo = true
                try? await Task.sleep(for: .seconds(2))
                confirming = .monitorDeleteSample(name: L("demo.confirmMonitor"))
            }
        }
    }

    // MARK: Giriş / çıkış

    func completeLogin(address: URL, info: PanelInfo, result: LoginResult) {
        let name = address.host ?? address.absoluteString
        let acc = Account(address: address.absoluteString, panelName: name, username: result.user.username,
                          role: result.role, readOnly: result.readOnly, deviceId: result.device.id,
                          deviceName: result.device.name, panelVersion: result.version, demo: false,
                          access: result.access, panelId: info.panelId.isEmpty ? nil : info.panelId)
        Keychain.set(result.token, for: acc.keychainKey)
        UserDefaults.standard.set(true, forKey: "BekciKeychainShared")
        SharedStore.account = SharedStore.Account(address: acc.address, demo: false)
        persist(acc)
        account = acc
        MaintTime.demoLocal = false; api = BekciClient(baseURL: address, token: result.token)
        sessionNotice = nil
        reset()
        features = info.features ?? PanelInfo.Features()
        phase = .signedIn
        Task { await refresh() }
        if info.features?.push == true {
            Task { await PushManager.shared.requestAndRegister() }
        }
    }

    /// Çıkış: cihaz belirteci panelde iptal edilir, sonra yerel veri silinir.
    /// Panel ulaşılamazsa belirteç yeniden deneme kuyruğuna alınır ve kullanıcı uyarılır (güvenlik 3/3 D6).
    func signOut() async {
        var notice: String?
        if let acc = account, !acc.demo, let api {
            do {
                try await api.revokeDevice(id: acc.deviceId)
            } catch BekciError.unauthorized {
                // Belirteç panelde zaten geçersiz.
            } catch BekciError.notFound {
            } catch {
                if let token = Keychain.get(acc.keychainKey) {
                    PendingRevoke.add(.init(address: acc.address, deviceId: acc.deviceId, token: token))
                }
                notice = L("signout.revokePending")
            }
        }
        await LiveActivityManager.shared.signOut()
        clearLocal()
        if let notice { sessionNotice = notice }
    }

    /// Hesap > "Bu cihazı panelden kaldır": çıkıştan farkı, panel iptali başarısızsa yerel oturum kalır
    /// ve hata gösterilir (App Store 5.1.1(v): cihazın panel erişimi gerçekten kalkmalı).
    func removeDevice() async -> Bool {
        guard let acc = account else { return false }
        if !acc.demo {
            guard let api else { return false }
            do { try await api.revokeDevice(id: acc.deviceId) } catch { return false }
        }
        await LiveActivityManager.shared.signOut()
        clearLocal()
        return true
    }

    private func clearLocal() {
        if let acc = account {
            Keychain.delete(acc.keychainKey); ConfirmKey.delete(for: acc.keychainKey)
            // APNs kaydı da bırakılır: panelde kalan eski kayıt bu cihaza bildirim ulaştıramasın.
            if !acc.demo { UIApplication.shared.unregisterForRemoteNotifications() }
        }
        UserDefaults.standard.removeObject(forKey: Self.accountKey)
        SharedStore.account = nil
        WidgetCenter.shared.reloadAllTimelines()
        account = nil
        api = nil
        reset()
        tab = .status
        phase = .signedOut
    }

    private func reset() {
        home = nil
        servers = []
        incidents = []
        monitors = []
        strips = [:]
        features = nil
        more = nil
        showAccount = false
        showDevice = false
        confirming = nil
        loadedAt = nil
        loadFailed = false
    }

    func persist(_ acc: Account) {
        if let data = try? JSONEncoder().encode(acc) {
            UserDefaults.standard.set(data, forKey: Self.accountKey)
        }
    }

    // MARK: Veri

    func refresh() async {
        guard let api, !isRefreshing else { return }
        isRefreshing = true
        defer { isRefreshing = false }
        do {
            let h = Parallel { try await api.home() }
            let s = Parallel { try await api.servers() }
            let i = Parallel { try await api.incidents(limit: 100) }
            defer { h.cancel(); s.cancel(); i.cancel() }
            let (home, servers, incidents) = try await (h.value, s.value, i.value)
            self.home = home
            self.servers = servers
            self.incidents = incidents
            loadedAt = now
            // Widget aynı özeti gösterir; uygulama yenileyince zaman çizelgesi de yenilenir.
            SharedStore.snapshot = WidgetSnapshot(home: home)
            WidgetCenter.shared.reloadAllTimelines()
            loadFailed = false
            // Özellikler oturumda bir kez sorulur; eski panel bilmiyorsa boş sayılır.
            // Eski hesapta panel kimliği yoksa aynı istekle doldurulur (GUV3-O2).
            let needPanelId = account.map { !$0.demo && ($0.panelId ?? "").isEmpty } ?? false
            if features == nil || needPanelId {
                let info = try? await api.panelInfo()
                if features == nil { features = info?.features ?? PanelInfo.Features() }
                if needPanelId, let id = info?.panelId, !id.isEmpty, var acc = account {
                    acc.panelId = id
                    persist(acc)
                    account = acc
                }
            }
            // Canlı Etkinlik (545): açık olaylarla eşitle, belirteçleri panele gönder.
            if account?.demo != true {
                await LiveActivityManager.shared.sync(incidents: incidents, now: now)
            }
            if features?.mobileMore == true {
                more = try? await api.more()
            } else {
                more = nil
            }
            // Liste eski panelde ya da yetkisizse boş kalır; ana ekranı düşürmez.
            if let m = try? await api.monitors() { monitors = m }
            // Yeni panel kontrol sürelerini ana ekranla verir; eski panelde şerit ayrıca çekilir.
            if home.dial == nil {
                await loadStrips(for: home.problemMonitors.map(\.id), api: api)
            }
        } catch BekciError.unauthorized {
            sessionNotice = L("session.expired")
            clearLocal()
        } catch {
            loadFailed = true
        }
    }

    private func loadStrips(for ids: [Int], api: PanelAPI) async {
        var next: [Int: [Bool?]] = [:]
        for id in ids {
            if let pts = try? await api.series24h(monitorId: id) {
                next[id] = Strip.buckets(points: pts, now: now)
            }
        }
        strips = next
    }

    // MARK: Derin bağlantı (bekci://olay/<id>, bekci://izleyici/<id>, bekci://sunucu/<id>)

    @discardableResult
    func open(url: URL) -> Bool {
        guard phase == .signedIn, let link = DeepLink(url: url) else { return false }
        switch link {
        case .incident(let id):
            tab = .incidents
            openIncidentId = id
        case .monitor(let id):
            openMonitor(id)
        case .server(let id):
            tab = .servers
            openServerId = id
        }
        return true
    }

    // MARK: Eylemler

    func ack(_ id: Int) async -> Bool {
        guard let api else { return false }
        do { try await api.ack(incidentId: id) } catch { return false }
        await refresh()
        return true
    }

    func snooze(_ id: Int, minutes: Int) async -> Bool {
        guard let api else { return false }
        do { try await api.snooze(incidentId: id, minutes: minutes) } catch { return false }
        await refresh()
        return true
    }

    func startMaintenance(minutes: Int, title: String) async -> Bool {
        guard let api else { return false }
        do { try await api.quickMaintenance(minutes: minutes, title: title) } catch { return false }
        await refresh()
        return true
    }

    func endMaintenance(_ id: Int) async -> Bool {
        guard let api else { return false }
        do { try await api.endMaintenance(id: id) } catch { return false }
        await refresh()
        return true
    }

    func detail(_ id: Int) async -> IncidentDetail? {
        guard let api else { return nil }
        return try? await api.incidentDetail(id: id)
    }

    func serverDetail(_ id: Int) async -> ServerItem? {
        guard let api else { return nil }
        return try? await api.server(id: id)
    }

    // MARK: Push (panel: iOS bildirim kanalı, docs/PUSH-ROLE.md)

    func registerPush(deviceToken: Data) async {
        guard let api, let acc = account, !acc.demo else { return }
        let hex = deviceToken.map { String(format: "%02x", $0) }.joined()
        #if DEBUG
        let env = "sandbox"
        #else
        let env = "production"
        #endif
        try? await api.registerPush(token: hex, env: env, locale: Locale.current.language.languageCode?.identifier ?? "tr")
    }
}

final class AppDelegate: NSObject, UIApplicationDelegate {
    func application(_ application: UIApplication, didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]? = nil) -> Bool {
        MainActor.assumeIsolated { PushManager.shared.configure() }
        return true
    }

    func application(_ application: UIApplication, didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data) {
        Task { @MainActor in await AppState.shared.registerPush(deviceToken: deviceToken) }
    }
}

// MARK: İlk açılış temizliği, bekleyen iptaller (güvenlik 3/3 D6, D7)

extension AppState {
    private static let installedKey = "BekciInstalled"

    /// Keychain kayıtları uygulama silinince kalır, UserDefaults silinir. İşaret yoksa ve hesap kaydı da
    /// yoksa bu yeni bir kurulumdur: önceki kurulumdan kalan belirteç, widget kaydı ve onay anahtarları
    /// silinir; kalan belirteç panelde de iptal edilmek üzere kuyruğa alınır. Eski sürümden yükseltmede
    /// (hesap kaydı var) dokunulmaz, yalnız işaret yazılır.
    static func firstLaunchCleanup() {
        let d = UserDefaults.standard
        guard !d.bool(forKey: installedKey) else { return }
        d.set(true, forKey: installedKey)
        guard d.data(forKey: accountKey) == nil else { return }
        var pending = PendingRevoke.all
        if let old = SharedStore.account, !old.demo, let token = Keychain.get(old.address),
           !pending.contains(where: { $0.token == token }) {
            pending.append(.init(address: old.address, deviceId: nil, token: token))
        }
        Keychain.deleteAll()
        ConfirmKey.deleteAll()
        PendingRevoke.all = pending
    }
}

/// Panelde iptal edilemeyen cihaz belirteçleri (çevrimdışı çıkış, eski kurulum). Keychain'de tutulur,
/// her açılışta yeniden denenir; panel 401/403/404 dönerse belirteç zaten geçersizdir, kuyruktan düşer.
struct PendingRevoke: Codable, Equatable, Sendable {
    var address: String
    /// nil: eski kurulumdan kalan belirteç; kimlik paneldeki "current" cihazdan bulunur.
    var deviceId: Int?
    var token: String

    private static let key = "revoke.pending"

    static var all: [PendingRevoke] {
        get { Keychain.get(key).flatMap { try? JSONDecoder().decode([PendingRevoke].self, from: Data($0.utf8)) } ?? [] }
        set {
            if newValue.isEmpty { Keychain.delete(key); return }
            if let data = try? JSONEncoder().encode(Array(newValue.suffix(10))), let text = String(data: data, encoding: .utf8) {
                Keychain.set(text, for: key)
            }
        }
    }

    static func add(_ p: PendingRevoke) {
        var list = all.filter { $0.token != p.token }
        list.append(p)
        all = list
    }

    static func retry() async {
        let list = all
        guard !list.isEmpty else { return }
        var keep: [PendingRevoke] = []
        for p in list {
            guard let url = URL(string: p.address) else { continue }
            let api = BekciClient(baseURL: url, token: p.token)
            do {
                var id = p.deviceId
                if id == nil { id = try await api.mobileDevices().first(where: { $0.current == true })?.id }
                if let id { try await api.revokeDevice(id: id) }
            } catch BekciError.unauthorized {
            } catch BekciError.forbidden(_) {
            } catch BekciError.notFound {
            } catch {
                keep.append(p)
            }
        }
        // Deneme sürerken eklenenler korunur.
        let added = all.filter { a in !list.contains(a) }
        all = keep + added
    }
}
