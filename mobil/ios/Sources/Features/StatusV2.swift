import SwiftUI

/// Durum ekranı, ikinci tur (panel features.home_v2): kadran + izleyici satır çizgileri.
/// Sorunsuzken büyük kadran ve etiketleri, sorun anında küçük kadran ve kesinti kartları
/// (MOBIL-TASARIM-2 taslak: "Durum, sorunsuz", "Durum, kesinti var").
struct StatusV2: View {
    @Environment(AppState.self) private var state
    var home: Home
    var dial: Dial
    /// iPad regular genişlik: iki sütun (Fable 2. tur #5). Telefonda false, yerleşim aynı kalır.
    var wide: Bool = false
    /// Verilirse "Hızlı bakım" düğmesi geniş yerleşimde sağ sütunda gösterilir (telefonda StatusView altta gösterir).
    var onMaintenance: (() -> Void)? = nil

    private var sentence: StatusSentence { StatusSentence.make(home: home, serverCount: state.servers.filter { !$0.isWaiting && !$0.isDisabled }.count) }
    private var hasProblem: Bool { sentence.severity != .calm }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            if hasProblem { problemBody.padding(.bottom, -16) } else { calmBody }
        }
        // Taslak: başlık bloğu durum çubuğunun hemen altında (StatusView'in 24 pt üst boşluğunun yerine 4 pt).
        .padding(.top, -20)
    }

    // MARK: Ortak

    private var panelName: String { state.account?.panelName ?? "" }

    private var avatar: some View {
        let name = state.account?.username ?? ""
        return Button {
            state.tab = .more
            state.showAccount = true
        } label: {
            Text(state.account?.demo == true ? "KS" : String(name.prefix(2)).uppercased())
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(Theme.ink2)
                .frame(width: 34, height: 34)
                .background(Theme.quiet, in: Circle())
                .frame(width: 44, height: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(L("account.open"))
    }

    static func dialText(_ dial: Dial, nowDown: Bool, downCount: Int) -> String {
        let now = nowDown ? L("dial.now.down", downCount) : L("dial.now.ok")
        return L("dial.a11y", now, dial.badHours, dial.incidents30d)
    }

    private func sentenceLines(size: CGFloat) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            ForEach(Array(sentence.lines.enumerated()), id: \.offset) { _, line in
                Text(StatusView.text(for: line))
                    .font(.system(size: size, weight: .semibold))
                    .foregroundStyle(StatusView.lineColor(line))
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isHeader)
    }

    private func sectionHeader(_ title: String, link: String? = nil, action: (() -> Void)? = nil) -> some View {
        HStack(alignment: .center) {
            SectionTitle(title)
            Spacer()
            if let link, let action {
                Button(link, action: action)
                    .font(.subheadline)
                    .foregroundStyle(Theme.ink2)
                    .frame(minHeight: 44)
            }
        }
        .frame(height: 30)
    }

    /// "bu gece 03:10'da", "bugün 11:20'de", "dün 21:40'ta"; daha eskisi göreli.
    static func whenText(_ t: Int, now: Int) -> String {
        let cal = Calendar.current
        let d = Date(timeIntervalSince1970: TimeInterval(t)), n = Date(timeIntervalSince1970: TimeInterval(now))
        let clock = Fmt.time(t)
        let tr = Locale.current.language.languageCode?.identifier == "tr"
        let at = tr ? clock + "'" + trLocative(clock) : clock
        if cal.isDate(d, inSameDayAs: n) {
            return cal.component(.hour, from: d) < 6 ? L("when.tonight", at) : L("when.today", at)
        }
        if let y = cal.date(byAdding: .day, value: -1, to: n), cal.isDate(d, inSameDayAs: y) { return L("when.yesterday", at) }
        return Fmt.relative(t, now: now)
    }

    /// Saatin okunuşuna göre bulunma eki: 03:10 -> da, 14:20 -> de, 21:40 -> ta.
    static func trLocative(_ clock: String) -> String {
        let digits = clock.filter(\.isNumber)
        guard let last = digits.last, let lv = Int(String(last)) else { return "de" }
        if lv == 0 {
            let tens = digits.count >= 2 ? Int(String(digits[digits.index(digits.endIndex, offsetBy: -2)])) ?? 0 : 0
            // 00 sıfır, 10 on, 20 yirmi, 30 otuz, 40 kırk, 50 elli
            switch tens {
            case 0, 1, 3: return "da"
            case 4: return "ta"
            default: return "de"
            }
        }
        switch lv {
        case 1, 2, 7, 8: return "de"
        case 3, 4, 5: return "te"
        default: return "da"
        }
    }

    // MARK: Sorunsuz

    @ViewBuilder
    private var calmBody: some View {
        if wide {
            VStack(alignment: .leading, spacing: 0) {
            calmTitle
            HStack(alignment: .top, spacing: 32) {
                VStack(alignment: .leading, spacing: 0) {
                    calmHead
                    maintenanceButton.padding(.top, 24)
                }
                .frame(width: 360, alignment: .leading)
                VStack(alignment: .leading, spacing: 0) {
                    monitorsBlock.padding(.top, 8)
                    serversBlock.padding(.top, 26)
                    OnCallLine()
                    updatedLine
                }
                .frame(maxWidth: .infinity, alignment: .leading)
            }
            }
        } else {
            VStack(alignment: .leading, spacing: 0) {
                calmTitle
                calmHead
                monitorsBlock.padding(.top, 26)
                serversBlock.padding(.top, 26)
                OnCallLine()
                updatedLine
            }
        }
    }

    private var updatedLine: some View {
        Text(L("footer.updated", Fmt.time(state.loadedAt ?? home.time)))
            .font(.footnote).foregroundStyle(Theme.ink2).padding(.top, 16)
    }

    @ViewBuilder
    private var maintenanceButton: some View {
        if let onMaintenance {
            Button(L("maint.start"), action: onMaintenance)
                .buttonStyle(ActionButtonStyle(prominent: false))
                .frame(maxWidth: 320)
        }
    }

    /// Panel adı + hesap düğmesi; geniş yerleşimde iki sütunun üstünde, avatar sağ köşede.
    private var calmTitle: some View {
        HStack {
            Text(panelName).font(.headline).lineLimit(1)
            Spacer()
            avatar
        }
    }

    private var calmHead: some View {
        VStack(alignment: .leading, spacing: 0) {
            DialWithLabels(dial: dial, incidents24h: home.summary.incidents24h,
                           accessibilityText: Self.dialText(dial, nowDown: false, downCount: 0))
            sentenceLines(size: 28).padding(.top, 6)
            if let last = lastClosed {
                Text(L("last.eventV2", Self.whenText(last.resolvedAt, now: state.now), last.displayName,
                       Fmt.duration(last.duration(now: state.now))))
                    .font(.subheadline).foregroundStyle(Theme.ink2)
                    .padding(.top, 8)
            }
        }
    }

    private var lastClosed: Incident? {
        state.incidents.filter { !$0.isOpen }.max { $0.resolvedAt < $1.resolvedAt }
    }

    private var orderedMonitors: [HomeMonitor] {
        // Sorunlular önce, sonra panelin sırası (taslak listesiyle aynı).
        (home.monitors ?? []).enumerated().sorted {
            let a = rank($0.element), b = rank($1.element)
            return a != b ? a < b : $0.offset < $1.offset
        }.map(\.element)
    }

    private func rank(_ m: HomeMonitor) -> Int {
        switch m.tone {
        case .down: return 0
        case .degraded: return 1
        default: return 2
        }
    }

    @ViewBuilder
    private var monitorsBlock: some View {
        let list = orderedMonitors
        if !list.isEmpty {
            VStack(alignment: .leading, spacing: 8) {
                sectionHeader(L("monitors.title"), link: L("common.allCount", list.count)) { state.tab = .monitors }
                VStack(spacing: 0) {
                    ForEach(Array(list.prefix(5).enumerated()), id: \.element.id) { i, m in
                        if i > 0 { Rectangle().fill(Theme.sep).frame(height: 0.5).padding(.leading, 40) }
                        Button { state.openMonitor(m.id) } label: {
                            HomeMonitorRow(m: m).contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                    }
                }
                .background(Theme.surface, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
            }
        }
    }

    @ViewBuilder
    private var serversBlock: some View {
        let list = state.servers.enumerated().sorted {
            let a = rankServer($0.element), b = rankServer($1.element)
            return a != b ? a < b : $0.offset < $1.offset
        }.map(\.element)
        if !list.isEmpty {
            VStack(alignment: .leading, spacing: 8) {
                sectionHeader(L("servers.title"), link: L("common.allCount", list.count)) { state.tab = .servers }
                VStack(spacing: 0) {
                    ForEach(Array(list.prefix(2).enumerated()), id: \.element.id) { i, s in
                        if i > 0 { Rectangle().fill(Theme.sep).frame(height: 0.5).padding(.leading, 40) }
                        ServerMiniRow(s: s)
                    }
                }
                .background(Theme.surface, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
            }
        }
    }

    private func rankServer(_ s: ServerItem) -> Int {
        switch s.tone {
        case .down: return 0
        case .degraded: return 1
        default: return 2
        }
    }

    // MARK: Kesinti var

    private var problemBody: some View {
        VStack(alignment: .leading, spacing: 0) {
            problemHead
            if wide {
                let left = !home.problemMonitors.isEmpty
                HStack(alignment: .top, spacing: 24) {
                    VStack(alignment: .leading, spacing: 0) {
                        if left { downSection } else { serversSection }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    VStack(alignment: .leading, spacing: 0) {
                        if left { serversSection }
                        othersLine
                        OnCallLine(top: 18)
                        maintenanceButton.padding(.top, 18)
                    }
                    .frame(width: 340, alignment: .leading)
                }
                .padding(.bottom, 16)
            } else {
                downSection
                serversSection
                othersLine
                OnCallLine(top: 18)
            }
        }
    }

    private var problemHead: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 12) {
                WatchDial(d30: dial.d30, h24: dial.h24, nowDown: !home.problemMonitors.isEmpty, size: 64,
                          centerText: home.problemMonitors.isEmpty ? nil : "\(home.summary.down)",
                          accessibilityText: Self.dialText(dial, nowDown: !home.problemMonitors.isEmpty, downCount: home.summary.down))
                VStack(alignment: .leading, spacing: 2) {
                    Text(panelName).font(.headline).lineLimit(1)
                    Text(L("footer.updated", Fmt.time(state.loadedAt ?? home.time)))
                        .font(.footnote).foregroundStyle(.secondary)
                }
                Spacer()
                avatar
            }
            .padding(.bottom, 10)
            sentenceLines(size: 32).padding(.top, 2)
        }
    }

    @ViewBuilder
    private var downSection: some View {
            if !home.problemMonitors.isEmpty {
                SectionTitle(L("section.down")).padding(.top, 18).padding(.bottom, 8)
                VStack(spacing: 10) {
                    ForEach(sortedProblems) { m in problemCard(m) }
                }
                if home.problemMonitorsMore == true {
                    Text(L("section.more")).font(.footnote).foregroundStyle(.secondary).padding(.top, 6)
                }
            }
    }

    @ViewBuilder
    private var serversSection: some View {
            if !home.problemServers.isEmpty {
                SectionTitle(L("section.servers")).padding(.top, 18).padding(.bottom, 8)
                VStack(spacing: 10) {
                    ForEach(home.problemServers) { s in serverCard(s) }
                }
            }
    }

    @ViewBuilder
    private var othersLine: some View {
            let others = max(0, home.summary.total - home.summary.down)
            if others > 0, !home.problemMonitors.isEmpty {
                Text(others == 1 ? L("others.one") : L("others", others))
                    .font(.subheadline).foregroundStyle(.secondary)
                    .padding(.top, 18)
            }
    }

    /// En uzun süren kesinti en üstte.
    private var sortedProblems: [ProblemMonitor] {
        home.problemMonitors.enumerated().sorted { a, b in
            let sa = startOf(a.element) ?? Int.max, sb = startOf(b.element) ?? Int.max
            return sa != sb ? sa < sb : a.offset < b.offset
        }.map(\.element)
    }

    private func startOf(_ m: ProblemMonitor) -> Int? {
        home.openIncidents.first { $0.id == m.openIncidentId }?.startedAt
    }

    /// Kesintiye giren son kontrollerin başladığı sıra (sondaki başarısız dizinin ilki).
    static func outageIndex(_ p: [Int?]) -> Int? {
        guard let lastOk = p.lastIndex(where: { $0 != nil }), lastOk < p.count - 1 else { return nil }
        return lastOk + 1
    }

    /// Kesinti öncesi yanıt süresi kaç kat arttı (ilk yarının ortancasına göre); 3'ten azsa nil.
    static func trendFactor(_ p: [Int?], outage k: Int) -> Int? {
        let before = p.prefix(k).compactMap { $0 }
        guard before.count >= 6, let last = before.last else { return nil }
        let half = before.prefix(before.count / 2).sorted()
        let med = Double(half[half.count / 2])
        guard med > 0 else { return nil }
        let f = Double(last) / med
        guard f >= 3 else { return nil }
        let n = Int(f.rounded(.down))
        return n >= 10 ? n / 5 * 5 : n
    }

    private func pingMarks(_ p: [Int?], start: Int?) -> [PingChart.Mark] {
        let n = p.count
        guard n > 1 else { return [] }
        guard let start, let k = Self.outageIndex(p) else {
            return [PingChart.Mark(index: n - 1, text: L("chart.now"))]
        }
        var marks = [PingChart.Mark(index: 0, text: Fmt.time(start - k * 60))]
        // Ortadaki etiket kenarlara çok yakınsa sığmaz.
        // Taslak: 30 noktada 24. noktadaki kesinti anı ("14:31") "şimdi" etiketinin yanında gösterilir.
        if k > n / 5, k < n - max(4, n / 6) { marks.append(PingChart.Mark(index: k, text: Fmt.time(start))) }
        marks.append(PingChart.Mark(index: n - 1, text: L("chart.now")))
        return marks
    }

    @ViewBuilder
    private func problemCard(_ m: ProblemMonitor) -> some View {
        let inc = home.openIncidents.first { $0.id == m.openIncidentId }
        let card = VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 10) {
                StatusMark(tone: .down)
                Text(m.name).font(.body.weight(.semibold)).lineLimit(2)
                Spacer(minLength: 8)
                if let inc {
                    Text(Fmt.duration(inc.duration(now: state.now)))
                        .font(.body.weight(.semibold).monospacedDigit()).foregroundStyle(Theme.ink2)
                }
            }
            if let c = inc?.cause, !c.isEmpty {
                let trend = m.pings.flatMap { p in Self.outageIndex(p).flatMap { Self.trendFactor(p, outage: $0) } }
                Text(c + (trend.map { L("trend.rose", $0) } ?? ""))
                    .font(.subheadline).foregroundStyle(Theme.ink2).lineLimit(3)
                    .padding(.leading, 24).padding(.top, 2).padding(.bottom, 10)
            }
            if let p = m.pings, p.count > 1 {
                PingChart(pings: p, startLabel: nil, endLabel: L("chart.now"),
                          accessibilityText: Self.pingText(p), marks: pingMarks(p, start: inc?.startedAt),
                          height: wide ? 96 : 46)
            } else if let b = state.strips[m.id] {
                StripView(buckets: b)
            }
            if let locs = m.locStates, !locs.isEmpty {
                FlowChips(locs: locs).padding(.top, 20)
            }
        }
        .padding(.vertical, 14)
        .padding(.horizontal, 16)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.surface, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
        if let id = m.openIncidentId {
            NavigationLink(value: id) { card }.buttonStyle(.plain)
        } else {
            card
        }
    }

    /// Kartın sağındaki kısa değer: "Disk %91", "Bellek %94", "CPU %97".
    static func shortValue(_ d: FiringAlert?, names: [String]?, latest: ServerStats?) -> String {
        if let d, let v = d.value, (d.unit ?? "%") == "%" {
            let n = Int(v.rounded())
            switch d.metric {
            case "disk": return L("meter.disk", n)
            case "mem", "memory": return L("meter.mem", n)
            case "cpu": return L("meter.cpu", n)
            default: break
            }
        }
        return FiringAlert.text(names: [d?.metric ?? (names?.first ?? "")], details: d.map { [$0] }, latest: latest)
    }

    static func pingText(_ p: [Int?]) -> String {
        let nums = p.compactMap { $0 }
        let failed = p.count - nums.count
        if let lo = nums.min(), let hi = nums.max() {
            return L("chart.pings.a11y", p.count, lo, hi, failed)
        }
        return L("chart.pings.allFailed", p.count)
    }

    private func serverCard(_ s: ProblemServer) -> some View {
        let offline = s.state == "offline" || s.state == "unavailable"
        let detail = s.firingDetail?.first
        let full = state.servers.first { $0.id == s.id }
        let value: String = offline ? L("server.offline") : Self.shortValue(detail, names: s.firing, latest: full?.latest)
        let forecast = full?.nearestForecast
        return VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 10) {
                StatusMark(tone: offline ? .down : .degraded)
                Text(s.name).font(.body.weight(.semibold)).lineLimit(2)
                Spacer(minLength: 8)
                // Taslak: "Disk %91" 15 pt yarı kalın.
                Text(value).font(.system(size: 15, weight: .semibold).monospacedDigit()).foregroundStyle(offline ? Theme.down : Theme.ink2)
                    .multilineTextAlignment(.trailing)
            }
            if !offline, let d = detail, let v = d.value, (d.unit ?? "%") == "%" {
                FillMeter(pct: v, threshold: d.threshold, accessibilityText: value)
                    .padding(.leading, 24).padding(.top, 10)
                if d.metric == "disk" {
                    let thr = d.threshold.map { L("srv.threshold", Int($0.rounded())) } ?? ""
                    let fill = forecast?.days.map { L("srv.fillsIn", Int($0.rounded(.up))) } ?? ""
                    let line = [thr, fill].filter { !$0.isEmpty }.joined(separator: " ")
                    if !line.isEmpty {
                        Text(line).font(.system(size: 15)).foregroundStyle(Theme.ink2)
                            .padding(.leading, 24).padding(.top, 8)
                    }
                }
            }
            if (s.firing?.count ?? 0) > 1 {
                Text(FiringAlert.text(names: Array((s.firing ?? []).dropFirst()), details: s.firingDetail, latest: full?.latest))
                    .font(.footnote).foregroundStyle(.secondary).padding(.leading, 24).padding(.top, 6)
            }
        }
        .padding(.vertical, 14)
        .padding(.horizontal, 16)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.surface, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
        .accessibilityElement(children: .combine)
    }
}

