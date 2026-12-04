import SwiftUI

/// Sunucular (taslak "Sunucular"): satırda son 1 saatin CPU çizgisi, bellek ve disk doluluk ölçeği
/// (eşik çentiği), 30 günün altındaki disk dolma tahmini.
struct ServersView: View {
    @Environment(AppState.self) private var state
    @State private var path: [Int] = []

    var body: some View {
        NavigationStack(path: $path) {
            Group {
                if state.servers.isEmpty {
                    VStack(spacing: 10) {
                        Image(systemName: "server.rack").font(.largeTitle).foregroundStyle(.secondary)
                        Text(L("servers.empty")).font(.title3.weight(.semibold))
                        Text(L("servers.emptyHint")).font(.subheadline).foregroundStyle(.secondary)
                    }
                    .multilineTextAlignment(.center)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .padding(32)
                } else {
                    List {
                        Section {
                            ForEach(state.servers) { s in
                                NavigationLink(value: s.id) { ServerRow(s: s, now: state.now) }
                            }
                        } header: {
                            Text(summary).font(.body).foregroundStyle(.secondary).textCase(nil)
                                .fixedSize(horizontal: false, vertical: true)
                                .padding(.bottom, 4)
                        }
                    }
                    .listStyle(.insetGrouped)
                }
            }
            .background(Theme.background)
            .refreshable { await state.refresh() }
            .navigationTitle(L("tab.servers"))
            .navigationDestination(for: Int.self) { id in ServerDetailView(serverId: id) }
        }
        .onChange(of: state.openServerId, initial: true) { _, id in
            guard let id else { return }
            path = [id]
            state.openServerId = nil
        }
    }

    /// "5 sunucu çevrimiçi, biri bağlantı bekliyor."
    private var summary: String {
        let s = state.servers
        let online = s.filter { !$0.isOffline && !$0.isWaiting && !$0.isDisabled }.count
        let waiting = s.filter(\.isWaiting).count
        let offline = s.filter(\.isOffline).count
        var parts = [L("servers.sum.online", online)]
        if offline > 0 { parts.append(L("servers.sum.offline", offline)) }
        if waiting > 0 { parts.append(L("servers.sum.waiting", waiting)) }
        return parts.joined(separator: ", ") + "."
    }
}

struct ServerRow: View {
    var s: ServerItem
    var now: Int

    /// 30 günün altındaki dolma tahmini (gün).
    private var forecastDays: Int? {
        guard let d = s.nearestForecast?.days, d < 30 else { return nil }
        return max(0, Int(d.rounded()))
    }

