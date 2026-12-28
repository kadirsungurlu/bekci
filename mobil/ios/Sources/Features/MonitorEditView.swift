import Charts
import SwiftUI

/// İzleyici ekle/düzenle (MOBIL-TASARIM-2 7 "İzleyici düzenle"; taslak monitorEdit).
/// Veri: düzenlemede 5 paralel istek (izleyici, 24 saat seri, kanallar, noktalar, etiketler);
/// kanal/nokta/etiket listeleri 5 dk önbellekli. Kaydet: POST/PUT /api/monitors (kanallar gövdede),
/// değiştiyse PUT tags ve locations. Gelişmiş alanlar gönderilmez (panel korur).
struct MonitorEditView: View {
    @Environment(AppState.self) private var state
    @Environment(\.dismiss) private var dismiss
    /// nil: yeni izleyici.
    var monitorId: Int?
    var onSaved: (Int) -> Void = { _ in }
    /// Var olan izleyicide alt düğmeler (Kopyasını oluştur, Duraklat/Sürdür, Sil); 535.
    var footer: MonitorEditFooter? = nil

    @State private var draft = MonitorDraft()
    @State private var initial = MonitorDraft()
    @State private var data: MonitorEditData?
    @State private var channels: [ChannelOption]?
    @State private var probes: [ProbeOption] = []
    @State private var tagOptions: [TagOption] = []
    @State private var series: [SeriesPoint] = []
    @State private var loaded = false
    @State private var loadFailed = false
    @State private var saving = false
    @State private var error: FormFieldError?

    private var creating: Bool { monitorId == nil }

    var body: some View {
        @Bindable var s = state
        NavigationStack {
            Group {
                if loaded {
                    form
                } else if loadFailed {
                    VStack(spacing: 14) {
                        Image(systemName: "wifi.exclamationmark").font(.title2).foregroundStyle(.secondary)
                        Text(L("monitor.loadFailed")).foregroundStyle(.secondary).multilineTextAlignment(.center)
                        Button(L("load.retry")) { Task { await load() } }
                            .buttonStyle(ActionButtonStyle(prominent: false))
                    }
                    .padding(24)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                } else {
                    ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
                }
            }
            .background(TK.bg)
            .navigationTitle(creating ? L("form.titleAdd") : L("form.titleEdit"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar(.hidden, for: .navigationBar)
            .safeAreaInset(edge: .top, spacing: 0) {
                // Taslak .fnav: düz "Vazgeç", ortada başlık, sağda mürekkep "Kaydet" hapı.
                TKFormNav(title: creating ? L("form.titleAdd") : L("form.titleEdit"),
                          cancel: L("form.cancel"), primary: L("form.save"),
                          primaryEnabled: loaded && !saving,
                          onCancel: { dismiss() },
                          onPrimary: { Task { await save() } })
                    .overlay(alignment: .trailing) { if saving { ProgressView().padding(.trailing, 34) } }
                    .padding(.horizontal, 20)
                    .padding(.top, 8)
                    .background(TK.bg)
            }
            .interactiveDismissDisabled(draft != initial)
        }
        .task { await load() }
        .fullScreenCover(item: s.editingDemo ? $s.confirming : .constant(nil)) { r in ConfirmSheet(request: r) }
    }

    // MARK: Form

    private var form: some View {
        // Fable 17: sistem Form'u yerine taslak grupları (TKFormSection, 14 pt köşe); davranış aynı.
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                // Taslak .fnav ile çipler arası ~12 pt (önceki 8 + 4 fazlaydı).
                kindChips
                if error?.field == .general, let error {
                    Text(error.message).font(.footnote).foregroundStyle(Theme.down)
                        .fixedSize(horizontal: false, vertical: true)
                        .padding(.top, 8)
                }
                whatSection
                howOftenSection
                if draft.kind != .push, !probes.isEmpty, draft.location != nil || creating { whereSection }
                if let channels, !channels.isEmpty { notifySection(channels) }
                otherSection
                if let footer, !creating { footerSection(footer) }
            }
            .padding(.horizontal, 20)
            .padding(.bottom, 32)
            .tkReadable()
        }
        .background(TK.bg)
        .scrollDismissesKeyboard(.interactively)
    }