/// Büyük kadran (204 pt) ve sağında çizgiyle bağlı üç etiket: 30 gün, 24 saat, şimdi.
struct DialWithLabels: View {
    var dial: Dial
    var incidents24h: Int?
    var accessibilityText: String
    @ScaledMetric(relativeTo: .body) private var labelWidth: CGFloat = 118

    var body: some View {
        GeometryReader { geo in
            let w = geo.size.width
            let size = min(204, max(140, w - labelWidth - 22))
            let R = size / 2, u = R / 30
            let cx = R + 2, cy = geo.size.height / 2
            let lx = w - labelWidth
            let rows = labels
            ZStack(alignment: .topLeading) {
                WatchDial(d30: dial.d30, h24: dial.h24, nowDown: false, size: size,
                          accessibilityText: accessibilityText)
                    .position(x: cx, y: cy)
                Canvas { ctx, _ in
                    for (i, r) in rows.enumerated() {
                        let y = cy + r.dy * R
                        var p = Path()
                        let start: CGPoint
                        if i == 2 {
                            start = CGPoint(x: cx + 0.16 * R, y: cy + 0.2 * R)
                            p.move(to: start)
                            p.addLine(to: CGPoint(x: cx + R + 6, y: y))
                        } else {
                            let rr = r.radius * u
                            start = CGPoint(x: cx + sqrt(max(0, rr * rr - (r.dy * R) * (r.dy * R))), y: y)
                            p.move(to: start)
                        }
                        p.addLine(to: CGPoint(x: lx - 8, y: y))
                        ctx.stroke(p, with: .color(Theme.ink2), lineWidth: 0.75)
                        ctx.fill(Path(ellipseIn: CGRect(x: start.x - 2.2, y: start.y - 2.2, width: 4.4, height: 4.4)),
                                 with: .color(i == 2 ? .white : Theme.ink))
                    }
                }
                .accessibilityHidden(true)
                ForEach(Array(rows.enumerated()), id: \.offset) { _, r in
                    VStack(alignment: .leading, spacing: 0) {
                        Text(r.title).font(.system(size: 12)).foregroundStyle(Theme.ink2)
                        Text(r.value)
                            .font(.system(size: 19, weight: .semibold))
                            .monospacedDigit()
                            .minimumScaleFactor(0.6)
                    }
                    .lineLimit(1)
                    .frame(width: labelWidth, alignment: .leading)
                    .position(x: lx + labelWidth / 2, y: cy + r.dy * R + 4)
                    .accessibilityHidden(true)
                }
            }
        }
        .frame(height: 214)
    }

