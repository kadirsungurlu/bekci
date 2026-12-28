import SwiftUI

// Sunucu yönetimi ekranları (540, MOBIL-TASARIM-2 3.1 Sunucular, 7 ağaç):
// Sunucu ayrıntısı -> Uyarı kuralları, Bildirim kanalları, Sertifikalar, Denetimler (yönetici).
// Taslakta bu alt ekranlar çizilmedi; dil izleyici/bakım formlarıyla aynı (insetGrouped, alt çizgili bölüm başlığı).

extension AppState {
    /// Sunucu yönetimi açık mı: panel features.server_manage + yönetim düzeyi + editor/admin rolü.
    var canManageServers: Bool {
        features?.serverManage == true && canManage && ["admin", "editor"].contains(account?.role ?? "")
    }
    /// Denetim aç/kapat yalnız yönetici (panel s.admin sarmalayıcısı).
    var canManageChecks: Bool { canManageServers && account?.role == "admin" }
    var serverManageAPI: ServerManageAPI? { api as? ServerManageAPI }
}

// MARK: Ayrıntıdaki giriş satırları

struct ServerManageSection: View {
    @Environment(AppState.self) private var state
    let serverId: Int
    @State private var info: ServerManageInfo?
    @State private var certWarn: Int?
    @State private var checks: [ServerCheck]?

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            SectionTitle(L("sm.title"))
            VStack(spacing: 0) {
                link("sm.rules", icon: "slider.horizontal.3", L("sm.rules"), rulesValue) { ServerRulesView(serverId: serverId) }
                Divider().padding(.leading, 46)
                link("sm.channels", icon: "bell", L("sm.channels"), info.map { L("sm.channelCount", $0.bindings.count) }) {
                    ServerChannelsView(serverId: serverId)
                }
                Divider().padding(.leading, 46)
                link("sm.certs", icon: "lock.shield", L("sm.certs"), certValue, warn: (certWarn ?? 0) > 0) { ServerCertsView(serverId: serverId) }
                if state.canManageChecks {
                    Divider().padding(.leading, 46)
                    link("sm.checks", icon: "checklist", L("sm.checks"), checks.map { L("sm.checkCount", $0.count) },
                         warn: checks?.contains { $0.enabled && ($0.status == "warning" || $0.status == "critical") } ?? false) {
                        ServerChecksView(serverId: serverId)
                    }
                }
            }
            .background(Theme.surface, in: RoundedRectangle(cornerRadius: 12))
        }
        .task { await load() }
    }

    private var rulesValue: String? {
        guard let r = info?.rules else { return nil }
        let off = r.filter { !$0.active }.count
        return off > 0 ? L("sm.ruleCountOff", r.count, off) : L("sm.ruleCount", r.count)
    }

    private var certValue: String? {
        guard let n = certWarn else { return nil }
        return n > 0 ? L("sm.certWarn", n) : L("sm.certNone")
    }

    private func link<D: View>(_ id: String, icon: String, _ title: String, _ value: String?, warn: Bool = false,
                               @ViewBuilder _ dest: @escaping () -> D) -> some View {
        NavigationLink(destination: dest) {
            HStack(spacing: 12) {
                Image(systemName: icon).font(.body).foregroundStyle(.secondary).frame(width: 22)
                Text(title).font(.body).foregroundStyle(Theme.ink)
                Spacer(minLength: 8)
                if let value {
                    Text(value).font(.subheadline).foregroundStyle(warn ? Theme.degraded : .secondary)
                }
                Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(.tertiary)
            }
            .padding(.horizontal, 14).padding(.vertical, 12)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier(id)
    }

    private func load() async {
        guard let api = state.serverManageAPI else { return }
        let wantChecks = state.canManageChecks
        let id = serverId
        let i = Parallel { try await api.serverManageInfo(id: id) }
        let c = Parallel { try await api.serverCerts(id: id) }
        let k = wantChecks ? Parallel { try await api.serverChecks(id: id) } : nil
        let inf = try? await i.value, certs = try? await c.value, chk = try? await k?.value
        info = inf
        if let certs { certWarn = certs.filter { CertGroup.of($0, now: state.now) == .warn }.count }
        checks = chk
    }
}

// MARK: Uyarı kuralları