    private var diskThreshold: Double? {
        s.firingDetail?.first { $0.metric == "disk" }?.threshold
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                StatusMark(tone: s.tone)
                Text(s.name).font(.body.weight(.semibold)).lineLimit(1)
                Spacer(minLength: 8)
                if !warn {
                    Text(value).font(.subheadline.monospacedDigit())
                        .foregroundStyle(s.isOffline ? Theme.down : .secondary)
                        .lineLimit(1).minimumScaleFactor(0.85)
                }
            }
            // Uyarı metni (eşik + tahmin) başlıkta kesiliyordu (FABLE 9): kendi satırında, en çok 2 satır.
            if warn {
                Text(value).font(.subheadline.weight(.semibold)).foregroundStyle(Theme.degraded)
                    .lineLimit(2).fixedSize(horizontal: false, vertical: true)
            }
            if s.isWaiting || s.isDisabled || s.latest == nil {
                Text(s.isWaiting ? L("server.waitingShort") : s.isDisabled ? L("server.disabledHint") : lastSeen)
                    .font(.footnote).foregroundStyle(.secondary).lineLimit(2)
            } else if let l = s.latest {
                ViewThatFits(in: .horizontal) {
                    HStack(alignment: .bottom, spacing: 12) { gauges(l) }
                    VStack(alignment: .leading, spacing: 8) { gauges(l) }
                }
                .opacity(s.isOffline ? 0.5 : 1)
            }
        }
        .padding(.vertical, 4)
        .accessibilityElement(children: .combine)
    }

    @ViewBuilder
    private func gauges(_ l: ServerStats) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            let hist = s.cpuHist ?? []
            if hist.count > 1 {
                RowLine(values: hist.map { Int($0.rounded()) }, down: [], accessibilityText: L("server.a11y.cpuLine", Fmt.percent(l.cpu)), fixedMax: 100)
                    .frame(width: 128)
            } else {
                FillMeter(pct: l.cpu ?? 0, accessibilityText: L("server.cpu") + " " + Fmt.percent(l.cpu)).frame(width: 128)
            }
            Text(hist.count > 1 ? L("server.cpu1h") : L("server.cpu")).font(.caption).foregroundStyle(.secondary)
        }
        VStack(alignment: .leading, spacing: 3) {
            FillMeter(pct: l.memPct ?? 0, accessibilityText: L("server.memory") + " " + Fmt.percent(l.memPct))
            Text(L("server.memPct", Fmt.percent(l.memPct))).font(.caption).foregroundStyle(.secondary)
        }
        .frame(minWidth: 70)
        VStack(alignment: .leading, spacing: 3) {
            FillMeter(pct: l.diskPct ?? 0, threshold: diskThreshold, accessibilityText: L("server.disk", Fmt.percent(l.diskPct)))
            Text(L("server.disk", Fmt.percent(l.diskPct))).font(.caption)
                .foregroundStyle(forecastDays != nil ? Theme.degraded : .secondary)
        }
        .frame(minWidth: 70)
    }

    private var warn: Bool { (s.hasWarning || forecastDays != nil) && !s.isOffline }

    private var lastSeen: String {
        guard let seen = s.lastSeenAt, seen > 0 else { return s.stateText }
        return L("server.lastSeen", Fmt.relative(seen, now: now))
    }

    /// Sağdaki değer: uyarı metni, tahmin ya da anlık CPU.
    private var value: String {
        if s.isWaiting { return L("server.waiting") }
        if s.isOffline || s.isDisabled { return s.stateText }
        var parts: [String] = []
        if s.hasWarning { parts.append(s.firingText) }
        if let d = forecastDays { parts.append(L("server.fillsIn", d)) }
        if !parts.isEmpty { return parts.joined(separator: ", ") }
        return L("server.cpuNow", Fmt.percent(s.latest?.cpu))
    }
}

/// Sunucu ayrıntısı (taslak "Sunucu ayrıntısı"): CPU, bellek ve disk aynı zaman ekseninde eşikli küçük grafikler,
/// disk tahmin çizgisi, güvenlik özeti, son olaylar. Uçlar paralel; eski panelde eksik olan bölüm gizlenir.
struct ServerDetailView: View {
    @Environment(AppState.self) private var state
    let serverId: Int
    @State private var info: ServerDetailInfo?
    @State private var series: [ServerSeriesPoint] = []
    @State private var timeline: [ServerTimelineEvent] = []
    @State private var security: ServerSecurityDetail?
    @State private var range = "24h"
    @State private var loaded = false

    private var s: ServerItem? { info?.item ?? state.servers.first { $0.id == serverId } }

