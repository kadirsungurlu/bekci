import SwiftUI

/// Olaylar (taslak "Olaylar"): kendi büyük başlık + artı dairesi (sistem çubuğu gizli), kart dışında 30 gün cümlesi,
/// kesinti çubukları kartı, açık olaylar üstte, kapananlar gün gruplarıyla; satırda süre cetveli; uzun basınca onayla/ertele.
struct IncidentsView: View {
    @Environment(AppState.self) private var state
    @State private var path: [Int] = []
    @State private var showNew = false

    /// Açık olaylar: önce kesinti (izleyici, kırmızı), sonra uyarı; aynı ağırlıkta en uzun süren önce (taslak S.incidents).
    private var open: [Incident] {
        state.incidents.filter(\.isOpen).sorted {
            let a = Self.tone($0) == .down ? 0 : 1, b = Self.tone($1) == .down ? 0 : 1
            return a != b ? a < b : $0.startedAt < $1.startedAt
        }
    }

    /// Kapananlar gün gruplarıyla: gece yarısından 06:00'ya kadar "Bu gece", sonra Bugün / Dün / "1 Aralık".
    private var closedGroups: [(title: String, items: [Incident])] {
        var order: [String] = []
        var map: [String: [Incident]] = [:]
        for i in state.incidents where !i.isOpen {
            let t = Self.groupTitle(i.startedAt, now: state.now)
            if map[t] == nil { order.append(t) }
            map[t, default: []].append(i)
        }
        return order.map { ($0, map[$0] ?? []) }
    }

    static func groupTitle(_ unix: Int, now: Int) -> String {
        let cal = Calendar.current
        let d = Date(timeIntervalSince1970: TimeInterval(unix)), n = Date(timeIntervalSince1970: TimeInterval(now))
        if cal.isDate(d, inSameDayAs: n) { return cal.component(.hour, from: d) < 6 ? L("day.lastNight") : L("day.today") }
        if let y = cal.date(byAdding: .day, value: -1, to: n), cal.isDate(d, inSameDayAs: y) { return L("day.yesterday") }
        let f = DateFormatter()
        f.locale = Locale.current
        f.setLocalizedDateFormatFromTemplate("dMMMM")
        return f.string(from: d)
    }