struct ServerRulesView: View {
    @Environment(AppState.self) private var state
    let serverId: Int
    @State private var rules: [RuleInput] = []
    @State private var loaded = false
    @State private var error: String?
    @State private var editing: RuleEdit?

    struct RuleEdit: Identifiable {
        var rule: RuleInput
        var isNew: Bool
        var id: String { rule.id + (isNew ? "+" : "") }
    }

    var body: some View {
        List {
            if let error {
                Section { Text(error).font(.subheadline).foregroundStyle(Theme.down) }
            }
            Section {
                ForEach(rules) { r in
                    HStack(spacing: 12) {
                        Button { editing = RuleEdit(rule: r, isNew: false) } label: {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(r.title).font(.body).foregroundStyle(r.active ? Theme.ink : .secondary)
                                if !r.summary.isEmpty {
                                    Text(r.summary).font(.subheadline).foregroundStyle(.secondary)
                                }
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityIdentifier("rule." + r.metric)
                        Toggle(L("sm.rule.active"), isOn: activeBinding(r)).labelsHidden()
                    }
                    .accessibilityHint(L("sm.rule.editHint"))
                }
                .onDelete { idx in
                    var next = rules
                    next.remove(atOffsets: idx)
                    Task { await save(next) }
                }
            } footer: {
                Text(L("sm.rules.footer"))
            }
        }
        .listStyle(.insetGrouped)
        .scrollContentBackground(.hidden)
        .background(Theme.background)
        .overlay { if !loaded { ProgressView() } }
        .navigationTitle(L("sm.rules"))
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .primaryAction) {
                Menu {
                    ForEach(RuleMetric.addable.filter { m in !rules.contains { $0.metric == m && $0.mount.isEmpty } }, id: \.self) { m in
                        Button(RuleMetric.name(m)) {
                            let thr: Double = RuleMetric.thresholdless(m) ? 0 : (m == "load" ? 2 : m == "temp" ? 80 : m == "net" ? 100 : 90)
                            editing = RuleEdit(rule: RuleInput(metric: m, threshold: thr, minutes: m == "offline" ? 3 : 5, active: true), isNew: true)
                        }
                    }
                } label: { Image(systemName: "plus") }
                .accessibilityLabel(L("sm.rule.add"))
            }
        }
        .sheet(item: $editing) { e in
            RuleEditSheet(serverId: serverId, rule: e.rule, isNew: e.isNew) { r in
                var next = rules
                if let i = next.firstIndex(where: { $0.id == r.id }) { next[i] = r } else { next.append(r) }
                return await save(next)
            }
        }
        .task { await load() }
        .refreshable { await load() }
    }

    private func activeBinding(_ r: RuleInput) -> Binding<Bool> {
        Binding(get: { r.active }, set: { v in
            var next = rules
            if let i = next.firstIndex(where: { $0.id == r.id }) { next[i].active = v }
            Task { await save(next) }
        })
    }

    private func load() async {
        guard let api = state.serverManageAPI else { return }
        do {
            rules = try await api.serverManageInfo(id: serverId).rules
            error = nil
        } catch { self.error = AppState.errorText(error) }
        loaded = true
    }

    /// Kuralların tamamı gönderilir (panel PUT listeyi değiştirir; denetim kuralları panelde korunur).
    @discardableResult
    private func save(_ next: [RuleInput]) async -> String? {
        guard let api = state.serverManageAPI else { return L("err.network") }
        let old = rules
        rules = next
        do {
            rules = try await api.saveServerRules(id: serverId, next)
            error = nil
            return nil
        } catch {
            rules = old
            let t = AppState.errorText(error)
            self.error = t
            return t
        }
    }
}

struct RuleEditSheet: View {
    @Environment(AppState.self) private var state
    @Environment(\.dismiss) private var dismiss
    let serverId: Int
    @State var rule: RuleInput
    let isNew: Bool
    let onSave: (RuleInput) async -> String?
    @State private var series: [ServerSeriesPoint] = []
    @State private var seriesLoaded = false
    @State private var thresholdText = ""
    @State private var warnOn = false
    @State private var busy = false
    @State private var error: String?

    init(serverId: Int, rule: RuleInput, isNew: Bool, onSave: @escaping (RuleInput) async -> String?) {
        self.serverId = serverId
        self._rule = State(initialValue: rule)
        self.isNew = isNew
        self.onSave = onSave
        self._warnOn = State(initialValue: rule.warnThreshold > 0)
    }