    var body: some View {
        ScrollView {
            if let s {
                VStack(alignment: .leading, spacing: 24) {
                    head(s)
                    if s.latest != nil {
                        Picker(L("server.range"), selection: $range) {
                            Text(L("range.1h")).tag("1h")
                            Text(L("range.24h")).tag("24h")
                            Text(L("range.7d")).tag("7d")
                        }
                        .pickerStyle(.segmented)
                        charts(s)
                    }
                    if let f = s.nearestForecast { forecast(f, s) }
                    securitySection(s)
                    if state.canManageServers { ServerManageSection(serverId: serverId) }
                    if !timeline.isEmpty { events }
                    if s.isWaiting {
                        Text(L("server.waitingHint")).font(.body).foregroundStyle(.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                    } else if s.isDisabled {
                        Text(L("server.disabledHint")).font(.body).foregroundStyle(.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    // 0 = hiç görülmedi; 1970'e göre "56 yıl önce" yazmasın.
                    if let seen = s.lastSeenAt, seen > 0 {
                        Text(L("server.lastSeen", Fmt.relative(seen, now: state.now))).font(.footnote).foregroundStyle(.secondary)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(20)
            } else {
                ProgressView().padding(.top, 80)
            }
        }
        .background(Theme.background)
        .navigationBarTitleDisplayMode(.inline)
        .task { await load() }
        .onChange(of: range) { _, _ in Task { await loadSeries() } }
    }

    // MARK: Başlık

    private func head(_ s: ServerItem) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 8) {
                StatusMark(tone: s.tone)
                Text(s.hasWarning ? L("server.warning", s.firingText) : s.stateText)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(s.hasWarning ? Theme.degraded : s.isOffline ? Theme.down : .secondary)
            }
            Text(s.name).font(.title.weight(.semibold)).fixedSize(horizontal: false, vertical: true)
            if !hostLine(s).isEmpty {
                Text(hostLine(s)).font(.subheadline).foregroundStyle(.secondary)
            }
        }
        .accessibilityElement(children: .combine)
    }

    /// "AlmaLinux 9.8, 8 çekirdek, 47 gündür açık"
    private func hostLine(_ s: ServerItem) -> String {
        var p: [String] = []
        if let pl = s.host?.platform, !pl.isEmpty { p.append(pl) }
        if let c = s.host?.cores, c > 0 { p.append(L("server.cores", c)) }
        if let up = s.latest?.uptime, up > 0 { p.append(L("server.upFor", Fmt.duration(up))) }
        return p.joined(separator: ", ")
    }

    // MARK: Küçük çoklu grafikler

    private var xDomain: ClosedRange<Date> {
        let span: TimeInterval = range == "1h" ? 3600 : range == "7d" ? 7 * 86400 : 86400
        let end = Date(timeIntervalSince1970: TimeInterval(state.now))
        return end.addingTimeInterval(-span)...end
    }

    private func pts(_ k: KeyPath<ServerSeriesPoint, Double?>) -> [ValuePoint] {
        series.compactMap { p in p[keyPath: k].map { ValuePoint(date: Date(timeIntervalSince1970: TimeInterval(p.t)), value: $0) } }
    }

    @ViewBuilder
    private func charts(_ s: ServerItem) -> some View {
        let l = s.latest
        VStack(alignment: .leading, spacing: 18) {
            mini(L("server.cpu"), l?.cpu, pts(\.cpu), info?.threshold("cpu"), axis: false)
            mini(L("server.memory"), l?.memPct, pts(\.mem), info?.threshold("mem"), axis: false)
            mini(L("server.diskRoot"), l?.diskPct, pts(\.disk), info?.threshold("disk"), axis: true)
        }
        .padding(16)
        .background(Theme.surface, in: RoundedRectangle(cornerRadius: 14))
    }

    private func mini(_ title: String, _ now: Double?, _ p: [ValuePoint], _ thr: Double?, axis: Bool) -> some View {
        let over = thr.map { (now ?? 0) >= $0 } ?? false
        return VStack(alignment: .leading, spacing: 6) {
            HStack(alignment: .firstTextBaseline) {
                Text(title).font(.subheadline).foregroundStyle(.secondary)
                Spacer()
                Text(Fmt.percent(now)).font(.title3.weight(.semibold).monospacedDigit())
                    .foregroundStyle(over ? Theme.degraded : Theme.ink)
            }
            if p.count > 1 {
                ThresholdMiniChart(points: p, threshold: thr, xDomain: xDomain, showAxis: axis,
                                   accessibilityText: miniSentence(title, p, thr))
            } else if loaded {
                Text(L("monitor.noData")).font(.footnote).foregroundStyle(.secondary).frame(height: 46)
            } else {
                ProgressView().frame(maxWidth: .infinity).frame(height: 46)
            }
        }
    }

    private func miniSentence(_ title: String, _ p: [ValuePoint], _ thr: Double?) -> String {
        let v = p.map(\.value)
        var s = L("server.a11y.mini", title, Fmt.percent(v.min()), Fmt.percent(v.max()))
        if let thr { s += " " + L("server.a11y.threshold", Fmt.percent(thr), v.filter { $0 > thr }.count) }
        return s
    }

    // MARK: Disk tahmini

    private func forecast(_ f: DiskForecast, _ s: ServerItem) -> some View {
        let days = f.days ?? 0
        let full = Date(timeIntervalSince1970: TimeInterval(state.now) + days * 86400)
        let bytes = ByteCountFormatter()
        bytes.countStyle = .decimal
        let free = max(0, (f.total ?? 0) - (f.used ?? 0))
        let past = pts(\.disk)
        return VStack(alignment: .leading, spacing: 10) {
            SectionTitle(L("server.forecastTitle"))
            VStack(alignment: .leading, spacing: 12) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(L("server.forecastWhen", full.formatted(.dateTime.day().month(.wide)))).font(.body.weight(.semibold))
                    Text(L("server.forecastRate", bytes.string(fromByteCount: Int64(f.perDay ?? 0)), bytes.string(fromByteCount: Int64(free))))
                        .font(.subheadline).foregroundStyle(.secondary)
                }
                if past.count > 1 {
                    ForecastChart(past: past, fullAt: full, threshold: info?.threshold("disk"),
                                  accessibilityText: L("server.a11y.forecast", Fmt.percent(past.last?.value),
                                                       full.formatted(.dateTime.day().month(.wide))))
                }
            }
            .padding(16)
            .background(Theme.surface, in: RoundedRectangle(cornerRadius: 14))
        }
    }

