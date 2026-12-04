import SwiftUI
import UIKit

/// Daha fazla > Bildirim kanalları (MOBIL-TASARIM-2 3.1): ad, tür, açık/kapalı, 14 günlük gönderim çubukları
/// (başarısız gün kırmızı). Kanal ekleme ve gizli değer düzenleme panelde (3.2): altta not.
struct ChannelsListView: View {
    @Environment(AppState.self) private var state
    @State private var channels: [NotificationChannel]?
    @State private var failed = false

    private var capi: ChannelsAPI? { state.api as? ChannelsAPI }

    var body: some View {
        List {
            if let channels {
                if channels.isEmpty {
                    Section { Text(L("channels.empty")).font(.body).foregroundStyle(.secondary) }
                } else {
                    Section {
                        ForEach(channels) { c in
                            NavigationLink {
                                ChannelDetailView(channel: c, usage: usage(c.id)) { updated in replace(updated) }
                            } label: {
                                ChannelRow(channel: c, usage: usage(c.id))
                            }
                        }
                    } footer: {
                        Text(L("more.sendsFooter"))
                    }
                }
            } else if failed {
                Section { Text(L("err.network")).foregroundStyle(.secondary) }
            } else {
                Section { HStack { Spacer(); ProgressView(); Spacer() } }
            }
            Section { EmptyView() } footer: { Text(L("channels.panelNote")) }
        }
        .listStyle(.insetGrouped)
        .scrollContentBackground(.hidden)
        .background(Theme.background)
        .navigationTitle(L("more.channels"))
        .navigationBarTitleDisplayMode(.inline)
        .refreshable { await load() }
        .task { await load() }
    }

    private func usage(_ id: Int) -> MoreInfo.Channel? { state.more?.channels?.first { $0.id == id } }

    private func replace(_ c: NotificationChannel) {
        if let i = channels?.firstIndex(where: { $0.id == c.id }) { channels?[i] = c }
    }

    private func load() async {
        guard let capi else { failed = true; return }
        do {
            channels = try await capi.notificationChannels()
            failed = false
        } catch {
            failed = channels == nil
        }
    }
}

/// Kanal satırı: ad ve durum, tür, 14 günlük çubuklar.
private struct ChannelRow: View {
    var channel: NotificationChannel
    var usage: MoreInfo.Channel?

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(alignment: .firstTextBaseline) {
                Text(channel.name).font(.body).foregroundStyle(channel.active ? .primary : .secondary).lineLimit(2)
                Spacer(minLength: 8)
                Text(channel.active ? L("channel.on") : L("channel.off"))
                    .font(.footnote).foregroundStyle(.secondary)
            }
            Text(subtitle).font(.footnote).foregroundStyle(.secondary).lineLimit(1)
            if let u = usage, let s = u.sends14, s.contains(where: { $0 > 0 }) {
                SendBars(sends: s, failed: ChannelUsage.failedDays(u), accessibilityText: ChannelUsage.a11y(u))
            }
        }
        .padding(.vertical, 4)
        .accessibilityElement(children: .combine)
    }

    private var subtitle: String {
        var parts = [NotificationChannel.typeName(channel.type)]
        if channel.isDefault { parts.append(L("channel.default")) }
        if channel.quiet != nil { parts.append(L("channel.quietShort")) }
        return parts.joined(separator: " · ")
    }
}

enum ChannelUsage {
    static func failedDays(_ u: MoreInfo.Channel) -> [Bool] { (u.fails14 ?? []).map { $0 > 0 } }

    static func a11y(_ u: MoreInfo.Channel) -> String {
        L("more.sends.a11y", (u.sends14 ?? []).reduce(0, +), failedDays(u).filter { $0 }.count)
    }
}

/// Kanal ayrıntısı: aç/kapat, test gönder, kurallar özeti, maskeli ayarlar (yalnız okunur).
struct ChannelDetailView: View {
    @Environment(AppState.self) private var state
    @State var channel: NotificationChannel
    var usage: MoreInfo.Channel?
    var onChange: (NotificationChannel) -> Void

    @State private var switching = false
    @State private var testing = false
    @State private var result: TestResult?
    @State private var error: String?

    enum TestResult: Equatable { case sent, failed(String) }

    private var capi: ChannelsAPI? { state.api as? ChannelsAPI }

    var body: some View {
        List {
            Section {
                Toggle(isOn: Binding(get: { channel.active }, set: { setActive($0) })) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(L("channel.active"))
                        Text(channel.active ? L("channel.activeOn") : L("channel.activeOff"))
                            .font(.footnote).foregroundStyle(.secondary)
                    }
                }
                .disabled(switching || capi == nil)
                .accessibilityIdentifier("channel.active")
                row(L("channel.type"), NotificationChannel.typeName(channel.type))
                if channel.isDefault { row(L("channel.defaultTitle"), L("channel.yes")) }
                if let error { Text(error).font(.footnote).foregroundStyle(Theme.down) }
            }

