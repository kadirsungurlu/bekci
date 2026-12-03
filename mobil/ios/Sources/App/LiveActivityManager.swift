import ActivityKit
import Foundation

/// Canlı Etkinlik (545): açık olay kilit ekranında ve Dynamic Island'da.
/// - Uygulama açıkken: yeni (onaysız, son 24 saat) olay için etkinliği kendisi başlatır,
///   yenilemede durumu günceller, kapanan olayın etkinliğini bitirir.
/// - Uygulama kapalıyken: panel APNs ile (apns-push-type liveactivity) başlatır (iOS 17.2+),
///   onay/susturma/kapanışta günceller. Bunun için belirteçler panele gider
///   (POST /api/mobile/push type activity_start | activity; panel features.live_activity).
@MainActor
final class LiveActivityManager {
    static let shared = LiveActivityManager()

    /// Aynı anda en çok bu kadar etkinlik (sistem sınırı daha yüksek; kilit ekranı kalabalıklaşmasın).
    static let maxActivities = 3
    /// Kapanan olayın etkinliği kilit ekranında bu kadar kalır (panelle aynı).
    static let endLinger: TimeInterval = 15 * 60

    private var observing = false
    private var tokenTasks: [String: Task<Void, Never>] = [:]
    /// Gönderilmeyi bekleyen belirteçler: anahtar "start" ya da olay kimliği.
    private var pending: [String: (token: String, incidentId: Int?)] = [:]
    private var sent: Set<String> = []

    private static var env: String {
        #if DEBUG
        return "sandbox"
        #else
        return "production"
        #endif
    }

    /// Oturum açılınca bir kez: belirteç akışlarını dinler.
    func start() {
        guard !observing else { return }
        observing = true
        if #available(iOS 17.2, *) {
            Task {
                for await data in Activity<IncidentActivityAttributes>.pushToStartTokenUpdates {
                    self.queue(key: "start", token: data.hexString, incidentId: nil)
                }
            }
        }
        for a in Activity<IncidentActivityAttributes>.activities { observe(a) }
        Task {
            for await a in Activity<IncidentActivityAttributes>.activityUpdates { self.observe(a) }
        }
    }

    private func observe(_ a: Activity<IncidentActivityAttributes>) {
        guard tokenTasks[a.id] == nil else { return }
        let incident = a.attributes.incidentID
        tokenTasks[a.id] = Task {
            for await data in a.pushTokenUpdates {
                self.queue(key: "\(incident)", token: data.hexString, incidentId: incident)
            }
        }
    }

    private func queue(key: String, token: String, incidentId: Int?) {
        pending[key] = (token, incidentId)
        Task { await flush() }
    }

    /// Bekleyen belirteçleri panele gönderir (panel destekliyorsa; demo değilse).
    func flush() async {
        let state = AppState.shared
        guard let api = state.api, let acc = state.account, !acc.demo,
              state.features?.liveActivity == true else { return }
        for (key, item) in pending {
            let mark = "\(key):\(item.token)"
            if sent.contains(mark) { pending[key] = nil; continue }
            let type = item.incidentId == nil ? "activity_start" : "activity"
            do {
                try await api.registerActivity(token: item.token, env: Self.env, type: type, incidentId: item.incidentId)
                sent.insert(mark)
                pending[key] = nil
            } catch BekciError.unauthorized {
                return
            } catch {
                // 404/409: olay yok ya da kapanmış; yeniden denemenin anlamı yok.
                pending[key] = nil
            }
        }
    }

    /// Yenilemeden sonra: etkinlikleri olay listesiyle eşitler.
    func sync(incidents: [Incident], now: Int) async {
        start()
        let byId = Dictionary(incidents.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
        let current = Activity<IncidentActivityAttributes>.activities
        var have = Set<Int>()
        for a in current {
            let id = a.attributes.incidentID
            guard let inc = byId[id] else {
                // Listede yok (çok eski ya da silinmiş): açık değil sayılır.
                if a.activityState == .active {
                    var st = a.content.state
                    st.status = "resolved"
                    st.ended = st.ended ?? now
                    await a.end(ActivityContent(state: st, staleDate: nil), dismissalPolicy: .immediate)
                }
                continue
            }
            let st = IncidentActivityAttributes.ContentState(incident: inc, now: now)
            if !inc.isOpen {
                if a.activityState == .active {
                    await a.end(ActivityContent(state: st, staleDate: nil),
                                dismissalPolicy: .after(Date().addingTimeInterval(Self.endLinger)))
                }
                continue
            }
            have.insert(id)
            if a.activityState == .active, a.content.state != st {
                await a.update(ActivityContent(state: st, staleDate: nil))
            }
        }
        guard ActivityAuthorizationInfo().areActivitiesEnabled else {
            await flush()
            return
        }
        var count = Activity<IncidentActivityAttributes>.activities.filter { $0.activityState == .active }.count
        let fresh = incidents
            .filter { $0.isOpen && !$0.isAcked && !$0.isSnoozed(now: now) && now - $0.startedAt < 24 * 3600 && !have.contains($0.id) }
            .sorted { $0.startedAt > $1.startedAt }
        for inc in fresh where count < Self.maxActivities {
            let attrs = IncidentActivityAttributes(incidentID: inc.id, title: inc.displayName, kind: inc.activityKind)
            let st = IncidentActivityAttributes.ContentState(incident: inc, now: now)
            if let a = try? Activity.request(attributes: attrs, content: ActivityContent(state: st, staleDate: nil), pushType: .token) {
                observe(a)
                count += 1
            }
        }
        await flush()
    }

    /// Çıkışta: tüm etkinlikler kapanır, belirteç kayıtları unutulur (panel cihazı zaten siler).
    func signOut() async {
        for a in Activity<IncidentActivityAttributes>.activities {
            await a.end(nil, dismissalPolicy: .immediate)
        }
        pending.removeAll()
        sent.removeAll()
    }
}

extension Incident {
    var activityKind: String {
        if serverId != nil && (serverId ?? 0) > 0 { return "server" }
        if monitorId != nil && (monitorId ?? 0) > 0 { return "monitor" }
        return "manual"
    }
}

private extension Data {
    var hexString: String { map { String(format: "%02x", $0) }.joined() }
}