    // MARK: Güvenlik

    @ViewBuilder
    private func securitySection(_ s: ServerItem) -> some View {
        if let sec = s.security {
            VStack(alignment: .leading, spacing: 10) {
                SectionTitle(L("server.security"))
                VStack(spacing: 0) {
                    if let u = sec.updTotal, u > 0 {
                        let oldest = security?.oldestPending ?? sec.oldestSecurity
                        secRow(.degraded, L("server.updatesPending", u),
                               oldest.map { L("server.oldest", Fmt.duration(max(0, state.now - $0))) })
                    } else if sec.updTotal != nil {
                        secRow(.ok, L("server.upToDate"), nil)
                    }
                    if sec.rebootRequired == true { Divider().padding(.leading, 14); secRow(.degraded, L("server.reboot"), nil) }
                    if let fw = sec.fwActive, fw >= 0 {
                        Divider().padding(.leading, 14)
                        secRow(fw == 1 ? .ok : .degraded, fw == 1 ? L("server.fwOn") : L("server.fwOff"), nil)
                    }
                    // Windows Defender (av_ok -1: yok ya da bilinmiyor).
                    if let av = sec.avOk, av >= 0 {
                        Divider().padding(.leading, 14)
                        secRow(av == 1 ? .ok : .degraded, av == 1 ? L("server.avOn") : L("server.avProblem"),
                               sec.avSigAgeH.flatMap { $0 >= 0 ? L("server.avSig", Fmt.duration($0 * 3600)) : nil })
                    }
                }
                .background(Theme.surface, in: RoundedRectangle(cornerRadius: 12))
            }
        }
    }

    private func secRow(_ tone: Tone, _ title: String, _ value: String?) -> some View {
        HStack(spacing: 10) {
            StatusMark(tone: tone)
            Text(title).font(.body)
            Spacer(minLength: 8)
            if let value { Text(value).font(.subheadline).foregroundStyle(.secondary) }
        }
        .padding(.horizontal, 14).padding(.vertical, 11)
        .accessibilityElement(children: .combine)
    }

    // MARK: Son olaylar

    private var events: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(L("server.recentEvents"))
            ForEach(timeline.prefix(8)) { e in
                HStack(alignment: .firstTextBaseline, spacing: 12) {
                    Text(stamp(e.time)).font(.footnote.monospacedDigit()).foregroundStyle(.secondary)
                        .frame(minWidth: 48, alignment: .leading)
                    VStack(alignment: .leading, spacing: 1) {
                        Text(e.title).font(.subheadline.weight(.medium))
                            .foregroundStyle(e.level == "error" || e.level == "critical" ? Theme.down : e.level == "warning" ? Theme.degraded : Theme.ink)
                        if let sub = e.subject, !sub.isEmpty {
                            Text(sub).font(.footnote).foregroundStyle(.secondary)
                        }
                    }
                }
                .accessibilityElement(children: .combine)
            }
        }
    }

    private func stamp(_ t: Int) -> String {
        Calendar.current.isDateInToday(Date(timeIntervalSince1970: TimeInterval(t))) ? Fmt.time(t) : Fmt.dayTitle(t, now: state.now)
    }

    // MARK: Yükleme

    private func load() async {
        guard let api = state.api else { return }
        async let i = try? api.serverInfo(id: serverId)
        async let st = try? api.serverStats(id: serverId, range: range)
        async let tl = try? api.serverTimeline(id: serverId)
        async let sc = try? api.serverSecurity(id: serverId)
        let (info, stats, tline, sec) = await (i, st, tl, sc)
        if let info { self.info = info } else if let item = await state.serverDetail(serverId) {
            self.info = ServerDetailInfo(item: item, alerts: [])
        }
        series = stats?.reduced() ?? []
        timeline = tline ?? []
        security = sec
        loaded = true
    }

    private func loadSeries() async {
        guard let api = state.api else { return }
        loaded = false
        series = (try? await api.serverStats(id: serverId, range: range))?.reduced() ?? []
        loaded = true
    }
}
