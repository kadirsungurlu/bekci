import SwiftUI

/// Bakım planla / düzenle (taslak "Bakım planla"). Hedefler, başlangıç, süre, 24 saatlik çakışma şeridi,
/// tekrar (yok / haftalık), durum sayfası duyurusu. Saatler panelin saat dilimindedir.
/// Taslaktan ayrılış: üstte Başlık alanı var (panel başlıksız bakımı kabul etmez).
struct MaintenanceFormView: View {
    @Environment(AppState.self) private var state
    @Environment(\.dismiss) private var dismiss
    var existing: Maintenance?
    var others: [Maintenance]
    var onSaved: () async -> Void

    @State private var title = ""
    @State private var monitorIds: [Int] = []
    @State private var serverIds: [Int] = []
    @State private var allMonitors = false
    @State private var allServers = false
    @State private var start = Date()
    @State private var preset = 60
    @State private var customMinutes = 90
    @State private var weekly = false
    @State private var weekdays: Set<Int> = []
    @State private var announce = false
    @State private var pages: [StatusPageItem] = []
    @State private var pageId: Int?
    @State private var announceText = ""
    @State private var busy = false
    @State private var error: String?
    @State private var loaded = false
    @State private var showStart = false

    private static let presets = [30, 60, 120]
    private static let custom = -1
    /// Taslak: "30 dk · 1 saat · 2 saat".
    private static func presetLabel(_ m: Int) -> String { m % 60 == 0 ? L("maint.hoursFull", m / 60) : Fmt.duration(m * 60) }

    private var mapi: MaintenanceAPI? { state.api as? MaintenanceAPI }
    private var tz: TimeZone { existing?.tz ?? MaintTime.zone(nil) }
    /// Düzenlenen bakımın zamanlaması uygulamada düzenlenebilir mi (tek seferlik ya da haftalık).
    private var scheduleEditable: Bool { existing?.scheduleEditable ?? true }
    private var minutes: Int { preset == Self.custom ? customMinutes : preset }
    private var startUnix: Int { Int(start.timeIntervalSince1970) / 60 * 60 }
    private var hasTargets: Bool { allMonitors || allServers || !monitorIds.isEmpty || !serverIds.isEmpty }

    var body: some View {
        NavigationStack {
            // Fable 17: sistem Form'u (iOS 26'da 28 pt grup köşesi) yerine taslak grupları
            // (TKFormSection, 14 pt köşe, 46 pt satır). Kaydırarak kaldırma List'e bağlıydı;
            // yerine hedef satırında görünür kaldır düğmesi + erişilebilirlik eylemi.
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    // Taslakta yeni bakımda ad alanı yok (boşsa "Bakım" yazılır); düzenlemede ad değiştirilebilir kalır.
                    if existing != nil {
                        TKFormSection {
                            TextField(L("maint.titlePlaceholder"), text: $title)
                                .font(.body)
                                .accessibilityLabel(L("maint.titleField"))
                        }
                    }
                    targetsSection
                    if scheduleEditable { whenSection } else { fixedScheduleSection }
                    if existing == nil, !weekly, !pages.isEmpty { announceSection }
                    if let error {
                        Text(error).font(.subheadline).foregroundStyle(Theme.down)
                            .fixedSize(horizontal: false, vertical: true)
                            .padding(.top, 16)
                    }
                    Text(L("maint.footnote")).font(.system(size: 13)).foregroundStyle(TK.ink2)
                        .fixedSize(horizontal: false, vertical: true)
                        .padding(.top, 18).padding(.horizontal, 16)
                }
                .padding(.horizontal, 20)
                .padding(.bottom, 32)
                .tkReadable()
            }
            .background(TK.bg)
            .scrollDismissesKeyboard(.interactively)
            .navigationTitle(existing == nil ? L("maint.plan.title") : L("maint.edit.title"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar(.hidden, for: .navigationBar)
            .safeAreaInset(edge: .top, spacing: 0) {
                // Taslak .fnav: düz "Vazgeç", ortada başlık, sağda mürekkep "Planla" hapı.
                TKFormNav(title: existing == nil ? L("maint.plan.title") : L("maint.edit.title"),
                          cancel: L("maint.cancel"), primary: existing == nil ? L("maint.plan") : L("maint.save"),
                          primaryEnabled: !busy && hasTargets && !(weekly && weekdays.isEmpty),
                          onCancel: { dismiss() }, onPrimary: { save() })
                    .overlay(alignment: .trailing) { if busy { ProgressView().padding(.trailing, 34) } }
                    .padding(.horizontal, 20)
                    .padding(.top, 8)
                    .background(TK.bg)
            }
            .disabled(busy)
            .task { await setup() }
        }
    }

