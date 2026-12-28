import SwiftUI

/// Sunucular (taslak "Sunucular"): satırda son 1 saatin CPU çizgisi, bellek ve disk doluluk ölçeği
/// (eşik çentiği), 30 günün altındaki disk dolma tahmini.
struct ServersView: View {
    @Environment(AppState.self) private var state
    @State private var path: [Int] = []

    var body: some View {
        NavigationStack(path: $path) {
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    TZLargeTitle(text: L("tab.servers")) { EmptyView() }
                    if state.servers.isEmpty {
                        VStack(spacing: 10) {
                            Image(systemName: "server.rack").font(.largeTitle).foregroundStyle(TZ.ink2)
                            Text(L("servers.empty")).font(.title3.weight(.semibold))
                            Text(L("servers.emptyHint")).font(.subheadline).foregroundStyle(TZ.ink2)
                        }
                        .multilineTextAlignment(.center)
                        .frame(maxWidth: .infinity)
                        .padding(.top, 120)
                    } else {
                        Text(summary).font(.system(size: 15)).foregroundStyle(TZ.ink2)
                            .fixedSize(horizontal: false, vertical: true)
                            .padding(.top, -6).padding(.bottom, 14)
                        TZList {
                            ForEach(Array(state.servers.enumerated()), id: \.element.id) { i, s in
                                if i > 0 { TZRowSep() }
                                NavigationLink(value: s.id) { ServerRow(s: s, now: state.now) }
                                    .buttonStyle(.plain)
                            }
                        }
                    }
                }
                .padding(.horizontal, 20).tkReadable().padding(.top, 4).padding(.bottom, 32)
            }
            .background(TZ.bg)
            .refreshable { await state.refresh() }
            .toolbar(.hidden, for: .navigationBar)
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
        if waiting == 1 { parts.append(L("servers.sum.waitingOne")) } else if waiting > 1 { parts.append(L("servers.sum.waiting", waiting)) }
        return parts.joined(separator: ", ") + "."
    }
}

/// Satır (taslak srvRow): ad + sağda anlık CPU ya da tek satır uyarı ("Disk %91, 6 günde dolar");
/// altta 132 pt CPU kıvılcımı, bellek ve disk ölçekleri (disk eşik çentiği yalnız uyarıda).
struct ServerRow: View {
    var s: ServerItem
    var now: Int
    @Environment(\.horizontalSizeClass) private var sizeClass

    /// 30 günün altındaki dolma tahmini (gün).
    private var forecastDays: Int? {
        guard let d = s.nearestForecast?.days, d < 30 else { return nil }
        return max(0, Int(d.rounded()))
    }

    private var diskThreshold: Double? {
        s.firingDetail?.first { $0.metric == "disk" }?.threshold
    }

    var body: some View {
        TZRow(tone: s.tone, name: s.name, value: value, valueBold: warn) {
            Group {
                if s.isWaiting || s.isDisabled || s.latest == nil {
                    Text(s.isWaiting ? L("server.waitingShort") : s.isDisabled ? L("server.disabledHint") : lastSeen)
                        .font(.system(size: 13)).foregroundStyle(TZ.ink2).lineLimit(2)
                } else if let l = s.latest {
                    gauges(l).opacity(s.isOffline ? 0.5 : 1)
                }
            }
            .padding(.top, 6)
        }
        .accessibilityElement(children: .combine)
    }

    /// Geniş ekranda (iPad) üç sütun eşit, çubuklar sütunu doldurur; telefonda taslak ölçüleri.
    private var wide: Bool { sizeClass == .regular }
    private var meterWidth: CGFloat? { wide ? nil : 74 }