            if let u = usage, let s = u.sends14 {
                Section(L("channel.last14")) {
                    VStack(alignment: .leading, spacing: 8) {
                        SendBars(sends: s, failed: ChannelUsage.failedDays(u), accessibilityText: ChannelUsage.a11y(u))
                        Text(L("channel.sendsSummary", s.reduce(0, +), ChannelUsage.failedDays(u).filter { $0 }.count))
                            .font(.footnote).foregroundStyle(.secondary)
                            .accessibilityHidden(true)
                    }
                    .padding(.vertical, 4)
                }
            }

            Section {
                Button { sendTest() } label: {
                    HStack {
                        Text(L("channel.test"))
                        Spacer()
                        if testing { ProgressView() }
                    }
                    .frame(minHeight: 32)
                }
                .disabled(testing || capi == nil)
                .accessibilityIdentifier("channel.test")
                if let result {
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        switch result {
                        case .sent:
                            StatusMark(tone: .ok, scale: 0.8)
                            Text(L("channel.testSent")).font(.footnote)
                        case .failed(let m):
                            StatusMark(tone: .down, scale: 0.8)
                            Text(m).font(.footnote).foregroundStyle(Theme.down)
                        }
                    }
                    .accessibilityElement(children: .combine)
                }
            } footer: {
                Text(L("channel.testNote"))
            }

            Section(L("channel.rules")) {
                row(L("channel.events"), eventsText, multiline: true)
                row(L("channel.quiet"), quietText, multiline: true)
                row(L("channel.delay"), channel.delayMin > 0 ? L("channel.minutes", channel.delayMin) : L("channel.delayNone"))
                row(L("channel.escalate"), channel.escalateMin > 0 ? L("channel.minutes", channel.escalateMin) : L("channel.escalateNone"))
                row(L("channel.lang"), langText)
                if channel.tagRules > 0 { row(L("channel.tagRules"), "\(channel.tagRules)") }
            }

            let rows = channel.configRows
            Section {
                if rows.isEmpty {
                    Text(L("channel.configEmpty")).font(.footnote).foregroundStyle(.secondary)
                }
                ForEach(rows) { r in
                    VStack(alignment: .leading, spacing: 2) {
                        Text(r.key).font(.footnote.monospaced()).foregroundStyle(.secondary)
                        Text(r.secret ? L("channel.secretHidden") : r.value)
                            .font(.body).foregroundStyle(r.secret ? .secondary : .primary)
                            .lineLimit(3).textSelection(.enabled)
                    }
                    .padding(.vertical, 2)
                    .accessibilityElement(children: .combine)
                }
            } header: {
                Text(L("channel.config"))
            } footer: {
                Text(L("channel.configNote"))
            }
        }
        .listStyle(.insetGrouped)
        .scrollContentBackground(.hidden)
        .background(Theme.background)
        .navigationTitle(channel.name)
        .navigationBarTitleDisplayMode(.inline)
    }

    // MARK: Metinler

    private func row(_ title: String, _ value: String, multiline: Bool = false) -> some View {
        HStack(alignment: .firstTextBaseline) {
            Text(title)
            Spacer(minLength: 12)
            Text(value).foregroundStyle(.secondary).multilineTextAlignment(.trailing)
                .lineLimit(multiline ? nil : 1)
        }
        .accessibilityElement(children: .combine)
    }

    private var eventsText: String {
        guard let ids = channel.eventGroupIds else { return L("channel.eventsAll") }
        if ids.isEmpty { return L("channel.eventsNone") }
        return ids.map { L("channel.event.\($0)") }.joined(separator: ", ")
    }

    private var quietText: String {
        guard let q = channel.quiet else { return L("channel.quietNone") }
        var s = "\(q.start)-\(q.end)"
        if let tz = q.tz, !tz.isEmpty { s += ", \(tz)" }
        return s + "\n" + (q.mode == "none" ? L("channel.quietModeNone") : L("channel.quietModeCritical"))
    }

    private var langText: String {
        switch channel.lang {
        case "tr": return "Türkçe"
        case "en": return "English"
        default: return L("channel.langPanel")
        }
    }

    // MARK: Eylemler

    private func setActive(_ on: Bool) {
        guard let capi, on != channel.active else { return }
        let before = channel
        channel.active = on
        switching = true; error = nil
        Task {
            do {
                let c = try await capi.setChannelActive(id: before.id, active: on)
                channel = c
                onChange(c)
                UINotificationFeedbackGenerator().notificationOccurred(.success)
            } catch {
                channel = before
                self.error = AppState.errorText(error)
                UINotificationFeedbackGenerator().notificationOccurred(.error)
            }
            switching = false
        }
    }

    private func sendTest() {
        guard let capi else { return }
        testing = true; result = nil
        Task {
            do {
                try await capi.testChannel(channel)
                result = .sent
                UINotificationFeedbackGenerator().notificationOccurred(.success)
                UIAccessibility.post(notification: .announcement, argument: L("channel.testSent"))
            } catch {
                let m = AppState.errorText(error)
                result = .failed(m)
                UINotificationFeedbackGenerator().notificationOccurred(.error)
                UIAccessibility.post(notification: .announcement, argument: m)
            }
            testing = false
        }
    }
}