    // MARK: Bölümler

    private var targetsSection: some View {
        let cat = MaintTarget.catalog(state)
        let empty = !allMonitors && !allServers && serverIds.isEmpty && monitorIds.isEmpty
        return TKFormSection(header: L("maint.targets"), footer: empty ? L("maint.targetsEmpty") : nil) {
            if allMonitors { removable(Text(L("maint.allMonitors"))) { allMonitors = false } }
            if allServers { removable(Text(L("maint.allServers"))) { allServers = false } }
            ForEach(serverIds, id: \.self) { id in
                removable(MaintTargetRow(t: cat.servers.first { $0.id == id }
                    ?? MaintTarget(kind: .server, id: id, name: L("maint.serverN", id), type: L("maint.kind.server"), tone: .idle))) {
                    serverIds.removeAll { $0 == id }
                }
            }
            ForEach(monitorIds, id: \.self) { id in
                removable(MaintTargetRow(t: cat.monitors.first { $0.id == id }
                    ?? MaintTarget(kind: .monitor, id: id, name: L("maint.monitorN", id), type: "", tone: .idle))) {
                    monitorIds.removeAll { $0 == id }
                }
            }
            NavigationLink {
                MaintTargetPicker(monitorIds: $monitorIds, serverIds: $serverIds, allMonitors: $allMonitors, allServers: $allServers)
            } label: {
                linkRow { Text(L("maint.add")).foregroundStyle(Theme.ink).padding(.leading, 24) }
            }
            .buttonStyle(.plain)
        }
    }