    var body: some View {
        NavigationStack(path: $path) {
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    TZLargeTitle(text: L("tab.incidents")) {
                        // Elle olay (536): panel bildirmiyorsa ya da yönetim yetkisi yoksa gizli.
                        if state.canManageIncidents {
                            Button { showNew = true } label: { TZPlusIcon() }
                                .buttonStyle(.plain)
                                .accessibilityLabel(L("incidents.new"))
                                .accessibilityIdentifier("incidents.new")
                        }
                    }
                    if state.incidents.isEmpty {
                        VStack(spacing: 10) {
                            TZMark(tone: .ok)
                            Text(L("incidents.empty")).font(.title3.weight(.semibold))
                            Text(L("incidents.emptyHint")).font(.subheadline).foregroundStyle(TZ.ink2)
                        }
                        .multilineTextAlignment(.center)
                        .frame(maxWidth: .infinity)
                        .padding(.top, 120)
                    } else {
                        summary
                        if !open.isEmpty {
                            TZGroupTitle(L("incidents.open"))
                            group(open)
                        }
                        ForEach(closedGroups, id: \.title) { g in
                            TZGroupTitle(g.title)
                            group(g.items)
                        }
                    }
                }
                .padding(.horizontal, 20).tkReadable().padding(.top, 4).padding(.bottom, 32)
            }
            .background(TZ.bg)
            .refreshable { await state.refresh() }
            .toolbar(.hidden, for: .navigationBar)
            .navigationDestination(for: Int.self) { id in IncidentDetailView(incidentId: id) }
        }
        .sheet(isPresented: $showNew) {
            IncidentFormSheet(onCreated: { id in path = [id] })
        }
        // Bildirime dokunulunca olay ayrıntısı (PushManager).
        .onChange(of: state.openIncidentId, initial: true) { _, id in
            guard let id else { return }
            path = [id]
            state.openIncidentId = nil
        }
    }

    // MARK: 30 gün

    private var summary: some View {
        let o = OutageStats(incidents: state.incidents, now: state.now)
        // Süre birimleri bölünmesin ("3 sa 2 dk").
        let total = Fmt.duration(Int(o.minutes.reduce(0, +) * 60)).replacingOccurrences(of: " ", with: "\u{00A0}")
        return VStack(alignment: .leading, spacing: 0) {
            Text(o.count == 0 ? L("incidents.sum30.none") : L("incidents.sum30", o.count, total))
                .font(.system(size: 22, weight: .semibold))
                .fixedSize(horizontal: false, vertical: true)
                .padding(.bottom, 14)
            TZOutageBars(minutes: o.minutes, days: o.days, accessibilityText: o.sentence)
                .padding(.horizontal, 16).padding(.vertical, 14)
                .background(TZ.surface, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
        }
    }

    // MARK: Satır

    private func group(_ items: [Incident]) -> some View {
        TZList {
            ForEach(Array(items.enumerated()), id: \.element.id) { i, inc in
                if i > 0 { TZRowSep() }
                row(inc)
            }
        }
    }

    private func row(_ inc: Incident) -> some View {
        let dur = inc.duration(now: state.now)
        let red = inc.isOpen && Self.tone(inc) == .down
        return NavigationLink(value: inc.id) {
            TZRow(tone: Self.tone(inc), name: inc.displayName, nameBold: inc.isOpen,
                  value: Fmt.duration(dur), valueBold: inc.isOpen) {
                HStack(spacing: 10) {
                    Text(caption(inc)).font(.system(size: 13)).foregroundStyle(TZ.ink2).lineLimit(1)
                        .frame(maxWidth: .infinity, alignment: .leading)
                    TZDurCap(minutes: Double(dur) / 60, open: red)
                }
                .padding(.top, 6)
            }
        }
        .buttonStyle(.plain)
        // Kaydırma eylemleri List'e özgüydü: uzun basınca onayla / ertele.
        .contextMenu {
            if state.canAct && inc.isOpen {
                if !inc.isAcked {
                    Button { Task { _ = await state.ack(inc.id) } } label: { Label(L("action.ack"), systemImage: "checkmark") }
                }
                Button { Task { _ = await state.snooze(inc.id, minutes: 60) } } label: { Label(L("action.snooze"), systemImage: "moon") }
            }
        }
        .accessibilityElement(children: .combine)
        .accessibilityHint(inc.isOpen && state.canAct ? L("incidents.a11y.longPress") : "")
        .accessibilityAction(named: Text(L("action.ack"))) {
            if state.canAct && inc.isOpen && !inc.isAcked { Task { _ = await state.ack(inc.id) } }
        }
    }

    static func tone(_ inc: Incident) -> Tone {
        if inc.isManual { return IncidentText.impactTone(inc.severity) }
        return inc.kind == "monitor" ? .down : .degraded
    }

    private func caption(_ inc: Incident) -> String {
        var parts: [String] = []
        // Elle olayda panel başlığı cause'a da yazar: satırda etki ve son aşama gösterilir.
        if inc.isManual {
            parts.append(IncidentText.impact(inc.severity))
            if let st = inc.state, !st.isEmpty, inc.isOpen { parts.append(IncidentText.state(st)) }
        } else if let c = inc.cause, !c.isEmpty { parts.append(c) }
        if inc.isAcked { parts.append(L("inc.ackedByShort", inc.ackedBy ?? "-")) }
        else if inc.isOpen && inc.isSnoozed(now: state.now) { parts.append(L("inc.snoozed")) }
        return parts.joined(separator: ", ")
    }
}

/// Son 30 günün gün başına kesinti dakikası (istemcide started_at/resolved_at ile).
struct OutageStats {
    var days: [Date] = []
    var minutes: [Double] = []
    var count = 0

    init(incidents: [Incident], now: Int) {
        let cal = Calendar.current
        let today = cal.startOfDay(for: Date(timeIntervalSince1970: TimeInterval(now)))
        days = (0..<30).reversed().compactMap { cal.date(byAdding: .day, value: -$0, to: today) }
        minutes = Array(repeating: 0, count: 30)
        guard let first = days.first else { return }
        let from = Int(first.timeIntervalSince1970)
        for inc in incidents {
            let end = inc.isOpen ? now : inc.resolvedAt
            guard end > from else { continue }
            count += 1
            for (i, d) in days.enumerated() {
                let a = Int(d.timeIntervalSince1970)
                let b = Int((cal.date(byAdding: .day, value: 1, to: d) ?? d).timeIntervalSince1970)
                let ov = min(end, b) - max(inc.startedAt, a)
                if ov > 0 { minutes[i] += Double(ov) / 60 }
            }
        }
    }