    private struct Row {
        var radius: CGFloat
        var dy: CGFloat
        var title: String
        var value: String
    }

    private var labels: [Row] {
        let inc24 = dial.badHours
        return [
            Row(radius: 25.45, dy: -0.66, title: L("dial.d30", dial.incidents30d), value: Fmt.pct(dial.uptime30d)),
            Row(radius: 16.45, dy: -0.04, title: L("dial.h24", inc24), value: Fmt.pct(dial.uptime24h)),
            Row(radius: 0, dy: 0.6, title: L("dial.now"), value: L("dial.now.ok")),
        ]
    }
}

/// Konum durumları (kesinti kartı altında).
struct FlowChips: View {
    var locs: [LocationDot]
    var body: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 14) {
                ForEach(locs) { l in
                    let up = l.status == "up"
                    HStack(spacing: 6) {
                        Group {
                            if up { Circle().fill(Theme.ok) } else { RoundedRectangle(cornerRadius: 2).fill(Theme.down) }
                        }
                        .frame(width: 8, height: 8)
                        Text(up && (l.pingMs ?? 0) > 0 ? L("loc.ms", l.name, l.pingMs ?? 0) : l.name)
                            .font(.system(size: 13)).foregroundStyle(Theme.ink2)
                    }
                    .accessibilityElement(children: .combine)
                    .accessibilityLabel(L(up ? "loc.a11y.up" : "loc.a11y.down", l.name))
                }
            }
        }
    }
}