    private static let minuteSteps = [1, 2, 3, 5, 10, 15, 30, 60, 120, 240, 720, 1440]
    private var hasThreshold: Bool { !RuleMetric.thresholdless(rule.metric) }
    private var percent: Bool { RuleMetric.isPercent(rule.metric) }

    var body: some View {
        NavigationStack {
            Form {
                if hasThreshold {
                    Section {
                        if let k = RuleMetric.seriesKey(rule.metric) { chart(k) }
                        if percent {
                            sliderRow(L("sm.rule.threshold"), value: $rule.threshold, tint: Theme.down)
                        } else {
                            HStack {
                                Text(L("sm.rule.threshold"))
                                Spacer()
                                TextField("", text: $thresholdText)
                                    .keyboardType(.decimalPad).multilineTextAlignment(.trailing)
                                    .frame(maxWidth: 120)
                                    .onChange(of: thresholdText) { _, v in
                                        if let d = Double(v.replacingOccurrences(of: ",", with: ".")) { rule.threshold = d }
                                    }
                            }
                        }
                        if percent && !rule.below {
                            Toggle(L("sm.rule.warnFirst"), isOn: $warnOn.animation())
                                .onChange(of: warnOn) { _, on in
                                    rule.warnThreshold = on ? max(1, min(rule.threshold - 5, (rule.threshold * 0.9).rounded())) : 0
                                }
                            if warnOn { sliderRow(L("sm.rule.warnAt"), value: $rule.warnThreshold, tint: Theme.degraded) }
                        }
                    } header: { Text(RuleMetric.name(rule.metric) + (rule.mount.isEmpty ? "" : " " + rule.mount)) } footer: { Text(L("sm.rule.range", RuleMetric.value(rule.metric, RuleMetric.range(rule.metric).lowerBound),
                                     RuleMetric.value(rule.metric, RuleMetric.range(rule.metric).upperBound))) }
                }
                Section {
                    if !RuleMetric.minutesUnused(rule.metric) {
                        Picker(L("sm.rule.minutes"), selection: $rule.minutes) {
                            ForEach(Array(Set(Self.minuteSteps + [rule.minutes])).sorted(), id: \.self) {
                                Text(L("rule.minutesValue", $0)).tag($0)
                            }
                        }
                    }
                    Toggle(L("sm.rule.active"), isOn: $rule.active)
                } header: { if !hasThreshold { Text(RuleMetric.name(rule.metric)) } } footer: { if !RuleMetric.minutesUnused(rule.metric) { Text(L("sm.rule.minutesHint")) } }

                if let error {
                    Section { Text(error).font(.subheadline).foregroundStyle(Theme.down) }
                }
            }
            .scrollContentBackground(.hidden)
            .background(Theme.background)
            .navigationTitle(isNew ? L("sm.rule.add") : L("sm.rule.edit"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common.cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    if busy { ProgressView() } else {
                        Button(L("sm.save")) { save() }.fontWeight(.semibold).disabled(validation != nil)
                    }
                }
            }
            .task { await prepare() }
        }
        .interactiveDismissDisabled(busy)
    }

    /// Eşik seçerken son 24 saat: kesikli çizgi eşik, aşan kısım kehribar (ThresholdMiniChart).
    @ViewBuilder
    private func chart(_ k: KeyPath<ServerSeriesPoint, Double?>) -> some View {
        let pts = series.compactMap { p in p[keyPath: k].map { ValuePoint(date: Date(timeIntervalSince1970: TimeInterval(p.t)), value: $0) } }
        let thr = rule.warnThreshold > 0 ? rule.warnThreshold : rule.threshold
        let end = Date(timeIntervalSince1970: TimeInterval(state.now))
        VStack(alignment: .leading, spacing: 6) {
            Text(L("sm.rule.last24h")).font(.footnote).foregroundStyle(.secondary)
            if pts.count > 1 {
                let over = pts.filter { $0.value >= thr }.count
                let step = pts.count > 1 ? (pts[pts.count - 1].date.timeIntervalSince(pts[0].date)) / Double(pts.count - 1) : 0
                ThresholdMiniChart(points: pts, threshold: thr, xDomain: end.addingTimeInterval(-86400)...end, showAxis: true,
                                   accessibilityText: L("server.a11y.mini", RuleMetric.name(rule.metric),
                                                        Fmt.percent(pts.map(\.value).min()), Fmt.percent(pts.map(\.value).max()))
                                       + " " + L("server.a11y.threshold", Fmt.percent(thr), over))
                    .frame(height: 70)
                Text(over == 0 ? L("sm.rule.neverOver", Fmt.percent(pts.map(\.value).max()))
                               : L("sm.rule.overFor", Fmt.duration(Int(Double(over) * step))))
                    .font(.footnote).foregroundStyle(over == 0 ? Color.secondary : Theme.degraded)
            } else if seriesLoaded {
                Text(L("monitor.noData")).font(.footnote).foregroundStyle(.secondary).frame(height: 46)
            } else {
                ProgressView().frame(maxWidth: .infinity).frame(height: 70)
            }
        }
        .padding(.vertical, 4)
    }

