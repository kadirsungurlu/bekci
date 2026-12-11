import Foundation
import UIKit
import UserNotifications

/// Anlık bildirimler: izin, belirteç kaydı, kategori/eylemler ve eylemlerin
/// uygulamayı öne getirmeden panele iletilmesi. Panel tarafı: iOS bildirim
/// kanalı (docs/PUSH-ROLE.md). Kategori adları panelle aynı olmalı.
@MainActor
final class PushManager: NSObject, UNUserNotificationCenterDelegate {
    static let shared = PushManager()

    static let incidentCategory = "BEKCI_INCIDENT"
    static let resolvedCategory = "BEKCI_RESOLVED"
    static let infoCategory = "BEKCI_INFO"
    static let ackAction = "BEKCI_ACK"
    static let snoozeAction = "BEKCI_SNOOZE"
    static let snoozeMinutes = 60

    /// Açılışta (didFinishLaunching) çağrılır: eylem yanıtları uygulama
    /// arka planda başlatıldığında da bu temsilciye gelir.
    func configure() {
        let center = UNUserNotificationCenter.current()
        center.delegate = self
        // Kilit ekranından eylem için cihaz kilidinin açılması gerekir;
        // Face ID imzası (tehlikeli eylemler) bu eylemlerde istenmez.
        let ack = UNNotificationAction(identifier: Self.ackAction, title: L("push.action.ack"),
                                       options: [.authenticationRequired])
        let snooze = UNNotificationAction(identifier: Self.snoozeAction, title: L("push.action.snooze"),
                                          options: [.authenticationRequired])
        center.setNotificationCategories([
            UNNotificationCategory(identifier: Self.incidentCategory, actions: [ack, snooze], intentIdentifiers: []),
            UNNotificationCategory(identifier: Self.resolvedCategory, actions: [], intentIdentifiers: []),
            UNNotificationCategory(identifier: Self.infoCategory, actions: [], intentIdentifiers: []),
        ])
    }

    /// İzin ister (ilk kez) ve APNs belirteci alır; belirteç AppDelegate
    /// üzerinden AppState.registerPush ile panele gider.
    func requestAndRegister() async {
        let center = UNUserNotificationCenter.current()
        let settings = await center.notificationSettings()
        switch settings.authorizationStatus {
        case .notDetermined:
            let granted = (try? await center.requestAuthorization(options: [.alert, .sound, .badge])) ?? false
            if granted { UIApplication.shared.registerForRemoteNotifications() }
        case .authorized, .provisional, .ephemeral:
            UIApplication.shared.registerForRemoteNotifications()
        default:
            break
        }
    }

    /// Yalnız izin önceden verilmişse belirteci tazeler (açılışta; izin sormaz).
    func refreshIfAuthorized() async {
        let settings = await UNUserNotificationCenter.current().notificationSettings()
        if [.authorized, .provisional, .ephemeral].contains(settings.authorizationStatus) {
            UIApplication.shared.registerForRemoteNotifications()
        }
    }

    // MARK: UNUserNotificationCenterDelegate

    nonisolated func userNotificationCenter(_ center: UNUserNotificationCenter, willPresent notification: UNNotification) async -> UNNotificationPresentationOptions {
        Task { @MainActor in await AppState.shared.refresh() }
        return [.banner, .list, .sound]
    }

    nonisolated func userNotificationCenter(_ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse) async {
        let info = response.notification.request.content.userInfo
        let incident = (info["incident_id"] as? NSNumber)?.intValue ?? (info["incident_id"] as? Int)
        let action = response.actionIdentifier
        let panel = info["panel_id"] as? String
        await PushManager.shared.handle(action: action, incidentId: incident, panelId: panel)
    }

    private func handle(action: String, incidentId: Int?, panelId: String?) async {
        let state = AppState.shared
        await state.bootstrap() // arka planda başlatıldıysa oturumu yükler
        // Başka panelin (ya da kimliği bilinmeyen) bildirimi bu hesabın olayına dokunmaz:
        // aynı numaralı olay başka panelde başka şeydir (GUV3-O2). Yalnız uygulama açılır.
        guard Account.pushMatches(payloadPanel: panelId, accountPanel: state.account?.panelId) else { return }
        switch action {
        case Self.ackAction:
            if let id = incidentId { _ = await state.ack(id) }
        case Self.snoozeAction:
            if let id = incidentId { _ = await state.snooze(id, minutes: Self.snoozeMinutes) }
        case UNNotificationDefaultActionIdentifier:
            if incidentId != nil { state.tab = .incidents }
            state.openIncidentId = incidentId
        default:
            break
        }
    }
}