/// Durum'daki izleyici satırı: işaret, ad, uptime; altında 24 saatlik satır çizgisi.
struct HomeMonitorRow: View {
    var m: HomeMonitor
    /// İzleyiciler sekmesinde adın yanında tür ("HTTP", "DNS").
    var typeLabel: String? = nil
    /// Kesintideki izleyicide süre ("18 dk"); verilirse sağda kalın kesinti renginde.
    var downFor: String? = nil

    private var trailing: String {
        if let downFor, m.status == MonitorStatus.down, !m.isPaused { return downFor }
        if m.isPaused { return L("monitors.paused") }
        if m.tone == .maintenance { return L("monitors.maintenance") }
        if m.status == MonitorStatus.down { return L("monitors.down") }
        return Fmt.pct(m.uptime24h)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 10) {
                StatusMark(tone: m.tone)
                Text(m.name).font(.body).lineLimit(1).truncationMode(.middle)
                    .foregroundStyle(m.isPaused ? .secondary : .primary)
                    .layoutPriority(1)
                if let typeLabel {
                    Text(typeLabel).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                }
                Spacer(minLength: 8)
                Text(trailing).font(downFor != nil && m.tone == .down ? .subheadline.weight(.semibold).monospacedDigit() : .subheadline.monospacedDigit())
                    // Kesinti süresi taslaktaki gibi nötr yarı kalın; kırmızıyı soldaki işaret taşır (590 Fable 13).
                    .foregroundStyle(m.tone == .down && downFor == nil ? Theme.down : .secondary)
                    .lineLimit(1).fixedSize()
            }
            Group {
                if m.isPaused {
                    Canvas { ctx, size in
                        var p = Path()
                        p.move(to: CGPoint(x: 0, y: size.height / 2))
                        p.addLine(to: CGPoint(x: size.width, y: size.height / 2))
                        ctx.stroke(p, with: .color(Theme.ink3), style: StrokeStyle(lineWidth: 1.2, dash: [2, 4]))
                    }
                    .frame(height: 20)
                    .accessibilityHidden(true)
                } else if m.type == "push", m.h.allSatisfy({ $0 == nil }) {
                    // Push izleyici: süre yok, saatlik gelen sinyaller tik olarak.
                    Canvas { ctx, size in
                        let n = 24
                        let step = (size.width - 2) / CGFloat(n - 1)
                        for i in 0..<n {
                            let r = CGRect(x: CGFloat(i) * step, y: (size.height - 10) / 2, width: 2, height: 10)
                            ctx.fill(Path(roundedRect: r, cornerRadius: 1), with: .color(Theme.line.opacity(i % 4 == 0 ? 0.75 : 0.18)))
                        }
                    }
                    .frame(height: 20)
                    .accessibilityHidden(true)
                } else {
                    RowLine(values: m.h, down: m.d.map { $0 > 0 },
                            stroke: m.tone == .maintenance ? Theme.maintenance : Theme.line,
                            accessibilityText: Self.lineText(m))
                }
            }
            .padding(.leading, 24)
        }
        .padding(.horizontal, 16)
        .padding(.top, 11)
        .padding(.bottom, 10)
        .accessibilityElement(children: .combine)
    }

    static func lineText(_ m: HomeMonitor) -> String {
        let nums = m.h.compactMap { $0 }
        let bad = m.d.filter { $0 > 0 }.count
        guard let lo = nums.min(), let hi = nums.max() else { return L("row.a11y.nodata") }
        return L("row.a11y", lo, hi, bad)
    }
}