    private func sliderRow(_ title: String, value: Binding<Double>, tint: Color) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack {
                Text(title)
                Spacer()
                Text(Fmt.percent(value.wrappedValue)).font(.body.monospacedDigit().weight(.semibold))
            }
            Slider(value: value, in: 1...100, step: 1).tint(tint)
                .accessibilityLabel(title)
                .accessibilityValue(Fmt.percent(value.wrappedValue))
        }
    }

    private var validation: String? {
        if hasThreshold {
            let r = RuleMetric.range(rule.metric)
            if !r.contains(rule.threshold) { return L("sm.rule.range", RuleMetric.value(rule.metric, r.lowerBound), RuleMetric.value(rule.metric, r.upperBound)) }
            if rule.warnThreshold > 0 && rule.warnThreshold >= rule.threshold { return L("sm.rule.warnBelow") }
        }
        return nil
    }

    private func prepare() async {
        if !percent && hasThreshold { thresholdText = rule.threshold.formatted(.number.precision(.fractionLength(0...2)).grouping(.never)) }
        guard RuleMetric.seriesKey(rule.metric) != nil, let api = state.api else { seriesLoaded = true; return }
        series = (try? await api.serverStats(id: serverId, range: "24h"))?.reduced() ?? []
        seriesLoaded = true
    }

    private func save() {
        if let v = validation { error = v; return }
        busy = true
        Task {
            let e = await onSave(rule)
            busy = false
            if let e { error = e } else { dismiss() }
        }
    }
}

// MARK: Bildirim kanalları

struct ServerChannelsView: View {
    @Environment(AppState.self) private var state
    let serverId: Int
    @State private var channels: [ChannelBrief] = []
    @State private var bindings: [ChannelBinding] = []
    @State private var loaded = false
    @State private var error: String?

    var body: some View {
        List {
            if let error {
                Section { Text(error).font(.subheadline).foregroundStyle(Theme.down) }
            }
            Section {
                ForEach(channels) { c in
                    VStack(alignment: .leading, spacing: 8) {
                        Toggle(isOn: onBinding(c)) {
                            VStack(alignment: .leading, spacing: 1) {
                                Text(c.name).font(.body)
                                Text(c.active == false ? L("sm.channel.off", c.type ?? "") : (c.type ?? ""))
                                    .font(.footnote).foregroundStyle(.secondary)
                            }
                        }
                        if let b = bindings.first(where: { $0.notificationId == c.id }) {
                            Picker(L("sm.channel.level"), selection: levelBinding(c.id, b.level)) {
                                Text(L("sm.level.all")).tag("")
                                Text(L("sm.level.warning")).tag("warning")
                                Text(L("sm.level.critical")).tag("critical")
                            }
                            .pickerStyle(.segmented)
                        }
                    }
                    .padding(.vertical, 2)
                }
            } footer: { Text(L("sm.channels.footer")) }
        }
        .listStyle(.insetGrouped)
        .scrollContentBackground(.hidden)
        .background(Theme.background)
        .overlay {
            if !loaded { ProgressView() } else if channels.isEmpty && error == nil {
                Text(L("sm.channels.none")).foregroundStyle(.secondary).padding()
            }
        }
        .navigationTitle(L("sm.channels"))
        .navigationBarTitleDisplayMode(.inline)
        .task { await load() }
        .refreshable { await load() }
    }