    var sentence: String {
        let bad = minutes.filter { $0 > 0 }.count
        guard let mx = minutes.indices.max(by: { minutes[$0] < minutes[$1] }), minutes[mx] > 0 else {
            return L("incidents.a11y.none")
        }
        return L("incidents.a11y.bars", bad, Fmt.duration(Int(minutes[mx] * 60)),
                 days[mx].formatted(.dateTime.day().month(.wide)))
    }
}

struct IncidentDetailView: View {
    @Environment(AppState.self) private var state
    let incidentId: Int
    @State private var detail: IncidentDetail?
    @State private var window: IncidentWindow?
    @State private var failed = false
    @State private var busy = false
    @State private var actionFailed = false
    @State private var showEdit = false
    @State private var updateState: String?
    @State private var deleted = false
    @Environment(\.dismiss) private var dismiss
    @Environment(\.horizontalSizeClass) private var hsc

    /// iPad (regular): eylemler başlığın altında satır içi, sabit genişlikte; alta sabit çubuk yalnız compact (590 Fable 6).
    private var inlineActions: Bool { hsc == .regular }

    private var current: Incident? {
        state.incidents.first { $0.id == incidentId } ?? detail?.incident
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                TZNavBar { moreMenu }
                if let inc = current {
                    head(inc)
                    if inlineActions, let a = actionButtons {
                        a.frame(maxWidth: 400, alignment: .leading).padding(.top, 20)
                    }
                    if let w = window, w.samples.count > 1 {
                        TZIncidentChart(samples: w.samples, notifyAt: w.notifyAt, leftLabel: Fmt.time(w.samples[0].t),
                                        midLabel: Fmt.time(inc.startedAt),
                                        rightLabel: inc.isOpen ? L("chart.now") : Fmt.time(w.samples[w.samples.count - 1].t),
                                        accessibilityText: w.sentence)
                            .padding(.top, 40)
                        if let m = w.medianBefore {
                            Text(L("incident.before", "\(m) ms")).font(.system(size: 13)).foregroundStyle(TZ.ink2)
                                .fixedSize(horizontal: false, vertical: true)
                                .padding(.top, 24)
                        }
                    }
                    if let d = detail {
                        if inc.isManual { ManualIncidentInfo(incident: inc, affected: d.affected ?? []).padding(.top, TZ.secTop) }
                        if inc.isManual || !(d.updates ?? []).isEmpty { IncidentUpdatesList(updates: d.updates ?? []).padding(.top, TZ.secTop) }
                        if let locs = d.locations, !locs.isEmpty { locations(locs, inc: inc, events: d.events ?? []) }
                        let tl = timelineItems(inc, events: d.events ?? [])
                        if !tl.isEmpty {
                            TZSection(L("detail.timeline"))
                            TZTimeline(items: tl)
                        }
                        if let m = d.monitor, let t = m.target, !t.isEmpty {
                            TZSection(L("detail.target"))
                            TZList {
                                Text(t).font(.system(size: 15)).foregroundStyle(Theme.ink).textSelection(.enabled)
                                    .fixedSize(horizontal: false, vertical: true)
                                    .padding(.horizontal, 16).padding(.vertical, 12)
                            }
                        }
                    } else if failed {
                        Text(L("load.failed")).foregroundStyle(TZ.ink2).padding(.top, 24)
                    } else {
                        ProgressView().frame(maxWidth: .infinity).padding(.top, 24)
                    }
                    if actionFailed { Text(L("err.action")).font(.subheadline).foregroundStyle(TZ.down).padding(.top, 12) }
                    Color.clear.frame(height: inlineActions ? 24 : 70)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 20).tkReadable().padding(.top, 4)
        }
        .background(TZ.bg)
        .toolbar(.hidden, for: .navigationBar)
        .safeAreaInset(edge: .bottom) {
            if !inlineActions, let a = actionButtons {
                a.padding(.horizontal, 20).tkReadable().padding(.top, 10).padding(.bottom, 8)
                    .background(TZActionFade())
            }
        }
        .sheet(isPresented: $showEdit, onDismiss: { Task { await load() } }) {
            if let inc = current {
                IncidentFormSheet(editing: inc, editingAffected: (detail?.affected ?? []).map(\.id))
            }
        }
        .sheet(item: Binding(get: { updateState.map { UpdateTarget(state: $0) } }, set: { updateState = $0?.state })) { t in
            if let inc = current {
                IncidentUpdateSheet(incident: inc, initialState: t.state) { Task { await load() } }
            }
        }
        .onChange(of: deleted) { _, d in if d { dismiss() } }
        .task { await load() }
    }

    @ViewBuilder
    private var moreMenu: some View {
        if let inc = current, inc.isManual, state.canManageIncidents {
            Menu {
                Button { showEdit = true } label: { Label(L("mi.edit"), systemImage: "pencil") }
                Button(role: .destructive) {
                    state.confirmDeleteIncident(inc) { deleted = true }
                } label: { Label(L("mi.delete"), systemImage: "trash") }
            } label: { TZCircleSymbol(systemName: "ellipsis") }
            .accessibilityLabel(L("mi.more"))
        }
    }

    private struct UpdateTarget: Identifiable {
        var state: String
        var id: String { state }
    }

    private func head(_ inc: Incident) -> some View {
        let secs = inc.duration(now: state.now)
        let tone = inc.isOpen ? IncidentsView.tone(inc) : Tone.ok
        let color: Color = inc.isOpen ? (tone == .down ? TZ.down : TZ.warn) : TZ.ink2
        return VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 10) {
                TZMark(tone: tone)
                Text(inc.isOpen ? L("detail.openForLong", TZText.since(secs)) : L("detail.resolvedAfter", Fmt.duration(secs)))
                    .font(.system(size: 15, weight: .semibold)).foregroundStyle(color)
            }
            .padding(.top, 6).padding(.bottom, 2)
            Text(inc.displayName).font(.system(size: 28, weight: .semibold)).lineSpacing(-2)
                .fixedSize(horizontal: false, vertical: true)
                .padding(.vertical, 2)
            Text(startLine(inc)).font(.system(size: 15)).foregroundStyle(TZ.ink2)
                .fixedSize(horizontal: false, vertical: true)
            if inc.isAcked { Text(L("detail.ackedBy", inc.ackedBy ?? "-")).font(.system(size: 15)).foregroundStyle(TZ.ink2) }
            else if inc.isSnoozed(now: state.now) { Text(L("detail.snoozedUntil", Fmt.time(inc.snoozedUntil ?? 0))).font(.system(size: 15)).foregroundStyle(TZ.ink2) }
        }
        .accessibilityElement(children: .combine)
    }

    private func startLine(_ inc: Incident) -> String {
        let start = L("detail.startedAt", Fmt.time(inc.startedAt))
        guard !inc.isManual, let c = inc.cause, !c.isEmpty else { return start }
        return c + ", " + start
    }

    private func locations(_ locs: [IncidentLocation], inc: Incident, events: [IncidentEvent]) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            TZSection(L("detail.locations"))
            TZList {
                ForEach(Array(locs.enumerated()), id: \.element.id) { i, l in
                    if i > 0 { TZRowSep() }
                    TZRow(tone: l.status == "down" ? .down : .ok, name: l.name, value: locValue(l, inc: inc, events: events))
                        .accessibilityElement(children: .combine)
                }
            }
        }
    }

    /// "502, 14:17'den beri" (kesinti) / "200, 142 ms" (sağlıklı): iletideki HTTP kodu + süre ya da başlangıç.
    private func locValue(_ l: IncidentLocation, inc: Incident, events: [IncidentEvent]) -> String? {
        let msg = l.message ?? ""
        let code = msg.range(of: #"\b[1-5][0-9]{2}\b"#, options: .regularExpression).map { String(msg[$0]) }
        if l.status == "down" {
            let since = events.filter { $0.kind == "down" && $0.location == l.name }.map(\.time).min() ?? inc.startedAt
            return L("loc.since", code ?? (msg.isEmpty ? L("status.down") : msg), TZText.timeAblative(since))
        }
        let ms = msg.range(of: #"[0-9]+\s?ms"#, options: .regularExpression).map { String(msg[$0]) }
        let parts = [code, ms].compactMap { $0 }
        return parts.isEmpty ? (msg.isEmpty ? nil : msg) : parts.joined(separator: ", ")
    }

    /// En yeni üstte; kesinti başlangıcı kırmızı kare, düzelme yeşil; en altta önceki sorunsuz dönem (aynı izleyici).
    private func timelineItems(_ inc: Incident, events: [IncidentEvent]) -> [TZTimelineItem] {
        var out: [TZTimelineItem] = events.sorted { $0.time > $1.time }.map { e in
            TZTimelineItem(id: "e\(e.id)", time: Fmt.time(e.time),
                           dot: e.kind == "down" ? .down : (e.kind == "up" || e.kind == "resolved") ? .good : .plain,
                           title: L("event." + e.kind), detail: e.message)
        }
        if let mid = inc.monitorId,
           let prev = state.incidents.filter({ $0.monitorId == mid && $0.id != inc.id && $0.startedAt < inc.startedAt })
               .max(by: { $0.startedAt < $1.startedAt }) {
            let end = prev.resolvedAt > 0 ? prev.resolvedAt : prev.startedAt
            let days = max(1, (inc.startedAt - end) / 86400)
            let f = DateFormatter()
            f.locale = Locale.current
            f.setLocalizedDateFormatFromTemplate("dMMMM")
            out.append(TZTimelineItem(id: "prev", time: Fmt.time(inc.startedAt - 45 * 60), dot: .good,
                                      title: L("incident.calmFor", days),
                                      detail: L("incident.prevOn", f.string(from: Date(timeIntervalSince1970: TimeInterval(prev.startedAt))))))
        }
        return out
    }

    /// Olay eylemleri (elle olayda güncelle/kapat, izleyici olayında ertele/onayla); yoksa nil.
    private var actionButtons: AnyView? {
        if let inc = current, inc.isManual {
            // Elle olay: onay/erteleme yok; güncelleme yaz ve kapat (yönetim düzeyi).
            guard state.canManageIncidents else { return nil }
            return AnyView(HStack(spacing: 12) {
                Button(L("mi.update")) { updateState = inc.isOpen ? (inc.state ?? "investigating") : "investigating" }
                    .accessibilityIdentifier("mi.update")
                    .buttonStyle(ActionButtonStyle(prominent: !inc.isOpen))
                if inc.isOpen {
                    Button(L("mi.close")) { updateState = "resolved" }
                        .buttonStyle(ActionButtonStyle(prominent: true))
                }
            })
        } else if let inc = current, inc.isOpen, state.canAct {
            return AnyView(HStack(spacing: 12) {
                Button(L("action.snooze1h")) { run { await state.snooze(inc.id, minutes: 60) } }
                    .buttonStyle(ActionButtonStyle(prominent: false))
                Button(L("action.ack")) { run { await state.ack(inc.id) } }
                    .buttonStyle(ActionButtonStyle(prominent: true))
                    .disabled(inc.isAcked)
            }
            .disabled(busy))
        }
        return nil
    }

    private func run(_ op: @escaping () async -> Bool) {
        busy = true
        actionFailed = false
        Task {
            let ok = await op()
            busy = false
            if ok { await load() } else { actionFailed = true }
        }
    }

    private func load() async {
        if let d = await state.detail(incidentId) { detail = d; failed = false } else if detail == nil { failed = true }
        if window == nil, let inc = current ?? detail?.incident { window = await IncidentWindow.load(inc, events: detail?.events, state: state) }
    }
}

/// Olay penceresi: başlangıçtan 45 dk önce ile şimdi (kapanmışsa bitişten 45 dk sonra) arası yanıt süresi.
/// Olay süresince örnekler kesinti sayılır (bant); bildirim anı işaretlenir.
struct IncidentWindow {
    var samples: [TZIncidentChart.Sample] = []
    var notifyAt: Int?
    var medianBefore: Int?
    var sentence = ""

    @MainActor
    static func load(_ inc: Incident, events: [IncidentEvent]?, state: AppState) async -> IncidentWindow? {
        guard let mid = inc.monitorId, mid > 0, let api = state.api else { return nil }
        let now = state.now
        let from = inc.startedAt - 45 * 60
        let end = inc.isOpen ? now : inc.resolvedAt
        let to = inc.isOpen ? now : min(now, inc.resolvedAt + 45 * 60)
        var raw: [(t: Int, ms: Int?, down: Bool)] = []
        if now - from <= 24 * 3600 {
            guard let pts = try? await api.series24h(monitorId: mid) else { return nil }
            raw = pts.filter { $0.t >= from && $0.t <= to }.map {
                ($0.t, ($0.s == MonitorStatus.up && ($0.p ?? -1) >= 0) ? $0.p : nil, $0.s == MonitorStatus.down)
            }
        } else if now - from <= 7 * 86400 {
            // Eski olay: saatlik kovalar, pencere birkaç saat genişler.
            guard let h = try? await api.seriesHourly(monitorId: mid, range: "7d") else { return nil }
            raw = h.points.filter { $0.t >= from - 6 * 3600 && $0.t <= to + 6 * 3600 }.map {
                ($0.t, $0.ping >= 0 ? $0.ping : nil, $0.down > 0)
            }
        } else {
            return nil
        }
        var w = IncidentWindow()
        w.samples = raw.map { r in
            TZIncidentChart.Sample(t: r.t, ms: r.ms, down: r.down || (r.t >= inc.startedAt && r.t <= end))
        }
        w.notifyAt = events?.filter({ $0.kind == "notify" }).map(\.time).min()
        let before = raw.filter { $0.t < inc.startedAt }.compactMap(\.ms).sorted()
        if !before.isEmpty { w.medianBefore = before[before.count / 2] }
        let vals = raw.compactMap(\.ms)
        if let lo = vals.min(), let hi = vals.max() {
            w.sentence = L("incident.a11y.window", lo, hi)
        }
        return w
    }
}

/// Uzun süre ve Türkçe ek yardımcıları (olay ve sunucu ayrıntısı).
enum TZText {
    /// "18 dakikadır", "2 saat 5 dakikadır", "3 gündür" (EN: "18 minutes").
    static func since(_ seconds: Int) -> String {
        let m = max(1, seconds / 60)
        if m < 60 { return L("dur.since.minutes", m) }
        let h = m / 60
        if h < 24 { return m % 60 == 0 ? L("dur.since.hours", h) : L("dur.since.hoursMinutes", h, m % 60) }
        return L("dur.since.days", h / 24)
    }

    /// "47 gündür" yerine yalın uzun süre: "47 gün", "5 saat", "18 dakika".
    static func long(_ seconds: Int) -> String {
        let m = max(1, seconds / 60)
        if m < 60 { return L("dur.long.minutes", m) }
        let h = m / 60
        if h < 24 { return L("dur.long.hours", h) }
        return L("dur.long.days", h / 24)
    }

    /// "14:17'den" (Türkçede saat okunuşuna göre ünlü/ünsüz uyumu), diğer dillerde yalnız saat.
    static func timeAblative(_ unix: Int) -> String {
        let t = Fmt.time(unix)
        guard Locale.current.language.languageCode?.identifier == "tr" else { return t }
        let d = Date(timeIntervalSince1970: TimeInterval(unix))
        let cal = Calendar.current
        let h = cal.component(.hour, from: d), m = cal.component(.minute, from: d)
        let ones = ["dan", "den", "den", "ten", "ten", "ten", "dan", "den", "den", "dan"]
        let tens = ["dan", "dan", "den", "dan", "tan", "den"]
        let suffix: String
        if m % 10 != 0 { suffix = ones[m % 10] }
        else if m > 0 { suffix = tens[m / 10] }
        else if h % 10 != 0 { suffix = ones[h % 10] }
        else { suffix = h == 0 ? "dan" : tens[min(h / 10, 5)] }
        return t + "'" + suffix
    }
}

/// .actbar zemini: üstte saydam, %22'den sonra sayfa zemini.
struct TZActionFade: View {
    var body: some View {
        LinearGradient(stops: [.init(color: TZ.bg.opacity(0), location: 0), .init(color: TZ.bg, location: 0.22)],
                       startPoint: .top, endPoint: .bottom)
            .ignoresSafeArea(edges: .bottom)
    }
}