/// Durum'daki sunucu satırı: CPU (ya da uyarı), bellek ve disk ölçekleri.
struct ServerMiniRow: View {
    var s: ServerItem

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 10) {
                StatusMark(tone: s.tone)
                Text(s.name).font(.body).lineLimit(1)
                Spacer(minLength: 8)
                Text(trailing).font(.subheadline.monospacedDigit())
                    .foregroundStyle(s.tone == .down ? Theme.down : Theme.ink2)
            }
            if s.isWaiting {
                Text(L("server.waiting")).font(.footnote).foregroundStyle(.secondary).padding(.leading, 24)
            } else if let st = s.latest {
                HStack(alignment: .top, spacing: 14) {
                    if let hist = s.cpuHist, hist.count > 1 {
                        VStack(alignment: .leading, spacing: 3) {
                            RowLine(values: hist.map { Int($0.rounded()) }, down: [], accessibilityText: L("meter.cpuHour"), fixedMax: 100)
                                .frame(height: 20)
                            Text(L("meter.cpuHour")).font(.caption).foregroundStyle(Theme.ink2)
                        }
                        .frame(width: 132)
                    }
                    if let m = st.memPct { meter(L("meter.mem", Int(m.rounded())), m, nil, warn: false) }
                    if let d = st.diskPct {
                        let det = s.firingDetail?.first { $0.metric == "disk" }
                        meter(L("meter.disk", Int(d.rounded())), d, det?.threshold, warn: det != nil || s.nearestForecast != nil)
                    }
                }
                .padding(.leading, 24)
            }
        }
        .padding(.horizontal, 16)
        .padding(.top, 11)
        .padding(.bottom, 10)
        .accessibilityElement(children: .combine)
    }

    private var trailing: String {
        if s.tone == .ok, let c = s.latest?.cpu { return L("meter.cpu", Int(c.rounded())) }
        if s.hasWarning { return s.firingText }
        return s.stateText
    }

    private func meter(_ caption: String, _ v: Double, _ thr: Double?, warn: Bool) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            FillMeter(pct: v, threshold: thr, accessibilityText: caption)
            Text(caption).font(.caption).foregroundStyle(warn ? Theme.degraded : Theme.ink2).monospacedDigit()
        }
        .frame(maxWidth: .infinity)
    }
}