    private func onBinding(_ c: ChannelBrief) -> Binding<Bool> {
        Binding(get: { bindings.contains { $0.notificationId == c.id } }, set: { on in
            var next = bindings.filter { $0.notificationId != c.id }
            if on { next.append(ChannelBinding(notificationId: c.id, level: "")) }
            Task { await save(next) }
        })
    }

    private func levelBinding(_ id: Int, _ cur: String) -> Binding<String> {
        Binding(get: { cur }, set: { v in
            var next = bindings
            if let i = next.firstIndex(where: { $0.notificationId == id }) { next[i].level = v }
            Task { await save(next) }
        })
    }

    private func load() async {
        guard let api = state.serverManageAPI else { return }
        do {
            let id = serverId
            let c = Parallel { try await api.channels() }
            let i = Parallel { try await api.serverManageInfo(id: id) }
            defer { c.cancel(); i.cancel() }
            let (ch, inf) = try await (c.value, i.value)
            channels = ch
            bindings = inf.bindings
            error = nil
        } catch { self.error = AppState.errorText(error) }
        loaded = true
    }

    private func save(_ next: [ChannelBinding]) async {
        guard let api = state.serverManageAPI else { return }
        let old = bindings
        bindings = next.sorted { $0.notificationId < $1.notificationId }
        do {
            try await api.saveServerChannels(id: serverId, bindings)
            error = nil
        } catch {
            bindings = old
            self.error = AppState.errorText(error)
        }
    }
}

// MARK: Sertifikalar

enum CertGroup: Int, CaseIterable {
    case warn, confirmed, other

    /// 30 gün içinde biten ya da bitmiş, onaylanmamış sertifika uyarıdır (panel server_cert_days varsayılanı 30 ile aynı ölçek).
    static func of(_ c: ServerCert, now: Int) -> CertGroup {
        if c.ignored == true { return .confirmed }
        return c.daysLeft(now: now) <= 30 ? .warn : .other
    }

    var title: String { L(["sm.certs.warn", "sm.certs.confirmed", "sm.certs.other"][rawValue]) }
}

struct ServerCertsView: View {
    @Environment(AppState.self) private var state
    let serverId: Int
    @State private var certs: [ServerCert] = []
    @State private var loaded = false
    @State private var busy: String?
    @State private var error: String?

    var body: some View {
        List {
            if let error {
                Section { Text(error).font(.subheadline).foregroundStyle(Theme.down) }
            }
            ForEach(CertGroup.allCases, id: \.self) { g in
                let list = certs.filter { CertGroup.of($0, now: state.now) == g }.sorted { $0.notAfter < $1.notAfter }
                if !list.isEmpty {
                    Section {
                        ForEach(list) { row($0, g) }
                    } header: { Text(g.title) } footer: {
                        if g == .warn { Text(L("sm.certs.footer")) }
                    }
                }
            }
        }
        .listStyle(.insetGrouped)
        .scrollContentBackground(.hidden)
        .background(Theme.background)
        .overlay {
            if !loaded { ProgressView() } else if certs.isEmpty && error == nil {
                Text(L("sm.certs.none")).foregroundStyle(.secondary).multilineTextAlignment(.center).padding()
            }
        }
        .navigationTitle(L("sm.certs"))
        .navigationBarTitleDisplayMode(.inline)
        .task { await load() }
        .refreshable { await load() }
    }