    private var kindChips: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                if !creating && !draft.kind.full {
                    chip(typeTitle(data?.type ?? ""), on: true, enabled: true) {}
                } else {
                    // Düzenlemede tür değişmez; yalnız HTTP(S) <-> anahtar kelime (aynı panel türü).
                    // Seçilemeyen türler soluk gösterilmez, hiç gösterilmez (FABLE 4).
                    ForEach((creating ? MonitorKind.addable : [.http, .keyword, .tcp, .ping, .dns])
                        .filter { creating || $0.panelType == draft.kind.panelType }) { k in
                        chip(k.title, on: draft.kind == k, enabled: true) {
                            draft.kind = k
                            error = nil
                        }
                    }
                }
            }
            .padding(.bottom, 4)
        }
        .accessibilityLabel(L("form.kind"))
    }

    private func chip(_ title: String, on: Bool, enabled: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            TKChip(text: title, on: on)
        }
        .buttonStyle(.plain)
        .disabled(!enabled)
        .opacity(enabled ? 1 : 0.38)
        .accessibilityAddTraits(on ? .isSelected : [])
    }

    private func typeTitle(_ t: String) -> String { MonitorTypeName.label(t) ?? t.uppercased() }

    // Ne izleniyor

    private var whatSection: some View {
        TKFormSection(header: L("form.what")) {
            field(L("form.name"), text: $draft.name, prompt: L("form.namePrompt"), err: .name)
            switch draft.kind {
            case .http, .keyword:
                field(L("form.url"), text: $draft.url, prompt: "https://", err: .target, url: true)
                menuRow(L("form.accepted"), draft.accepted) {
                    ForEach(acceptedOptions, id: \.self) { v in Button(v) { draft.accepted = v } }
                }
                if draft.kind == .keyword {
                    field(L("form.keyword"), text: $draft.keyword, prompt: L("form.keywordPrompt"), err: .keyword)
                    Toggle(L("form.keywordInvert"), isOn: $draft.keywordInvert).toggleStyle(TKToggleStyle())
                }
            case .tcp:
                field(L("form.host"), text: $draft.host, prompt: "ornek.com", err: .target, url: true)
                field(L("form.port"), text: $draft.port, prompt: "443", err: .port, number: true)
            case .ping:
                field(L("form.host"), text: $draft.host, prompt: "ornek.com", err: .target, url: true)
            case .dns:
                field(L("form.dnsName"), text: $draft.host, prompt: "ornek.com", err: .target, url: true)
                menuRow(L("form.recordType"), draft.recordType) {
                    ForEach(MonitorDraft.recordTypes, id: \.self) { v in Button(v) { draft.recordType = v } }
                }
                field(L("form.expected"), text: $draft.expected, prompt: L("form.optional"), err: nil)
                field(L("form.dnsServer"), text: $draft.dnsServer, prompt: "1.1.1.1", err: nil, url: true)
            case .push:
                Text(L("form.pushNote")).font(.footnote).foregroundStyle(.secondary)
            case .other:
                if let t = data?.target, !t.isEmpty {
                    HStack(alignment: .firstTextBaseline, spacing: 10) {
                        Text(L("form.target")).foregroundStyle(Theme.ink)
                        Spacer(minLength: 8)
                        Text(t).lineLimit(2).truncationMode(.middle).foregroundStyle(TK.ink2)
                            .multilineTextAlignment(.trailing)
                    }
                    .accessibilityElement(children: .combine)
                }
                Text(L(data?.type == "http_steps" ? "form.webOnlySteps" : data?.type == "incoming" ? "form.webOnlyIncoming" : "form.panelOnly"))
                    .font(.footnote).foregroundStyle(.secondary)
            }
        }
    }

    private var acceptedOptions: [String] {
        MonitorDraft.acceptedPresets.contains(draft.accepted) ? MonitorDraft.acceptedPresets : MonitorDraft.acceptedPresets + [draft.accepted]
    }

    private func field(_ label: String, text: Binding<String>, prompt: String, err: FormField?,
                       url: Bool = false, number: Bool = false) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 10) {
                Text(label).foregroundStyle(Theme.ink).lineLimit(1).layoutPriority(1)
                TextField(label, text: text, prompt: Text(prompt).foregroundStyle(TK.ink3))
                    .foregroundStyle(Theme.ink)
                    .multilineTextAlignment(.trailing)
                    .lineLimit(1)
                    .truncationMode(.tail)
                    .textInputAutocapitalization(url ? .never : .sentences)
                    .autocorrectionDisabled(url || number)
                    .keyboardType(number ? .numberPad : url ? .URL : .default)
                    .onChange(of: text.wrappedValue) { if error?.field == err { error = nil } }
            }
            if let err, error?.field == err, let error {
                Text(error.message).font(.footnote).foregroundStyle(Theme.down)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    /// .fr + .chev: değer ink2, sağda ok; dokununca seçenek menüsü.
    private func menuRow<C: View>(_ label: String, _ value: String, @ViewBuilder _ items: () -> C) -> some View {
        Menu { items() } label: {
            HStack(spacing: 10) {
                Text(label).foregroundStyle(Theme.ink)
                Spacer(minLength: 8)
                Text(value).foregroundStyle(TK.ink2).lineLimit(1)
                TKChevron()
            }
            .contentShape(Rectangle())
        }
        .accessibilityValue(value)
    }

    // Ne sıklıkla

    private var howOftenSection: some View {
        TKFormSection(header: L("form.often")) {
            stepper(L("form.interval"), value: $draft.interval, steps: MonitorDraft.intervalSteps, err: .interval)
            VStack(alignment: .leading, spacing: 8) {
                stepper(L("form.timeout"), value: $draft.timeout, steps: MonitorDraft.timeoutSteps, err: .timeout)
                if let preview = TimeoutPreview(points: series, timeout: draft.timeout) {
                    TimeoutChart(preview: preview)
                    Text(preview.advice).font(.system(size: 13)).foregroundStyle(TK.ink2)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
    }

    private func stepper(_ label: String, value: Binding<Int>, steps: [Int], err: FormField) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            // Taslak .stp: değer mürekkep, yanında −/+ parçalı adımlayıcı.
            HStack(spacing: 10) {
                Text(label).foregroundStyle(Theme.ink).lineLimit(1)
                Spacer(minLength: 8)
                Text(Fmt.seconds(value.wrappedValue)).monospacedDigit().foregroundStyle(Theme.ink)
                TKStepper(dec: {
                    value.wrappedValue = MonitorDraft.step(value.wrappedValue, in: steps, up: false)
                    if error?.field == err { error = nil }
                }, inc: {
                    value.wrappedValue = MonitorDraft.step(value.wrappedValue, in: steps, up: true)
                    if error?.field == err { error = nil }
                })
            }
            .accessibilityElement(children: .contain)
            .accessibilityValue(Fmt.seconds(value.wrappedValue))
            if error?.field == err, let error {
                Text(error.message).font(.footnote).foregroundStyle(Theme.down)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    // Nereden

    private var whereSection: some View {
        let loc = draft.location ?? LocationSetup(includeLocal: true, probeIds: [], downWhen: "all", notifyPartial: true)
        return TKFormSection(header: L("form.where")) {
            VStack(alignment: .leading, spacing: 10) {
                FlowLayout(spacing: 8) {
                    ForEach(probes) { p in
                        tk(p.name, on: loc.probeIds.contains(p.id)) {
                            var l = loc
                            if let i = l.probeIds.firstIndex(of: p.id) { l.probeIds.remove(at: i) } else { l.probeIds.append(p.id) }
                            if !l.includeLocal && l.probeIds.isEmpty { l.includeLocal = true }
                            draft.location = l
                        }
                    }
                    tk(L("form.localLocation"), on: loc.includeLocal) {
                        var l = loc
                        l.includeLocal.toggle()
                        if !l.includeLocal && l.probeIds.isEmpty { l.includeLocal = true }
                        draft.location = l
                    }
                }
                if loc.probeIds.count + (loc.includeLocal ? 1 : 0) > 1 {
                    Text(L("form.where.\(loc.downWhen == "all" || loc.downWhen == "majority" ? loc.downWhen : "any")"))
                        .font(.system(size: 13)).foregroundStyle(TK.ink2)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .padding(.vertical, 4)
        }
    }

    /// Taslak .tk: 32 pt kapsül, 14 pt; seçili mürekkep zemin.
    private func tk(_ title: String, on: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Text(title).font(.system(size: 14)).lineLimit(1)
                .foregroundStyle(on ? TK.btnOn : Theme.ink)
                .padding(.horizontal, 12)
                .frame(height: 32)
                .background(on ? TK.btnInk : TK.quiet, in: Capsule())
                .contentShape(Capsule())
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(on ? .isSelected : [])
    }

    // Kime haber verilir

    private func notifySection(_ list: [ChannelOption]) -> some View {
        TKFormSection(header: L("form.notify")) {
            ForEach(list) { c in
                Toggle(isOn: Binding(get: { draft.channels.contains(c.id) },
                                     set: { on in if on { draft.channels.insert(c.id) } else { draft.channels.remove(c.id) } })) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(c.name).lineLimit(2)
                        if c.active == false {
                            Text(L("form.channelOff")).font(.footnote).foregroundStyle(.secondary)
                        }
                    }
                }
                .toggleStyle(TKToggleStyle())
            }
            if error?.field == .channels, let error {
                Text(error.message).font(.footnote).foregroundStyle(Theme.down)
            }
        }
    }

    // Diğer

    private var otherSection: some View {
        TKFormSection(header: L("form.other"), footer: creating ? L("form.advancedLater") : nil) {
            if !tagOptions.isEmpty {
                NavigationLink {
                    TagPickList(options: tagOptions, selected: $draft.tags)
                } label: {
                    linkLabel(L("form.tags"), draft.tags.isEmpty ? L("form.none") : draft.tags.map(\.name).joined(separator: ", "))
                }
                .buttonStyle(.plain)
            }
            if let data, !creating {
                NavigationLink {
                    AdvancedSummary(data: data)
                } label: {
                    linkLabel(L("form.advanced"), AdvancedSummary.short(data))
                }
                .buttonStyle(.plain)
            }
        }
    }

    /// Form'daki NavigationLink satırı: ad, değer ink2, ok; satırın tamamı dokunulur.
    private func linkLabel(_ label: String, _ value: String) -> some View {
        HStack(spacing: 10) {
            Text(label).foregroundStyle(Theme.ink).lineLimit(1).layoutPriority(1)
            Spacer(minLength: 8)
            Text(value).foregroundStyle(TK.ink2).lineLimit(1)
            TKChevron()
        }
        .frame(minHeight: 30)
        .contentShape(Rectangle())
    }

    /// Taslak "İzleyici düzenle" alt düğmeleri. Kaydedilmemiş değişiklik varken eylem formu kapatmaz.
    private func footerSection(_ f: MonitorEditFooter) -> some View {
        TKFormSection(footer: draft != initial ? L("mact.unsaved") : nil) {
            Button { f.handle(.clone) } label: { footerLabel(L("mact.clone"), Theme.ink) }
            Button { f.handle(f.paused ? .resume : .pause) } label: {
                footerLabel(f.paused ? L("mact.resume") : L("mact.pause"), Theme.ink)
            }
            Button(role: .destructive) { f.handle(.delete) } label: {
                footerLabel(L("mact.delete"), Theme.down)
            }
        }
        .padding(.top, 22)
        .buttonStyle(.plain)
        .tint(Theme.ink)
        .disabled(draft != initial || saving)
        .opacity(draft != initial || saving ? 0.45 : 1)
    }

    private func footerLabel(_ text: String, _ color: Color) -> some View {
        Text(text).foregroundStyle(color)
            .frame(maxWidth: .infinity, minHeight: 30, alignment: .leading)
            .contentShape(Rectangle())
    }

    // MARK: Veri

    private func load() async {
        guard let api = state.api as? MonitorFormAPI else { loadFailed = true; return }
        loadFailed = false
        let owner = state.account?.address ?? ""
        let cached = FormOptionsCache.shared.get(owner: owner)
        let id = monitorId
        let panel = state.api
        let d = Parallel { try await Self.fetchEdit(api, id) }
        let s = Parallel { await Self.fetchSeries(panel, id) }
        let c = Parallel { await Self.opt(cached?.channels) { try await api.channelOptions() } }
        let p = Parallel { await Self.opt(cached?.probes) { try await api.probeOptions() } }
        let t = Parallel { await Self.opt(cached?.tags) { try await api.tagOptions() } }
        defer { s.cancel(); c.cancel(); p.cancel(); t.cancel() }
        do {
            let det = try await d.value
            let ss = try? await s.value, cc = try? await c.value, pp = try? await p.value, tt = try? await t.value
            FormOptionsCache.shared.put(.init(channels: cc, probes: pp, tags: tt), owner: owner)
            channels = cc
            probes = (pp ?? []).filter { $0.active != false }
            tagOptions = tt ?? []
            series = ss ?? []
            if let det {
                data = det
                draft = MonitorDraft(from: det)
            } else {
                var n = MonitorDraft()
                n.channels = Set((cc ?? []).filter { $0.isDefault == true }.map(\.id))
                draft = n
            }
            initial = draft
            loaded = true
        } catch {
            loadFailed = true
        }
    }

    private static func fetchEdit(_ api: MonitorFormAPI, _ id: Int?) async throws -> MonitorEditData? {
        guard let id else { return nil }
        return try await api.monitorEdit(id: id)
    }

    private static func fetchSeries(_ api: PanelAPI?, _ id: Int?) async -> [SeriesPoint]? {
        guard let id, let api else { return nil }
        return try? await api.series24h(monitorId: id)
    }

    /// Önbellekte varsa onu, yoksa uçtan geleni döndürür; hata (yetki, eski panel) nil.
    private static func opt<T>(_ cached: T?, _ fetch: () async throws -> T) async -> T? {
        if let cached { return cached }
        return try? await fetch()
    }

    private func save() async {
        if let e = draft.validate() {
            error = e
            return
        }
        guard let api = state.api as? MonitorFormAPI else { return }
        saving = true
        defer { saving = false }
        error = nil
        do {
            let body = MonitorSaveBody.make(draft: draft, creating: creating, channelsKnown: channels != nil)
            let id = try await api.saveMonitor(id: monitorId, body: body)
            if draft.tags != initial.tags || (creating && !draft.tags.isEmpty) {
                try await api.setMonitorTags(id: id, tags: draft.tags)
            }
            if let loc = draft.location, loc != initial.location {
                try await api.setMonitorLocations(id: id, setup: loc)
            }
            initial = draft
            UINotificationFeedbackGenerator().notificationOccurred(.success)
            onSaved(id)
            dismiss()
        } catch let BekciError.server(msg) {
            error = FormFieldError.fromServer(msg)
        } catch BekciError.forbidden(let code) {
            if code == "mobile_manage_off" { state.manageOffNotice = true }
            error = FormFieldError(field: .general, message: L(code == "mobile_manage_off" ? "monitor.manageOff" : "form.err.forbidden"))
        } catch {
            self.error = FormFieldError(field: .general, message: L("form.err.save"))
        }
    }
}

// MARK: Zaman aşımı önizlemesi

/// Son 24 saatin yanıt süresi + seçilen zaman aşımı. Seri yoksa (yeni izleyici, eski panel) gösterilmez.
struct TimeoutPreview {
    struct P: Identifiable { var id: Int; var date: Date; var sec: Double }
    var points: [P]
    var slowest: Double
    var timeout: Int

    init?(points raw: [SeriesPoint], timeout: Int) {
        let pts = raw.compactMap { p -> P? in
            guard let ms = p.p, ms > 0 else { return nil }
            return P(id: p.t, date: Date(timeIntervalSince1970: TimeInterval(p.t)), sec: Double(ms) / 1000)
        }
        guard pts.count >= 3, let mx = pts.map(\.sec).max() else { return nil }
        points = pts
        slowest = mx
        self.timeout = timeout
    }

    var suggested: Int {
        let need = max(1, Int((slowest * 3).rounded(.up)))
        return MonitorDraft.timeoutSteps.first { $0 >= need } ?? 300
    }

    var advice: String {
        let base = L("form.timeout.caption")
        let t = Double(timeout)
        if t < slowest * 1.5 { return base + " " + L("form.timeout.tight", suggested) }
        let ratio = Int((t / slowest).rounded(.down))
        if ratio >= 5 && suggested < timeout { return base + " " + L("form.timeout.loose", ratio, suggested) }
        return base + " " + L("form.timeout.ok")
    }
}

struct TimeoutChart: View {
    var preview: TimeoutPreview

    var body: some View {
        // Taslak: doğrusal eksen 0 .. zaman aşımı x 1,06; zaman aşımı çizgisi üstte, yanıtlar tabanda.
        // Aradaki boşluk "zaman aşımı en yavaş yanıtın kaç katı" sorusunu görsel olarak yanıtlar.
        let top = max(Double(preview.timeout), preview.slowest) * 1.06
        Chart {
            ForEach(preview.points) { p in
                LineMark(x: .value("t", p.date), y: .value("s", min(p.sec, top)))
                    .foregroundStyle(Theme.line)
                    .lineStyle(StrokeStyle(lineWidth: 1.2, lineCap: .round, lineJoin: .round))
                    .interpolationMethod(.monotone)
            }
            RuleMark(y: .value("slowest", preview.slowest))
                .foregroundStyle(TK.ink2.opacity(0.6))
                .lineStyle(StrokeStyle(lineWidth: 0.8, dash: [3, 3]))
                .annotation(position: .top, alignment: .leading, spacing: 2) {
                    Text(L("form.timeout.slowest", Fmt.secondsFrac(preview.slowest)))
                        .font(.system(size: 11)).foregroundStyle(TK.ink2)
                }
            RuleMark(y: .value("timeout", Double(preview.timeout)))
                .foregroundStyle(Theme.degraded)
                .lineStyle(StrokeStyle(lineWidth: 1, dash: [5, 3]))
                .annotation(position: .top, alignment: .trailing, spacing: 2) {
                    Text(L("form.timeout.mark", preview.timeout))
                        .font(.system(size: 11)).foregroundStyle(Theme.degraded)
                }
        }
        .chartYScale(domain: 0...top)
        .chartXAxis(.hidden)
        .chartYAxis(.hidden)
        .chartPlotStyle { $0.padding(.top, 14) }
        .frame(height: 78)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(L("form.timeout.a11yLabel"))
        .accessibilityValue(L("form.timeout.a11y", Fmt.secondsFrac(preview.slowest), preview.timeout))
    }
}

// MARK: Etiket seçimi

struct TagPickList: View {
    var options: [TagOption]
    @Binding var selected: [MonitorTagRef]

    var body: some View {
        List(options) { t in
            let on = selected.contains { $0.id == t.id }
            Button {
                if on { selected.removeAll { $0.id == t.id } } else { selected.append(MonitorTagRef(id: t.id, name: t.name, value: nil)) }
            } label: {
                HStack {
                    Circle().fill(Color(hexString: t.color) ?? Theme.maintenance).frame(width: 10, height: 10)
                    Text(t.name).foregroundStyle(Theme.ink)
                    Spacer()
                    if on { Image(systemName: "checkmark").foregroundStyle(Theme.ink).fontWeight(.semibold) }
                }
                .frame(minHeight: 44)
                .contentShape(Rectangle())
            }
            .accessibilityAddTraits(on ? .isSelected : [])
        }
        .navigationTitle(L("form.tags"))
        .navigationBarTitleDisplayMode(.inline)
    }
}

// MARK: Gelişmiş (yalnız okunur)

struct AdvancedSummary: View {
    var data: MonitorEditData

    static func short(_ d: MonitorEditData) -> String {
        var parts: [String] = []
        let c = d.config
        if d.type == "http" {
            if let h = c["headers"] as? String, !h.isEmpty { parts.append(L("adv.headers")) }
            if let b = c["body"] as? String, !b.isEmpty { parts.append(L("adv.body")) }
            if c["ignore_tls"] as? Bool == true { parts.append("TLS") }
        }
        if d.maxRetries > 0 { parts.append(L("adv.retries")) }
        if d.slowMs > 0 { parts.append(L("adv.slow")) }
        return parts.isEmpty ? L("form.none") : parts.joined(separator: ", ")
    }

    private var rows: [(String, String)] {
        var r: [(String, String)] = [
            (L("adv.retryInterval"), Fmt.seconds(data.retryInterval)),
            (L("adv.maxRetries"), String(data.maxRetries)),
            (L("adv.resend"), data.resendEvery > 0 ? String(data.resendEvery) : L("form.none")),
            (L("adv.upsideDown"), data.upsideDown ? L("adv.on") : L("adv.off")),
            (L("adv.slow"), data.slowMs > 0 ? "\(data.slowMs) ms" : L("form.none")),
        ]
        let c = data.config
        if data.type == "http" {
            r.append((L("adv.method"), (c["method"] as? String).flatMap { $0.isEmpty ? nil : $0 } ?? "GET"))
            r.append((L("adv.headers"), ((c["headers"] as? String) ?? "").isEmpty ? L("form.none") : L("adv.set")))
            r.append((L("adv.body"), ((c["body"] as? String) ?? "").isEmpty ? L("form.none") : L("adv.set")))
            r.append((L("adv.tls"), c["ignore_tls"] as? Bool == true ? L("adv.ignored") : L("adv.verified")))
        } else if !MonitorKind.of(type: data.type, config: c).full {
            for k in c.keys.sorted() { r.append((k, L("adv.set"))) }
        }
        return r
    }

    var body: some View {
        List {
            Section {
                ForEach(rows, id: \.0) { k, v in
                    LabeledContent(k) { Text(v).lineLimit(1) }
                }
            } footer: {
                Text(L("form.advancedNote"))
            }
        }
        .navigationTitle(L("form.advanced"))
        .navigationBarTitleDisplayMode(.inline)
    }
}

// MARK: Akış yerleşimi (çipler satır sonunda kırılır)

struct FlowLayout: Layout {
    var spacing: CGFloat = 8

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let width = proposal.width ?? .infinity
        var x: CGFloat = 0, y: CGFloat = 0, row: CGFloat = 0, maxX: CGFloat = 0
        for v in subviews {
            let s = v.sizeThatFits(.unspecified)
            if x > 0 && x + s.width > width { x = 0; y += row + spacing; row = 0 }
            x += s.width + spacing
            row = max(row, s.height)
            maxX = max(maxX, x - spacing)
        }
        return CGSize(width: min(maxX, width), height: y + row)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        var x = bounds.minX, y = bounds.minY, row: CGFloat = 0
        for v in subviews {
            let s = v.sizeThatFits(.unspecified)
            if x > bounds.minX && x + s.width > bounds.maxX { x = bounds.minX; y += row + spacing; row = 0 }
            v.place(at: CGPoint(x: x, y: y), proposal: ProposedViewSize(s))
            x += s.width + spacing
            row = max(row, s.height)
        }
    }
}

extension Color {
    /// "#2563eb" -> Color; geçersizse nil.
    init?(hexString: String?) {
        guard var s = hexString?.trimmingCharacters(in: .whitespaces), !s.isEmpty else { return nil }
        if s.hasPrefix("#") { s.removeFirst() }
        guard s.count == 6, let v = UInt32(s, radix: 16) else { return nil }
        self.init(uiColor: UIColor(hex: v))
    }
}