    /// Hedef satırı + sağda kaldır düğmesi (44 pt dokunma alanı).
    private func removable<V: View>(_ v: V, remove: @escaping () -> Void) -> some View {
        HStack(spacing: 8) {
            v.frame(maxWidth: .infinity, alignment: .leading)
            Button(action: { withAnimation { remove() } }) {
                Image(systemName: "xmark.circle.fill")
                    .font(.system(size: 18))
                    .foregroundStyle(TK.ink2.opacity(0.7))
                    .frame(width: 44, height: 44)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            // Dokunma alanı 44 pt kalır ama satırı şişirmez: form ritmi diğer satırlarla aynı (590 Fable 4).
            .padding(.vertical, -10)
            .padding(.trailing, -12)
            .accessibilityLabel(L("maint.remove"))
        }
        .accessibilityElement(children: .combine)
        .accessibilityAction(named: L("maint.remove"), remove)
    }

    /// NavigationLink satırı: ScrollView'da sistem oku yok, taslak oku elle.
    private func linkRow<V: View>(@ViewBuilder _ v: () -> V) -> some View {
        // İçerik kendi HStack'inde sola yaslı: içindeki Spacer değeri oka yaslar (iki Spacer boşluğu bölüyordu).
        HStack(spacing: 10) {
            HStack(spacing: 10) { v() }.frame(maxWidth: .infinity, alignment: .leading)
            TKChevron()
        }
        .contentShape(Rectangle())
    }

    private var whenSection: some View {
        TKFormSection(header: L("maint.when")) {
            // Taslak: "Başlangıç  Bu gece 23:00" düz satır; dokununca takvim açılır.
            Button { withAnimation { showStart.toggle() } } label: {
                HStack {
                    Text(L("maint.startAt")).foregroundStyle(Theme.ink)
                    Spacer(minLength: 8)
                    Text(MaintTime.dayTime(startUnix, tz: tz, now: state.now)).foregroundStyle(Theme.ink).monospacedDigit()
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            if showStart {
                DatePicker(L("maint.startAt"), selection: $start, displayedComponents: [.date, .hourAndMinute])
                    .datePickerStyle(.graphical)
                    .environment(\.timeZone, tz)
                    .tint(Theme.ink)
            }
            VStack(alignment: .leading, spacing: 10) {
                TKSegmented(items: Self.presets.map { ($0, Self.presetLabel($0)) } + [(Self.custom, L("maint.custom"))],
                            selection: $preset)
                    .accessibilityLabel(L("maint.duration"))
                if preset == Self.custom {
                    Stepper(value: $customMinutes, in: 15...(weekly ? 1425 : 14 * 1440), step: 15) {
                        Text(L("maint.durationValue", Fmt.duration(customMinutes * 60))).font(.body)
                    }
                }
                conflictStrip
            }
            .padding(.vertical, 4)
            NavigationLink {
                MaintRepeatPicker(weekly: $weekly, weekdays: $weekdays)
            } label: {
                linkRow {
                    Text(L("maint.repeat")).foregroundStyle(Theme.ink)
                    Spacer(minLength: 8)
                    Text(repeatValue).foregroundStyle(TK.ink2).lineLimit(1)
                }
            }
            .buttonStyle(.plain)
            if tz.identifier != TimeZone.current.identifier {
                Text(L("maint.tzNote", tz.identifier)).font(.system(size: 13)).foregroundStyle(TK.ink2)
            }
        }
    }

    private var fixedScheduleSection: some View {
        TKFormSection(header: L("maint.when"), footer: L("maint.fixedNote")) {
            if let m = existing {
                LabeledContent(L("maint.schedule"), value: MaintText.schedule(m, now: state.now))
                LabeledContent(L("maint.repeat"), value: MaintText.strategyName(m))
            }
        }
    }

    private var announceSection: some View {
        TKFormSection(header: L("maint.announce")) {
            Toggle(L("maint.announceShow"), isOn: $announce).toggleStyle(TKToggleStyle())
            if announce {
                Menu {
                    ForEach(pages) { p in Button(p.title) { pageId = p.id } }
                } label: {
                    HStack(spacing: 10) {
                        Text(L("maint.announcePage")).foregroundStyle(Theme.ink)
                        Spacer(minLength: 8)
                        Text(pages.first { $0.id == pageId }?.title ?? "").foregroundStyle(TK.ink2).lineLimit(1)
                        TKChevron()
                    }
                    .contentShape(Rectangle())
                }
                TextField(L("maint.announcePlaceholder"), text: $announceText, axis: .vertical)
                    .font(.system(size: 15))
                    .lineLimit(2...6)
                    .accessibilityLabel(L("maint.announceText"))
            }
        }
    }

    // MARK: Şerit ve çakışma

    private var otherBlocks: [(title: String, start: Int, end: Int)] {
        others.compactMap { o in
            guard o.id != existing?.id, o.active, !o.isEnded, let s = o.nextStart, let e = o.nextEnd, s > 0, e > s else { return nil }
            return (o.title, s, e)
        }
    }

    private var conflict: String? {
        let s = startUnix, e = startUnix + minutes * 60
        return otherBlocks.first { $0.start < e && s < $0.end }?.title
    }

    private var conflictStrip: some View {
        let now = state.now
        let blocks = [TimeStrip.Block(start: startUnix, end: startUnix + minutes * 60, ongoing: true)]
            + otherBlocks.map { TimeStrip.Block(start: $0.start, end: $0.end, ongoing: false) }
        let base = conflict.map { L("maint.conflict", $0) } ?? L("maint.noConflict")
        // Renk adı yok (koyu temada ters düşer): "Dolu blok bu bakım. Soluk bloklar zaten planlı olanlar: 03:00 Coolify yedeği, ... Çakışma yok."
        let planned = otherBlocks.filter { $0.start > now && $0.start < now + 86400 }.sorted { $0.start < $1.start }
            .map { MaintTime.time($0.start, tz: tz) + " " + $0.title }
        let text = planned.isEmpty ? base : L("maint.stripNote", planned.joined(separator: ", ")) + " " + base + "."
        return VStack(alignment: .leading, spacing: 6) {
            TKStrip(blocks: blocks, now: now, height: 16, mainColor: Theme.maintenance,
                    labels: stripLabels(blocks, now: now),
                    accessibilityText: L("maint.stripA11y", MaintTime.dayTime(startUnix, tz: tz, now: now),
                                         MaintTime.dayTime(startUnix + minutes * 60, tz: tz, now: now)) + ". " + text)
            Text(text).font(.system(size: 13)).foregroundStyle(conflict == nil ? TK.ink2 : Theme.degraded)
                .fixedSize(horizontal: false, vertical: true)
                .accessibilityHidden(true)
        }
    }

    /// Şerit etiketleri: "şimdi", blok başlangıç saatleri (çakışmayanlar), sağ uçta 24 saat sonrasının saati.
    private func stripLabels(_ blocks: [TimeStrip.Block], now: Int) -> [TKStrip.Mark] {
        var out = [TKStrip.Mark(text: L("maint.strip.now"), hours: 0, anchor: .topLeading)]
        var last = 0.0
        for st in blocks.map(\.start).sorted() {
            let h = Double(st - now) / 3600
            guard h >= 2.5, h <= 20.5, h - last >= 3 else { continue }
            out.append(.init(text: MaintTime.time(st, tz: tz), hours: h, anchor: .top))
            last = h
        }
        out.append(.init(text: MaintTime.time(now + 86400, tz: tz), hours: 24, anchor: .topTrailing))
        return out
    }

    private var repeatValue: String {
        guard weekly else { return L("maint.repeat.none") }
        let d = MaintTime.weekOrder.filter { weekdays.contains($0) }.map(MaintTime.weekdayName)
        return d.isEmpty ? L("maint.repeat.weekly") : d.joined(separator: ", ")
    }

    // MARK: Yükleme ve kaydetme

    private func weekday(_ unix: Int) -> Int {
        var cal = Calendar(identifier: .gregorian); cal.timeZone = tz
        return (cal.component(.weekday, from: Date(timeIntervalSince1970: TimeInterval(unix))) + 6) % 7
    }

    private func setDuration(_ m: Int) {
        if Self.presets.contains(m) { preset = m } else { preset = Self.custom; customMinutes = max(15, m) }
    }

    private func setup() async {
        guard !loaded else { return }
        loaded = true
        if let m = existing {
            title = m.title
            monitorIds = m.monitorIds ?? []; serverIds = m.serverIds ?? []
            allMonitors = m.allMonitors ?? false; allServers = m.allServers ?? false
            if m.strategy == Maintenance.Strategy.once, let s = MaintTime.parseLocal(m.start, tz: tz), let e = MaintTime.parseLocal(m.end, tz: tz) {
                start = Date(timeIntervalSince1970: TimeInterval(s)); setDuration((e - s) / 60)
            } else if m.strategy == Maintenance.Strategy.weekly {
                weekly = true
                weekdays = Set(m.weekdays ?? [])
                let sm = MaintTime.minutes(m.startTime), em = MaintTime.minutes(m.endTime)
                let day = MaintTime.parseDay(m.dateFrom, tz: tz) ?? (m.nextStart.map { $0 - (($0 + tz.secondsFromGMT()) % 86400) } ?? state.now)
                start = Date(timeIntervalSince1970: TimeInterval(day + sm * 60))
                setDuration(em > sm ? em - sm : em + 1440 - sm)
            }
        } else {
            // Sonraki tam saat.
            let n = state.now
            start = Date(timeIntervalSince1970: TimeInterval((n / 3600 + 1) * 3600))
            weekdays = [weekday((n / 3600 + 1) * 3600)]
        }
        if existing == nil, state.canManage, state.features?.mobileManage == true, let mapi {
            pages = (try? await mapi.statusPages()) ?? []
            pageId = pages.first?.id
        }
        if state.servers.isEmpty, let s = try? await state.api?.servers() { state.servers = s }
        if state.monitors.isEmpty, state.home?.monitors?.isEmpty != false, let ms = try? await state.api?.monitors() { state.monitors = ms }
        if existing == nil, state.api is DemoAPI { demoPrefill() }
    }

    /// Örnek panel: taslaktaki doldurulmuş form (CP Server + iki izleyici, bu gece 23:00, duyuru açık).
    private func demoPrefill() {
        var cal = Calendar(identifier: .gregorian); cal.timeZone = tz
        let day = Date(timeIntervalSince1970: TimeInterval(state.now))
        if let d = cal.date(bySettingHour: 23, minute: 0, second: 0, of: day) { start = d; weekdays = [weekday(Int(d.timeIntervalSince1970))] }
        let cat = MaintTarget.catalog(state)
        serverIds = cat.servers.filter { $0.name == "CP Server" }.map(\.id)
        monitorIds = ["ntfy.kadir.app", "IMAP SYNC"].compactMap { n in cat.monitors.first { $0.name == n }?.id }
        announce = true
        announceText = L("maint.demoNote")
    }

    private func save() {
        guard let mapi else { return }
        error = nil
        let name = title.trimmingCharacters(in: .whitespacesAndNewlines)
        var input = existing.map(MaintenanceInput.init(from:))
            ?? MaintenanceInput(title: "", strategy: Maintenance.Strategy.once, timezone: tz.identifier)
        input.title = name.isEmpty ? L("maint.title") : name
        input.monitorIds = allMonitors ? [] : monitorIds
        input.serverIds = allServers ? [] : serverIds
        input.allMonitors = allMonitors
        input.allServers = allServers
        let s = startUnix, e = startUnix + minutes * 60
        if scheduleEditable {
            if weekly {
                input.strategy = Maintenance.Strategy.weekly
                input.weekdays = weekdays.sorted()
                input.startTime = MaintTime.hmString(s, tz: tz)
                input.endTime = MaintTime.hmString(e, tz: tz)
                input.dateFrom = MaintTime.dayString(s, tz: tz)
                input.start = ""; input.end = ""
            } else {
                input.strategy = Maintenance.Strategy.once
                input.start = MaintTime.localString(s, tz: tz)
                input.end = MaintTime.localString(e, tz: tz)
                input.weekdays = []; input.startTime = ""; input.endTime = ""; input.dateFrom = ""; input.dateTo = ""
            }
        }
        let note = announceText.trimmingCharacters(in: .whitespacesAndNewlines)
        let announcePage = existing == nil && !weekly && announce ? pageId : nil
        busy = true
        Task {
            do {
                if let m = existing {
                    _ = try await mapi.updateMaintenance(id: m.id, input)
                } else {
                    _ = try await mapi.createMaintenance(input)
                }
                if let p = announcePage {
                    do {
                        try await mapi.announce(pageId: p, title: input.title, body: note, startsAt: s, endsAt: e)
                    } catch {
                        busy = false
                        self.error = L("maint.announceFailed")
                        await onSaved()
                        return
                    }
                }
                await onSaved()
                await state.refresh()
                busy = false
                dismiss()
            } catch {
                busy = false
                self.error = AppState.errorText(error)
            }
        }
    }
}

/// Hedef seçici: izleyiciler (home monitors[]) ve sunucular (/api/servers); "tümü" seçenekleri.
struct MaintTargetPicker: View {
    @Environment(AppState.self) private var state
    @Binding var monitorIds: [Int]
    @Binding var serverIds: [Int]
    @Binding var allMonitors: Bool
    @Binding var allServers: Bool
    @State private var query = ""

    var body: some View {
        let cat = MaintTarget.catalog(state)
        let q = query.trimmingCharacters(in: .whitespaces)
        let match: (MaintTarget) -> Bool = { q.isEmpty || $0.name.localizedCaseInsensitiveContains(q) }
        List {
            if q.isEmpty {
                Section {
                    Toggle(L("maint.allMonitors"), isOn: $allMonitors)
                    Toggle(L("maint.allServers"), isOn: $allServers)
                }
            }
            if !allServers, !cat.servers.filter(match).isEmpty {
                Section(L("maint.servers")) {
                    ForEach(cat.servers.filter(match)) { t in row(t, selected: serverIds.contains(t.id)) { toggle(&serverIds, t.id) } }
                }
            }
            if !allMonitors, !cat.monitors.filter(match).isEmpty {
                Section(L("maint.monitors")) {
                    ForEach(cat.monitors.filter(match)) { t in row(t, selected: monitorIds.contains(t.id)) { toggle(&monitorIds, t.id) } }
                }
            }
        }
        .searchable(text: $query)
        .navigationTitle(L("maint.add"))
        .navigationBarTitleDisplayMode(.inline)
    }

    private func toggle(_ list: inout [Int], _ id: Int) {
        if let i = list.firstIndex(of: id) { list.remove(at: i) } else { list.append(id) }
    }

    private func row(_ t: MaintTarget, selected: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack {
                MaintTargetRow(t: t)
                Image(systemName: "checkmark").font(.body.weight(.semibold)).opacity(selected ? 1 : 0)
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(selected ? .isSelected : [])
    }
}

/// Tekrar: Yok ya da haftalık günler (cron ve günlük yalnız gösterilir).
struct MaintRepeatPicker: View {
    @Binding var weekly: Bool
    @Binding var weekdays: Set<Int>

    var body: some View {
        List {
            Section {
                choice(L("maint.repeat.none"), on: !weekly) { weekly = false }
                choice(L("maint.repeat.weekly"), on: weekly) { weekly = true }
            }
            if weekly {
                Section(L("maint.days")) {
                    ForEach(MaintTime.weekOrder, id: \.self) { d in
                        choice(longName(d), on: weekdays.contains(d)) {
                            if weekdays.contains(d) { weekdays.remove(d) } else { weekdays.insert(d) }
                        }
                    }
                }
            }
        }
        .navigationTitle(L("maint.repeat"))
        .navigationBarTitleDisplayMode(.inline)
    }

    private func longName(_ go: Int) -> String {
        let f = DateFormatter()
        f.locale = Locale.current
        let n = f.standaloneWeekdaySymbols ?? []
        return go < n.count ? n[go] : "\(go)"
    }

    private func choice(_ text: String, on: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack {
                Text(text).foregroundStyle(Theme.ink)
                Spacer()
                Image(systemName: "checkmark").font(.body.weight(.semibold)).opacity(on ? 1 : 0)
            }
            .contentShape(Rectangle())
        }
        .accessibilityAddTraits(on ? .isSelected : [])
    }
}