    private func row(_ c: ServerCert, _ g: CertGroup) -> some View {
        let d = c.daysLeft(now: state.now)
        let tone: Tone = g == .warn ? (d < 0 ? .down : .degraded) : g == .confirmed ? .idle : .ok
        return VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                StatusMark(tone: tone)
                VStack(alignment: .leading, spacing: 2) {
                    Text(c.displayName).font(.body.weight(.medium))
                    Text(d < 0 ? L("sm.cert.expired", -d) : L("sm.cert.left", d))
                        .font(.subheadline).foregroundStyle(tone == .ok || tone == .idle ? .secondary : tone.color)
                    Text([c.issuer, c.location].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · "))
                        .font(.footnote).foregroundStyle(.secondary).lineLimit(2)
                }
            }
            .accessibilityElement(children: .combine)
            if g != .other {
                HStack {
                    Spacer()
                    if busy == c.fingerprint { ProgressView() } else {
                        Button(g == .warn ? L("sm.cert.confirm") : L("sm.cert.reopen")) { Task { await set(c, ignored: g == .warn) } }
                            .buttonStyle(.bordered)
                            .tint(g == .warn ? Theme.ink : .secondary)
                            .controlSize(.small)
                    }
                }
            }
        }
        .padding(.vertical, 2)
    }

    private func load() async {
        guard let api = state.serverManageAPI else { return }
        do { certs = try await api.serverCerts(id: serverId); error = nil } catch { self.error = AppState.errorText(error) }
        loaded = true
    }

    private func set(_ c: ServerCert, ignored: Bool) async {
        guard let api = state.serverManageAPI else { return }
        busy = c.fingerprint
        defer { busy = nil }
        do {
            try await api.setCertIgnored(id: serverId, fingerprint: c.fingerprint, ignored: ignored)
            if let i = certs.firstIndex(where: { $0.fingerprint == c.fingerprint }) { certs[i].ignored = ignored }
            error = nil
        } catch { self.error = AppState.errorText(error) }
    }
}

// MARK: Denetimler (yönetici)

struct ServerChecksView: View {
    @Environment(AppState.self) private var state
    let serverId: Int
    @State private var checks: [ServerCheck] = []
    @State private var loaded = false
    @State private var error: String?

    var body: some View {
        List {
            if let error {
                Section { Text(error).font(.subheadline).foregroundStyle(Theme.down) }
            }
            Section {
                ForEach(checks) { c in
                    HStack(alignment: .top, spacing: 10) {
                        StatusMark(tone: c.tone).padding(.top, 5)
                        VStack(alignment: .leading, spacing: 2) {
                            Text(c.name).font(.body.weight(.medium))
                            Text(subtitle(c)).font(.subheadline).foregroundStyle(c.tone == .ok || c.tone == .idle ? .secondary : c.tone.color)
                                .lineLimit(2)
                        }
                        .accessibilityElement(children: .combine)
                        Spacer(minLength: 8)
                        Toggle(L("sm.check.enabled", c.name), isOn: enabledBinding(c)).labelsHidden()
                    }
                    .padding(.vertical, 2)
                }
            } footer: { Text(L("sm.checks.footer")) }
        }
        .listStyle(.insetGrouped)
        .scrollContentBackground(.hidden)
        .background(Theme.background)
        .overlay {
            if !loaded { ProgressView() } else if checks.isEmpty && error == nil {
                Text(L("sm.checks.none")).foregroundStyle(.secondary).multilineTextAlignment(.center).padding()
            }
        }
        .navigationTitle(L("sm.checks"))
        .navigationBarTitleDisplayMode(.inline)
        .task { await load() }
        .refreshable { await load() }
        .onChange(of: state.confirming == nil) { _, closed in if closed { Task { await load() } } }
    }

    private func subtitle(_ c: ServerCheck) -> String {
        if !c.enabled { return L("sm.check.off") }
        if let m = c.message, !m.isEmpty { return m }
        if let t = c.lastRun, t > 0 { return L("sm.check.ran", Fmt.relative(t, now: state.now)) }
        return L("sm.check.never")
    }

    /// Aç/kapat imzalı (ConfirmSheet, Face ID): anahtar onaylanana dek eski konumda kalır.
    private func enabledBinding(_ c: ServerCheck) -> Binding<Bool> {
        Binding(get: { c.enabled }, set: { on in
            let sid = serverId
            state.confirming = ConfirmRequest(
                title: L(on ? "sm.check.onTitle" : "sm.check.offTitle", c.name),
                detail: L(on ? "sm.check.onDetail" : "sm.check.offDetail"),
                verb: L(on ? "sm.check.verbOn" : "sm.check.verbOff"), destructive: !on) { signer in
                    guard let api = AppState.shared.serverManageAPI else { throw BekciError.transport("") }
                    try await api.setCheckEnabled(id: sid, name: c.name, enabled: on, signer: signer)
                }
        })
    }

    private func load() async {
        guard let api = state.serverManageAPI else { return }
        do { checks = try await api.serverChecks(id: serverId); error = nil } catch { self.error = AppState.errorText(error) }
        loaded = true
    }
}
