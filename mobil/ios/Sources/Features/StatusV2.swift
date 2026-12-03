import SwiftUI

/// Durum ekranı, ikinci tur (panel features.home_v2): kadran + izleyici satır çizgileri.
/// Sorunsuzken büyük kadran ve etiketleri, sorun anında küçük kadran ve kesinti kartları
/// (MOBIL-TASARIM-2 taslak: "Durum, sorunsuz", "Durum, kesinti var").
struct StatusV2: View {
    @Environment(AppState.self) private var state
    var home: Home
    var dial: Dial

    private var sentence: StatusSentence { StatusSentence.make(home: home, serverCount: state.servers.count) }
    private var hasProblem: Bool { sentence.severity != .calm }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            if hasProblem { problemBody } else { calmBody }
        }
    }

    // MARK: Ortak

    private var panelName: String { state.account?.panelName ?? "" }

    private var avatar: some View {
        let name = state.account?.username ?? ""
        return Button {
            state.tab = .more
            state.showAccount = true
        } label: {
            Text(String(name.prefix(2)).uppercased())
                .font(.footnote.weight(.semibold))
                .foregroundStyle(.secondary)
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
        HStack(alignment: .firstTextBaseline) {
            SectionTitle(title)
            Spacer()
            if let link, let action {
                Button(link, action: action)
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
                    .frame(minHeight: 44)
            }
        }
    }

    // MARK: Sorunsuz

    private var calmBody: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack {
                Text(panelName).font(.headline).lineLimit(1)
                Spacer()
                avatar
            }
            DialWithLabels(dial: dial, incidents24h: home.summary.incidents24h,
                           accessibilityText: Self.dialText(dial, nowDown: false, downCount: 0))
                .padding(.vertical, 4)
            sentenceLines(size: 28).padding(.top, 8)
            if let last = lastClosed {
                Text(L("last.eventV2", Fmt.relative(last.resolvedAt, now: state.now), last.displayName,
                       Fmt.duration(last.duration(now: state.now))))
                    .font(.subheadline).foregroundStyle(.secondary)
                    .padding(.top, 6)
            }
            monitorsBlock.padding(.top, 24)
            serversBlock.padding(.top, 24)
            Text(L("footer.updated", Fmt.time(state.loadedAt ?? home.time)))
                .font(.footnote).foregroundStyle(.secondary).padding(.top, 18)
        }
    }

    private var lastClosed: Incident? {
        state.incidents.filter { !$0.isOpen }.max { $0.resolvedAt < $1.resolvedAt }
    }

    private var orderedMonitors: [HomeMonitor] {
        (home.monitors ?? []).sorted {
            let a = rank($0), b = rank($1)
            return a != b ? a < b : $0.name.localizedStandardCompare($1.name) == .orderedAscending
        }
    }

    private func rank(_ m: HomeMonitor) -> Int {
        switch m.tone {
        case .down: return 0
        case .degraded: return 1
        case .maintenance: return 2
        case .ok: return 3
        case .idle: return 4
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
                        if i > 0 { Divider().padding(.leading, 38) }
                        Button { state.openMonitor(m.id) } label: {
                            HomeMonitorRow(m: m).contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                    }
                }
                .background(Theme.surface, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
            }
        }
    }

    @ViewBuilder
    private var serversBlock: some View {
        let list = state.servers.sorted { rankServer($0) < rankServer($1) }
        if !list.isEmpty {
            VStack(alignment: .leading, spacing: 8) {
                sectionHeader(L("servers.title"), link: L("common.allCount", list.count)) { state.tab = .servers }
                VStack(spacing: 0) {
                    ForEach(Array(list.prefix(2).enumerated()), id: \.element.id) { i, s in
                        if i > 0 { Divider().padding(.leading, 38) }
                        ServerMiniRow(s: s)
                    }
                }
                .background(Theme.surface, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
            }
        }
    }

    private func rankServer(_ s: ServerItem) -> Int {
        switch s.tone {
        case .down: return 0
        case .degraded: return 1
        case .maintenance: return 2
        case .ok: return 3
        case .idle: return 4
        }
    }

    // MARK: Kesinti var

    private var problemBody: some View {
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
            .padding(.bottom, 14)
            sentenceLines(size: 28)
            if !home.problemMonitors.isEmpty {
                SectionTitle(L("section.down")).padding(.top, 24).padding(.bottom, 10)
                VStack(spacing: 10) {
                    ForEach(home.problemMonitors) { m in problemCard(m) }
                }
                if home.problemMonitorsMore == true {
                    Text(L("section.more")).font(.footnote).foregroundStyle(.secondary).padding(.top, 6)
                }
            }
            if !home.problemServers.isEmpty {
                SectionTitle(L("section.servers")).padding(.top, 24).padding(.bottom, 10)
                VStack(spacing: 10) {
                    ForEach(home.problemServers) { s in serverCard(s) }
                }
            }
            let others = max(0, home.summary.up)
            if others > 0, !home.problemMonitors.isEmpty {
                Text(others == 1 ? L("others.one") : L("others", others))
                    .font(.subheadline).foregroundStyle(.secondary)
                    .padding(.top, 18)
            }
        }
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
                        .font(.body.weight(.semibold).monospacedDigit()).foregroundStyle(Theme.down)
                }
            }
            if let c = inc?.cause, !c.isEmpty {
                Text(c).font(.subheadline).foregroundStyle(.secondary).lineLimit(3)
                    .padding(.leading, 21).padding(.top, 2)
            }
            if let p = m.pings, p.count > 1 {
                PingChart(pings: p, startLabel: L("chart.checks", p.count), endLabel: L("chart.now"),
                          accessibilityText: Self.pingText(p))
                    .padding(.top, 10)
            } else if let b = state.strips[m.id] {
                StripView(buckets: b).padding(.top, 10)
            }
            if let locs = m.locStates, !locs.isEmpty {
                FlowChips(locs: locs).padding(.top, 12)
            }
        }
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.surface, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
        if let id = m.openIncidentId {
            NavigationLink(value: id) { card }.buttonStyle(.plain)
        } else {
            card
        }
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
        let value: String = offline ? L("server.offline")
            : FiringAlert.text(names: [detail?.metric ?? (s.firing?.first ?? "")], details: detail.map { [$0] }, latest: full?.latest)
        return VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 10) {
                StatusMark(tone: offline ? .down : .degraded)
                Text(s.name).font(.body.weight(.semibold)).lineLimit(2)
                Spacer(minLength: 8)
                Text(value).font(.subheadline.weight(.semibold)).foregroundStyle(offline ? Theme.down : Theme.degraded)
                    .multilineTextAlignment(.trailing)
            }
            if !offline, let d = detail, let v = d.value, (d.unit ?? "%") == "%" {
                FillMeter(pct: v, threshold: d.threshold, accessibilityText: value)
                    .padding(.leading, 21)
            }
            if (s.firing?.count ?? 0) > 1 {
                Text(FiringAlert.text(names: Array((s.firing ?? []).dropFirst()), details: s.firingDetail, latest: full?.latest))
                    .font(.footnote).foregroundStyle(.secondary).padding(.leading, 21)
            }
        }
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.surface, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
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
                        ctx.stroke(p, with: .color(Color.secondary), lineWidth: 0.75)
                        ctx.fill(Path(ellipseIn: CGRect(x: start.x - 2.2, y: start.y - 2.2, width: 4.4, height: 4.4)),
                                 with: .color(i == 2 ? .white : Theme.ink))
                    }
                }
                .accessibilityHidden(true)
                ForEach(Array(rows.enumerated()), id: \.offset) { _, r in
                    VStack(alignment: .leading, spacing: 0) {
                        Text(r.title).font(.caption).foregroundStyle(.secondary)
                        Text(r.value)
                            .font(.system(.title3, design: .default).weight(.semibold).width(.expanded))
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
            HStack(spacing: 8) {
                ForEach(locs) { l in
                    let up = l.status == "up"
                    HStack(spacing: 6) {
                        StatusMark(tone: up ? .ok : .down, scale: 0.7)
                        Text(up && (l.pingMs ?? 0) > 0 ? L("loc.ms", l.name, l.pingMs ?? 0) : l.name)
                            .font(.footnote)
                    }
                    .padding(.horizontal, 10)
                    .frame(minHeight: 28)
                    .background(Theme.quiet, in: Capsule())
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
                    .foregroundStyle(m.tone == .down ? Theme.down : .secondary)
            }
            Group {
                if m.isPaused {
                    Canvas { ctx, size in
                        var p = Path()
                        p.move(to: CGPoint(x: 0, y: size.height / 2))
                        p.addLine(to: CGPoint(x: size.width, y: size.height / 2))
                        ctx.stroke(p, with: .color(Color.secondary.opacity(0.6)), style: StrokeStyle(lineWidth: 1.2, dash: [2, 4]))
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
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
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
                    .foregroundStyle(s.tone == .degraded ? Theme.degraded : (s.tone == .down ? Theme.down : .secondary))
                    .fontWeight(s.tone == .degraded ? .semibold : .regular)
            }
            if s.isWaiting {
                Text(L("server.waiting")).font(.footnote).foregroundStyle(.secondary).padding(.leading, 24)
            } else if let st = s.latest {
                HStack(spacing: 14) {
                    if let m = st.memPct { meter(L("meter.mem", Int(m.rounded())), m, nil) }
                    if let d = st.diskPct {
                        let thr = s.firingDetail?.first { $0.metric == "disk" }?.threshold
                        meter(L("meter.disk", Int(d.rounded())), d, thr)
                    }
                }
                .padding(.leading, 24)
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
        .accessibilityElement(children: .combine)
    }

    private var trailing: String {
        if s.tone == .ok, let c = s.latest?.cpu { return L("meter.cpu", Int(c.rounded())) }
        if s.hasWarning { return s.firingText }
        return s.stateText
    }

    private func meter(_ caption: String, _ v: Double, _ thr: Double?) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            FillMeter(pct: v, threshold: thr, accessibilityText: caption)
            Text(caption).font(.caption).foregroundStyle(.secondary).monospacedDigit()
        }
        .frame(maxWidth: .infinity)
    }
}

extension Fmt {
    /// "%99,95" (tr) / "99.95%" (en); yoksa tire.
    static func pct(_ v: Double?) -> String {
        guard let v else { return "-" }
        let f = NumberFormatter()
        f.locale = Locale.current
        f.minimumFractionDigits = 2
        f.maximumFractionDigits = 2
        return L("monitors.uptime", f.string(from: NSNumber(value: v)) ?? String(format: "%.2f", v))
    }
}
