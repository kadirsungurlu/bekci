import SwiftUI
import UserNotifications

/// 515 Daha fazla > Uygulama: ayarlar (kilit, bildirim izni), gizlilik, destek, hakkında, lisanslar.
/// Bağlantılar dile göre xcstrings'ten gelir (app.privacyURL, app.supportURL).

enum AppLinks {
    static var privacy: URL { URL(string: L("app.privacyURL"))! }
    static var support: URL { URL(string: L("app.supportURL"))! }
    static let repo = URL(string: "https://github.com/kadirsungurlu/bekci")!
    static let license = URL(string: "https://github.com/kadirsungurlu/bekci/blob/main/LICENSE")!

    static var versionShort: String {
        Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? ""
    }

    static var version: String {
        let i = Bundle.main.infoDictionary
        let v = i?["CFBundleShortVersionString"] as? String ?? "-"
        let b = i?["CFBundleVersion"] as? String ?? "-"
        return L("app.versionValue", v, b)
    }
}

// MARK: Ayarlar

struct AppSettingsView: View {
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.openURL) private var openURL
    @AppStorage(AppLock.key) private var appLock = false
    @State private var notif: UNAuthorizationStatus?
    @State private var lockError: String?

    var body: some View {
        List {
            Section {
                Toggle(isOn: Binding(get: { appLock }, set: { setLock($0) })) {
                    Text(L("app.lock"))
                }
                .frame(minHeight: 44)
                .disabled(!AppLock.available && !appLock)
            } footer: {
                Text(lockError ?? (AppLock.available ? L("app.lockFooter") : L("app.lockUnavailable")))
            }
            Section {
                HStack(alignment: .firstTextBaseline) {
                    Text(L("app.notifications"))
                    Spacer(minLength: 16)
                    Text(notifText).foregroundStyle(notifColor)
                }
                .frame(minHeight: 44)
                .accessibilityElement(children: .combine)
                Button {
                    if let u = URL(string: UIApplication.openNotificationSettingsURLString) { openURL(u) }
                } label: {
                    Text(L("app.openSettings")).frame(minHeight: 44, alignment: .leading)
                }
            } footer: {
                Text(L("app.notificationsFooter"))
            }
        }
        .listStyle(.insetGrouped)
        .navigationTitle(L("app.settings"))
        .navigationBarTitleDisplayMode(.inline)
        .task { await loadNotif() }
        .onChange(of: scenePhase) { _, p in if p == .active { Task { await loadNotif() } } }
    }

    private func setLock(_ on: Bool) {
        lockError = nil
        guard on else { appLock = false; return }
        Task {
            if await AppLock.authenticate(reason: L("lock.enableReason")) {
                appLock = true
            } else {
                lockError = L("app.lockFailed")
            }
        }
    }

    private func loadNotif() async {
        notif = await UNUserNotificationCenter.current().notificationSettings().authorizationStatus
    }

    private var notifText: String {
        switch notif {
        case .authorized, .provisional, .ephemeral: return L("app.notifOn")
        case .denied: return L("app.notifOff")
        case .notDetermined: return L("app.notifAsk")
        default: return ""
        }
    }

    private var notifColor: Color {
        notif == .denied ? Theme.down : TK.ink2
    }
}

// MARK: Gizlilik

struct PrivacyView: View {
    var body: some View {
        List {
            Section {
                bullet(L("app.privacy.panel"))
                bullet(L("app.privacy.noTracking"))
                bullet(L("app.privacy.push"))
                bullet(L("app.privacy.local"))
            }
            Section {
                Link(destination: AppLinks.privacy) {
                    linkRow(L("app.privacyFull"))
                }
            }
        }
        .listStyle(.insetGrouped)
        .navigationTitle(L("app.privacy"))
        .navigationBarTitleDisplayMode(.inline)
    }

    private func bullet(_ t: String) -> some View {
        Text(t).font(.body).fixedSize(horizontal: false, vertical: true).padding(.vertical, 4)
    }
}

// MARK: Hakkında

struct AboutView: View {
    var body: some View {
        List {
            Section {
                VStack(spacing: 10) {
                    BrandMark(color: Theme.ink).frame(width: 56, height: 56).accessibilityHidden(true)
                    Text("Bekci").font(.title2.weight(.semibold))
                    Text(L("app.tagline")).font(.subheadline).foregroundStyle(TK.ink2).multilineTextAlignment(.center)
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 12)
                .accessibilityElement(children: .combine)
            }
            Section {
                HStack(alignment: .firstTextBaseline) {
                    Text(L("app.version"))
                    Spacer(minLength: 16)
                    Text(AppLinks.version).foregroundStyle(TK.ink2).monospacedDigit()
                }
                .frame(minHeight: 44)
                .accessibilityElement(children: .combine)
                Link(destination: AppLinks.repo) { linkRow(L("app.source")) }
            } footer: {
                Text(L("app.sourceFooter"))
            }
        }
        .listStyle(.insetGrouped)
        .navigationTitle(L("app.about"))
        .navigationBarTitleDisplayMode(.inline)
    }
}

// MARK: Açık kaynak lisansları

struct LicensesView: View {
    var body: some View {
        List {
            Section {
                Text(L("app.licenses.none")).fixedSize(horizontal: false, vertical: true).padding(.vertical, 4)
            } footer: {
                Text(L("app.licenses.system"))
            }
            Section {
                VStack(alignment: .leading, spacing: 4) {
                    Text("Bekci").font(.body.weight(.semibold))
                    Text("GNU Affero General Public License v3.0").font(.subheadline).foregroundStyle(TK.ink2)
                }
                .padding(.vertical, 4)
                .accessibilityElement(children: .combine)
                Link(destination: AppLinks.license) { linkRow(L("app.licenses.read")) }
            }
        }
        .listStyle(.insetGrouped)
        .navigationTitle(L("app.licenses"))
        .navigationBarTitleDisplayMode(.inline)
    }
}

/// Dış bağlantı satırı: metin + çıkış oku, 44 pt.
func linkRow(_ title: String) -> some View {
    HStack {
        Text(title).foregroundStyle(Theme.ink)
        Spacer(minLength: 8)
        Image(systemName: "arrow.up.right").font(.system(size: 13, weight: .semibold))
            .foregroundStyle(TK.ink3).accessibilityHidden(true)
    }
    .frame(minHeight: 44)
    .contentShape(Rectangle())
}