    private func gauges(_ l: ServerStats) -> some View {
        HStack(alignment: .bottom, spacing: wide ? 24 : 12) {
            VStack(alignment: .leading, spacing: 3) {
                let hist = s.cpuHist ?? []
                if hist.count > 1 { TZSpark(values: hist) } else { TZMeter(pct: l.cpu ?? 0, threshold: nil, width: meterWidth) }
                Text(hist.count > 1 ? L("server.cpu1h") : L("server.cpu")).font(.system(size: 13)).foregroundStyle(TZ.ink2).lineLimit(1)
            }
            .frame(width: wide ? nil : 132, alignment: .leading)
            .frame(maxWidth: wide ? .infinity : nil, alignment: .leading)
            VStack(alignment: .leading, spacing: 3) {
                TZMeter(pct: l.memPct ?? 0, threshold: nil, width: meterWidth)
                Text(L("server.memPct", Fmt.percent(l.memPct))).font(.system(size: 13)).foregroundStyle(TZ.ink2).lineLimit(1)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            VStack(alignment: .leading, spacing: 3) {
                TZMeter(pct: l.diskPct ?? 0, threshold: s.hasWarning ? diskThreshold : nil, width: meterWidth)
                Text(L("server.disk", Fmt.percent(l.diskPct))).font(.system(size: 13)).lineLimit(1)
                    .foregroundStyle(forecastDays != nil ? TZ.warn : TZ.ink2)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel([L("server.a11y.cpuLine", Fmt.percent(l.cpu)), L("server.memPct", Fmt.percent(l.memPct)),
                             L("server.disk", Fmt.percent(l.diskPct))].joined(separator: ", "))
    }

    private var warn: Bool { (s.hasWarning || forecastDays != nil) && !s.isOffline }

    private var lastSeen: String {
        guard let seen = s.lastSeenAt, seen > 0 else { return s.stateText }
        return L("server.lastSeen", Fmt.relative(seen, now: now))
    }

    /// Sağdaki değer: ilk uyarı (eşiksiz) + tahmin, durum ya da anlık CPU.
    private var value: String {
        if s.isWaiting { return L("server.waiting") }
        if s.isOffline || s.isDisabled { return s.stateText }
        var parts: [String] = []
        if let first = s.firingList.first { parts.append(Self.alertShort(first, s)) }
        if let d = forecastDays { parts.append(L("server.fillsIn", d)) }
        if !parts.isEmpty { return parts.joined(separator: ", ") }
        return L("server.cpuNow", Fmt.percent(s.latest?.cpu))
    }

    /// "Disk %91": uyarının eşiksiz kısa biçimi.
    static func alertShort(_ name: String, _ s: ServerItem) -> String {
        let d = s.firingDetail?.map { a -> FiringAlert in var b = a; b.threshold = nil; return b }
        return FiringAlert.text(names: [name], details: d, latest: s.latest)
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
    /// Disk tahmini için 30 günlük doluluk (yoksa seçili aralık).
    @State private var month: [ServerSeriesPoint] = []

    private var s: ServerItem? { info?.item ?? state.servers.first { $0.id == serverId } }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                TZNavBar()
                if let s {
                    head(s)
                    if s.latest != nil {
                        TZSegmented(options: [("1h", L("range.1h")), ("24h", L("range.24h")), ("7d", L("range.7d"))], selection: $range)
                            .padding(.top, 14).padding(.bottom, 10)
                        charts(s)
                    }
                    if let f = s.nearestForecast { forecast(f, s) }
                    securitySection(s)
                    if !timeline.isEmpty { events }
                    if s.isWaiting {
                        Text(L("server.waitingHint")).font(.system(size: 15)).foregroundStyle(TZ.ink2)
                            .fixedSize(horizontal: false, vertical: true).padding(.top, 20)
                    } else if s.isDisabled {
                        Text(L("server.disabledHint")).font(.system(size: 15)).foregroundStyle(TZ.ink2)
                            .fixedSize(horizontal: false, vertical: true).padding(.top, 20)
                    }
                    // Yönetim menüleri (kurallar, kanallar, sertifikalar, denetimler) taslakta yok: en sonda korunur.
                    if state.canManageServers { ServerManageSection(serverId: serverId).padding(.top, TZ.secTop) }
                    // 0 = hiç görülmedi; 1970'e göre "56 yıl önce" yazmasın.
                    if let seen = s.lastSeenAt, seen > 0 {
                        Text(L("server.lastSeen", Fmt.relative(seen, now: state.now))).font(.system(size: 13)).foregroundStyle(TZ.ink2)
                            .padding(.top, 16)
                    }
                } else {
                    ProgressView().frame(maxWidth: .infinity).padding(.top, 80)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 20).tkReadable().padding(.top, 4).padding(.bottom, 32)
        }
        .background(TZ.bg)
        .toolbar(.hidden, for: .navigationBar)
        .task { await load() }
        .onChange(of: range) { _, _ in Task { await loadSeries() } }
    }

    // MARK: Başlık

    private func head(_ s: ServerItem) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 10) {
                TZMark(tone: s.tone)
                Text(s.hasWarning ? L("server.warning", warnLower(s)) : s.stateText)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(s.hasWarning ? TZ.warn : s.isOffline ? TZ.down : TZ.ink2)
            }
            .padding(.top, 6).padding(.bottom, 2)
            Text(s.name).font(.system(size: 28, weight: .semibold)).fixedSize(horizontal: false, vertical: true)
                .padding(.vertical, 2)
            if !hostLine(s).isEmpty {
                Text(hostLine(s)).font(.system(size: 15)).foregroundStyle(TZ.ink2)
            }
        }
        .accessibilityElement(children: .combine)
    }

    /// "Uyarı: disk %91": ilk uyarı eşiksiz, cümle içinde küçük harfle (CPU kısaltması korunur).
    private func warnLower(_ s: ServerItem) -> String {
        let t = s.firingList.map { ServerRow.alertShort($0, s) }.joined(separator: ", ")
        guard let f = t.first, !t.hasPrefix("CPU") else { return t }
        return String(f).lowercased(with: Locale.current) + t.dropFirst()
    }

    /// "AlmaLinux 9.8, 8 çekirdek, 47 gündür açık"
    private func hostLine(_ s: ServerItem) -> String {
        var p: [String] = []
        if let pl = s.host?.platform, !pl.isEmpty { p.append(pl) }
        if let c = s.host?.cores, c > 0 { p.append(L("server.cores", c)) }
        if let up = s.latest?.uptime, up > 0 { p.append(L("server.upForLong", TZText.since(up))) }
        return p.joined(separator: ", ")
    }

    // MARK: Küçük çoklu grafikler

    private func pts(_ k: KeyPath<ServerSeriesPoint, Double?>, _ src: [ServerSeriesPoint]? = nil) -> [ValuePoint] {
        (src ?? series).compactMap { p in p[keyPath: k].map { ValuePoint(date: Date(timeIntervalSince1970: TimeInterval(p.t)), value: $0) } }
    }

    private func charts(_ s: ServerItem) -> some View {
        let l = s.latest
        return VStack(alignment: .leading, spacing: 20) {
            mini(L("server.cpu"), l?.cpu, \.cpu, info?.threshold("cpu"))
            mini(L("server.memory"), l?.memPct, \.mem, info?.threshold("mem"))
            mini(L("server.diskRoot"), l?.diskPct, \.disk, info?.threshold("disk"))
        }
        .padding(.horizontal, 16).padding(.top, 14).padding(.bottom, 26)
        .background(TZ.surface, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
    }

    private func mini(_ title: String, _ now: Double?, _ k: KeyPath<ServerSeriesPoint, Double?>, _ thr: Double?) -> some View {
        let over = thr.map { (now ?? 0) >= $0 } ?? false
        let p = pts(k)
        return VStack(alignment: .leading, spacing: 6) {
            HStack(alignment: .firstTextBaseline) {
                Text(title).font(.system(size: 15)).foregroundStyle(TZ.ink2)
                Spacer()
                Text(Fmt.percent(now)).font(.system(size: 20, weight: .semibold).monospacedDigit())
                    .foregroundStyle(over ? TZ.warn : Theme.ink)
            }
            if series.count > 1 {
                TZMiniChart(values: series.map { $0[keyPath: k] }, threshold: thr, accessibilityText: miniSentence(title, p, thr))
            } else if loaded {
                Text(L("monitor.noData")).font(.system(size: 13)).foregroundStyle(TZ.ink2).frame(height: 46)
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
        let past = pts(\.disk, month.count > 1 ? month : series)
        return VStack(alignment: .leading, spacing: 0) {
            TZSection(L("server.forecastTitle"))
            VStack(alignment: .leading, spacing: 0) {
                Text(L("server.forecastWhen", full.formatted(.dateTime.day().month(.wide)))).font(.system(size: 17, weight: .semibold))
                    .padding(.bottom, 2)
                Text(L("server.forecastRate", bytes.string(fromByteCount: Int64(f.perDay ?? 0)), bytes.string(fromByteCount: Int64(free))))
                    .font(.system(size: 15)).foregroundStyle(TZ.ink2)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.bottom, 14)
                if past.count > 1 {
                    TZForecastChart(past: past, fullAt: full, threshold: info?.threshold("disk"),
                                    accessibilityText: L("server.a11y.forecast", Fmt.percent(past.last?.value),
                                                         full.formatted(.dateTime.day().month(.wide))))
                    Color.clear.frame(height: 16)
                }
            }
            .padding(.horizontal, 16).padding(.vertical, 14)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(TZ.surface, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
        }
    }

    // MARK: Güvenlik

    @ViewBuilder
    private func securitySection(_ s: ServerItem) -> some View {
        if let sec = s.security {
            let rows = securityRows(sec)
            if !rows.isEmpty {
                VStack(alignment: .leading, spacing: 0) {
                    TZSection(L("server.security"))
                    TZList {
                        ForEach(Array(rows.enumerated()), id: \.offset) { i, r in
                            if i > 0 { TZRowSep() }
                            TZRow(tone: r.tone, name: r.title, value: r.value).accessibilityElement(children: .combine)
                        }
                    }
                }
            }
        }
    }

    private func securityRows(_ sec: ServerSecurity) -> [(tone: Tone, title: String, value: String?)] {
        var out: [(tone: Tone, title: String, value: String?)] = []
        if let u = sec.updTotal, u > 0 {
            let oldest = security?.oldestPending ?? sec.oldestSecurity
            out.append((.degraded, L("server.updatesPending", u), oldest.map { L("server.oldest", TZText.long(max(0, state.now - $0))) }))
        } else if sec.updTotal != nil {
            out.append((.ok, L("server.upToDate"), nil))
        }
        if sec.rebootRequired == true { out.append((.degraded, L("server.reboot"), nil)) }
        if let fw = sec.fwActive, fw >= 0 { out.append((fw == 1 ? .ok : .degraded, fw == 1 ? L("server.fwOn") : L("server.fwOff"), nil)) }
        // Windows Defender (av_ok -1: yok ya da bilinmiyor).
        if let av = sec.avOk, av >= 0 {
            out.append((av == 1 ? .ok : .degraded, av == 1 ? L("server.avOn") : L("server.avProblem"),
                        sec.avSigAgeH.flatMap { $0 >= 0 ? L("server.avSig", Fmt.duration($0 * 3600)) : nil }))
        }
        return out
    }

    // MARK: Son olaylar

    private var events: some View {
        VStack(alignment: .leading, spacing: 0) {
            TZSection(L("server.recentEvents"))
            TZTimeline(items: timeline.prefix(8).enumerated().map { i, e in
                let good = e.kind.contains("reboot") || e.kind.hasSuffix("_cleared") || e.kind.hasSuffix("resolved") || e.kind == "online"
                let bad = e.level == "error" || e.level == "critical"
                return TZTimelineItem(id: "\(i)-\(e.time)", time: stamp(e.time), dot: bad ? .down : good ? .good : .plain,
                                      title: e.title, detail: e.subject)
            })
        }
    }

    private func stamp(_ t: Int) -> String {
        let d = Date(timeIntervalSince1970: TimeInterval(t)), cal = Calendar.current
        if cal.isDate(d, inSameDayAs: Date(timeIntervalSince1970: TimeInterval(state.now))) { return Fmt.time(t) }
        if let y = cal.date(byAdding: .day, value: -1, to: Date(timeIntervalSince1970: TimeInterval(state.now))), cal.isDate(d, inSameDayAs: y) {
            return L("day.yesterdayLower")
        }
        return d.formatted(.dateTime.day().month(.abbreviated))
    }

    // MARK: Yükleme

    private func load() async {
        guard let api = state.api else { return }
        // async let + try? burada swift_task_dealloc ile çöküyordu (iOS ekran testi 52348026615,
        // ServerDetailView.load SIGABRT); dört istek ayrı görevlerle yine paralel.
        let id = serverId, rng = range
        let ti = Task { try? await api.serverInfo(id: id) }
        let tst = Task { try? await api.serverStats(id: id, range: rng) }
        let ttl = Task { try? await api.serverTimeline(id: id) }
        let tsc = Task { try? await api.serverSecurity(id: id) }
        let info = await ti.value, stats = await tst.value, tline = await ttl.value, sec = await tsc.value
        if let info { self.info = info } else if let item = await state.serverDetail(serverId) {
            self.info = ServerDetailInfo(item: item, alerts: [])
        }
        series = stats?.reduced() ?? []
        timeline = tline ?? []
        security = sec
        loaded = true
        if self.info?.item.nearestForecast != nil {
            month = (try? await api.serverStats(id: serverId, range: "30d"))?.reduced(to: 60) ?? []
        }
    }

    private func loadSeries() async {
        guard let api = state.api else { return }
        loaded = false
        series = (try? await api.serverStats(id: serverId, range: range))?.reduced() ?? []
        loaded = true
    }
}
