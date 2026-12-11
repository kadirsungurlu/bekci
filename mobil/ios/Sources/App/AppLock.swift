import SwiftUI
import UIKit
import LocalAuthentication

/// 519 uygulama kilidi: Ayarlar'daki "appLock" açıkken açılışta ve arka plandan dönüşte
/// Face ID / Touch ID / cihaz parolası ister. Kilit ve uygulama değiştirici örtüsü ayrı bir
/// pencerede durur; böylece açık sayfaların (sheet, fullScreenCover) da üstünü kapatır.
@MainActor
@Observable
final class AppLock {
    static let shared = AppLock()
    static let key = "appLock"

    /// Ekran görüntüsü, örnek ve UI testi argümanlarında (-Bekci...) kilit hiç devreye girmez.
    /// Yalnız DEBUG: yayın derlemesinde başlatma argümanı kilidi kapatamaz (güvenlik 3/3 D10).
    #if DEBUG
    static let suppressed = ProcessInfo.processInfo.arguments.contains { $0.hasPrefix("-Bekci") }
    #else
    static let suppressed = false
    #endif

    /// Kimlik doğrulama bekleniyor (içerik gizli, "Kilidi aç" düğmesi).
    private(set) var locked = false
    /// Yalnız örtü: uygulama değiştirici önizlemesinde içerik görünmesin.
    private(set) var covered = false
    private(set) var authenticating = false
    private var window: UIWindow?

    var enabled: Bool { !Self.suppressed && UserDefaults.standard.bool(forKey: Self.key) }

    private init() {
        locked = enabled
    }

    /// Cihazda parola/biyometri tanımlı mı (yoksa kilit açılamaz, anahtar kapalı kalır).
    static var available: Bool {
        LAContext().canEvaluatePolicy(.deviceOwnerAuthentication, error: nil)
    }

    /// Sahne durumu değişti (BekciApp). Arka plana giden uygulama dönüşte kilitlenir.
    func scenePhaseChanged(_ phase: ScenePhase) {
        guard enabled else {
            // Kilit kapalıyken de uygulama değiştirici görüntüsü örtülür (güvenlik 3/3 D9). Yalnız
            // arka planda: inactive her Face ID onayında da olur, kilitsiz kullanıcıda örtü yanıp sönmesin.
            locked = false
            if phase == .background { covered = !Self.suppressed } else if phase == .active { covered = false }
            update(); return
        }
        switch phase {
        case .background:
            // Kimlik penceresi açıkken sahne arka plana geçmez; yine de doğrulama sürerken kilitleme.
            if !authenticating { locked = true }
            covered = true
        case .inactive:
            // Kimlik doğrulama penceresi de sahneyi inactive yapar: o sırada örtü zaten kilit ekranı.
            covered = true
        case .active:
            covered = false
            if locked && !authenticating { Task { await unlock() } }
        @unknown default:
            break
        }
        update()
    }

    /// Face ID / Touch ID, olmazsa cihaz parolası.
    func unlock() async {
        guard locked, !authenticating else { return }
        guard Self.available else {
            // Parola kaldırılmışsa kilit anlamsız: kapatılır, içerik açılır.
            UserDefaults.standard.set(false, forKey: Self.key)
            locked = false; update(); return
        }
        authenticating = true
        let ok = await Self.authenticate(reason: L("lock.reason"))
        authenticating = false
        if ok { locked = false }
        update()
    }

    /// Ayarlar'da anahtarı açarken önce doğrulama istenir (yanlışlıkla kilitlenmesin).
    static func authenticate(reason: String) async -> Bool {
        let ctx = LAContext()
        ctx.localizedCancelTitle = L("common.cancel")
        return (try? await ctx.evaluatePolicy(.deviceOwnerAuthentication, localizedReason: reason)) ?? false
    }

    // MARK: Pencere

    private func update() {
        if locked || covered { show() } else { hide() }
    }

    private func show() {
        guard window == nil else { return }
        guard let scene = UIApplication.shared.connectedScenes
            .compactMap({ $0 as? UIWindowScene })
            .first(where: { $0.activationState != .unattached }) else { return }
        let w = UIWindow(windowScene: scene)
        w.windowLevel = .alert + 1
        let host = UIHostingController(rootView: LockScreen().environment(self))
        host.view.backgroundColor = .clear
        w.rootViewController = host
        w.makeKeyAndVisible()
        window = w
    }

    private func hide() {
        guard let w = window else { return }
        w.isHidden = true
        window = nil
        w.windowScene?.windows.first(where: { $0 !== w && !$0.isHidden })?.makeKey()
    }
}

/// Kilit ekranı: marka işareti; kilitliyken "Kilidi aç" düğmesi. Örtü kipinde yalnız işaret.
struct LockScreen: View {
    @Environment(AppLock.self) private var lock
    /// Ekran testi (-BekciLockDemo): kilitli görünüm, doğrulama başlatılmaz.
    var demo = false
    private var showLocked: Bool { demo || lock.locked }

    var body: some View {
        VStack(spacing: 22) {
            Spacer()
            BrandMark(color: Theme.ok).frame(width: 64, height: 64).accessibilityHidden(true)
            Text("Bekci").font(.title2.weight(.semibold)).foregroundStyle(Theme.ink)
            if showLocked {
                Text(L("lock.locked")).font(.body).foregroundStyle(TK.ink2).multilineTextAlignment(.center)
                Button {
                    if !demo { Task { await lock.unlock() } }
                } label: {
                    Label(L("lock.unlock"), systemImage: "faceid")
                        .frame(minWidth: 180, minHeight: 44)
                }
                .buttonStyle(ActionButtonStyle(prominent: true))
                .disabled(lock.authenticating)
                .padding(.top, 6)
            }
            Spacer()
        }
        .padding(32)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(TK.bg.ignoresSafeArea())
    }
}
