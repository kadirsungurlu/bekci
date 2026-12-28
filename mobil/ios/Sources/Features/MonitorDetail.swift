import SwiftUI
import UIKit

/// İzleyici ayrıntısı (MOBIL-TASARIM-2 taslak "İzleyici ayrıntısı"): dört paralel istek
/// (izleyici, 24 saat ham seri, 7 gün saatlik + p95, son olaylar). 30 gün seçilince ayrıca çekilir.
struct MonitorDetailView: View {
    @Environment(AppState.self) private var state
    var monitorId: Int

    enum Range: Hashable { case h24, d7, d30 }

    @State private var detail: MonitorDetail?
    @State private var raw: [SeriesPoint] = []
    @State private var week: HourlySeries?
    @State private var month: HourlySeries?
    @State private var incidents: [Incident] = []
    @State private var range: Range = .h24
    @State private var failed = false
    @State private var editTarget: EditTarget?
    @State private var assign: MonitorAssignSheet.Kind?
    @State private var showMaint = false
    @State private var actionError: String?
    @State private var working = false
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                // Olay ve sunucu ayrıntısıyla aynı başlık: kendi geri dairesi, sağda Düzenle + menü (590 Fable 12).
                TZNavBar { navTrailing }
                if let d = detail {
                    content(d)
                } else if failed {
                    VStack(spacing: 10) {
                        Image(systemName: "wifi.exclamationmark").font(.title2).foregroundStyle(.secondary)
                        Text(L("monitor.loadFailed")).font(.body).foregroundStyle(.secondary).multilineTextAlignment(.center)
                        Button(L("load.retry")) { Task { await load() } }
                            .buttonStyle(ActionButtonStyle(prominent: false))
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.top, 80)
                } else {
                    ProgressView().frame(maxWidth: .infinity).padding(.top, 80)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 20)
            .padding(.top, 4)
            .padding(.bottom, 28)
        }
        .background(TK.bg)
        .toolbar(.hidden, for: .navigationBar)
        .sheet(item: $editTarget) { t in editSheet(t.id) }
        .sheet(item: $assign) { k in MonitorAssignSheet(monitorId: monitorId, kind: k) { Task { await load() } } }
        .sheet(isPresented: $showMaint) { MonitorMaintenanceSheet(monitorId: monitorId, name: detail?.monitor.name ?? "") }
        .alert(L("err.action"), isPresented: Binding(get: { actionError != nil }, set: { if !$0 { actionError = nil } })) {
            Button(L("common.close"), role: .cancel) {}
        } message: { Text(actionError ?? "") }
        .overlay { if working { ProgressView().padding(20).background(.regularMaterial, in: RoundedRectangle(cornerRadius: 14)) } }
        .refreshable { await load() }
        .task { await load() }
    }

    private var navTrailing: some View {
        HStack(spacing: 8) {
            Button { editTarget = EditTarget(id: monitorId) } label: {
                Text(L("monitor.edit"))
                    .font(.system(size: 17, weight: .semibold))
                    .foregroundStyle(Theme.ink)
                    .padding(.horizontal, 16)
                    .frame(height: 44)
                    .background(TZ.surface, in: Capsule())
                    .overlay(Capsule().strokeBorder(TZ.sep, lineWidth: 0.5))
                    .contentShape(Capsule())
            }
            .buttonStyle(.plain)
            Menu {
                if let d = detail {
                    MonitorMenuItems(paused: !d.monitor.active,
                                     onPause: { perform(d.monitor.active ? .pause : .resume) },
                                     onClone: { perform(.clone) },
                                     onMaintenance: { showMaint = true },
                                     onDelete: { perform(.delete) })
                    if state.canManageMonitors {
                        Button { assign = .channels } label: { Label(L("mact.channels"), systemImage: "bell") }
                        Button { assign = .tags } label: { Label(L("mact.tags"), systemImage: "tag") }
                    }
                    Divider()
                }
                Button {
                    UIPasteboard.general.string = "bekci://izleyici/\(monitorId)"
                } label: { Label(L("monitor.copyLink"), systemImage: "link") }
                if let url = panelURL {
                    Link(destination: url) { Label(L("monitor.openPanel"), systemImage: "safari") }
                }
            } label: {
                TZCircleSymbol(systemName: "ellipsis")
            }
            .accessibilityLabel(L("monitor.moreActions"))
        }
    }

    private var panelURL: URL? {
        guard let acc = state.account, !acc.demo else { return nil }
        return URL(string: acc.address + "/#/monitors/\(monitorId)")
    }

    /// Eylem: duraklat/sürdür, kopyala (sonra kopyanın formu), sil (onay alt sayfası, sonra geri).
    private func perform(_ a: MonitorEditAction) {
        guard let d = detail else { return }
        Task {
            switch a {
            case .pause, .resume:
                working = true
                actionError = await state.setMonitorPaused(monitorId, paused: a == .pause)
                working = false
                await load()
            case .clone:
                working = true
                let r = await state.cloneMonitor(monitorId)
                working = false
                switch r {
                case .success(let nid): editTarget = EditTarget(id: nid)
                case .failure(let e): actionError = e.text
                }
            case .delete:
                working = true
                let tagIds = state.monitors.first { $0.id == monitorId }?.tags?.map(\.id) ?? []
                await state.askDeleteMonitor(id: monitorId, name: d.monitor.name, tagIds: tagIds) { dismiss() }
                working = false
            }
        }
    }

    /// Düzenle formunun alt düğmeleri: form kapanır, sonra eylem çalışır (iki alt sayfa üst üste açılamaz).
    private func footer(for id: Int) -> MonitorEditFooter? {
        guard id == monitorId, state.canManageMonitors else { return nil }
        let paused = detail.map { !$0.monitor.active } ?? false
        return MonitorEditFooter(paused: paused, handle: { a in
            editTarget = nil
            Task {
                try? await Task.sleep(for: .milliseconds(450))
                perform(a)
            }
        })
    }

    @ViewBuilder
    private func editSheet(_ id: Int) -> some View {
        if state.canManage {
            MonitorEditView(monitorId: id,
                            onSaved: { _ in Task { await load() } },
                            footer: footer(for: id))
        } else {
            ManageOffSheet(title: L("monitor.edit"), text: L("monitor.manageOff"), actionTitle: L("monitor.manageOpen")) {
                state.tab = .more
                state.showAccount = true
            }
        }
    }

    // MARK: Veri

    private func load() async {
        guard let api = state.api else { return }
        let id = monitorId
        let d = Parallel { try await api.monitor(id: id) }
        let r = Parallel { try await api.series24h(monitorId: id) }
        let w = Parallel { try await api.seriesHourly(monitorId: id, range: "7d") }
        let i = Parallel { try await api.monitorIncidents(monitorId: id) }
        defer { r.cancel(); w.cancel(); i.cancel() }
        do {
            let det = try await d.value
            // Seri ve olaylar eski panelde ya da yetkisizse boş kalır; ekran düşmez.
            let (rr, ww, ii) = (try? await r.value, try? await w.value, try? await i.value)
            detail = det
            raw = rr ?? []
            week = ww
            incidents = Array((ii ?? []).prefix(5))
            failed = false
        } catch {
            if detail == nil { failed = true }
        }
        if range == .d30 { await loadMonth() }
    }

    private func loadMonth() async {
        guard month == nil, let api = state.api else { return }
        month = try? await api.seriesHourly(monitorId: monitorId, range: "30d")
    }

    // MARK: Görünüm

    @ViewBuilder
    private func content(_ d: MonitorDetail) -> some View {
        let m = d.monitor
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 8) {
                TKMark(tone: m.tone, paused: !m.active)
                Text(stateLine(d)).font(.system(size: 15)).foregroundStyle(m.tone == .down ? Theme.down : TK.ink2)
            }
            .accessibilityElement(children: .combine)
            .padding(.top, 6)
            Text(m.name)
                .font(.system(size: 26, weight: .semibold))
                .fixedSize(horizontal: false, vertical: true)
                .padding(.top, 6)
                .accessibilityAddTraits(.isHeader)
            if let t = m.target, !t.isEmpty {
                Text(t).font(.system(size: 15)).foregroundStyle(TK.ink2).textSelection(.enabled)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.top, 4)
            }

            TKSegmented(items: [(Range.h24, L("range.24h")), (Range.d7, L("range.7d")), (Range.d30, L("range.30d"))],
                        selection: $range)
                .accessibilityLabel(L("monitor.range"))
                .padding(.top, 14)
                .onChange(of: range) { _, r in
                    if r == .d30 { Task { await loadMonth() } }
                }

            chart
                .padding(.top, 10)

            stats(d)
                .padding(.top, 26)

            if let w = week, !w.points.isEmpty {
                sec(L("steps.title"))
                stepsCard(w)
            }

            if !m.locStates.isEmpty {
                sec(L("monitor.locations"))
                locations(m.locStates)
            }

            if !incidents.isEmpty {
                sec(L("monitor.recentIncidents"))
                incidentList
            }
        }
    }

    private func stateLine(_ d: MonitorDetail) -> String {
        let m = d.monitor
        if m.isPaused { return L("monitors.paused") }
        if m.tone == .maintenance { return L("monitors.maintenance") }
        if m.status == MonitorStatus.down {
            if let s = d.openIncidentSince, s > 0 { return L("monitor.downFor", Fmt.duration(state.now - s)) }
            return L("monitors.down")
        }
        if m.status == MonitorStatus.pending { return L("monitor.pending") }
        if let last = incidents.filter({ !$0.isOpen && $0.kind == "monitor" }).map(\.resolvedAt).max() {
            return L("monitor.upSince", Fmt.duration(state.now - last))
        }
        return L("monitor.up")
    }

    // MARK: Grafik

    private struct Prepared {
        var points: [ResponsePoint]
        var bands: [DownBand]
        var hourly: Bool
    }

    private var prepared: Prepared? {
        switch range {
        case .h24:
            guard !raw.isEmpty else { return nil }
            return Self.binRaw(raw, now: state.now)
        case .d7:
            guard let w = week, !w.points.isEmpty else { return nil }
            return Self.binHourly(w.points, group: 1)
        case .d30:
            guard let m = month, !m.points.isEmpty else { return nil }
            return Self.binHourly(m.points, group: 4)
        }
    }

    /// 24 saatlik ham kontroller 10 dakikalık 144 dilime iner (Charts için nokta sayısı sınırlı kalır).
    private static func binRaw(_ pts: [SeriesPoint], now: Int) -> Prepared {
        let n = 144, step = 600, start = now - n * step
        var sum = Array(repeating: 0, count: n), cnt = Array(repeating: 0, count: n), down = Array(repeating: false, count: n)
        for p in pts {
            let i = (p.t - start) / step
            guard i >= 0, i < n else { continue }
            if p.s == MonitorStatus.down { down[i] = true }
            if let ms = p.p, ms >= 0, p.s == MonitorStatus.up { sum[i] += ms; cnt[i] += 1 }
        }
        var vals = (0..<n).map { cnt[$0] > 0 ? sum[$0] / cnt[$0] : nil }
        // Aralığı 10 dakikadan uzun izleyicide (ör. 15 dk) dilimlerin bir kısmı boş kalır; kesinti olmayan
        // kısa boşluklar (en çok 3 dilim) komşu değerler arasında doğrusal doldurulur, çizgi kesik görünmez.
        var i = 0
        while i < n {
            guard vals[i] == nil, !down[i], i > 0, let a = vals[i - 1] else { i += 1; continue }
            var j = i
            while j < n && vals[j] == nil && !down[j] { j += 1 }
            if j < n, j - i <= 3, let b = vals[j] {
                for k in i..<j { vals[k] = a + (b - a) * (k - i + 1) / (j - i + 1) }
            }
            i = j + 1
        }
        return assemble(vals: vals, down: down, start: start, step: step, hourly: true)
    }

    /// Saatlik kovalar; group > 1 ise kovalar birleştirilir (30 gün: 4 saatlik).
    private static func binHourly(_ b: [HourBucket], group: Int) -> Prepared {
        guard let first = b.first else { return Prepared(points: [], bands: [], hourly: false) }
        let step = 3600 * group
        let n = (b.count + group - 1) / group
        var sum = Array(repeating: 0, count: n), cnt = Array(repeating: 0, count: n), down = Array(repeating: false, count: n)
        for x in b {
            let i = min(n - 1, max(0, (x.t - first.t) / step))
            if x.down > 0 { down[i] = true }
            if x.ping >= 0 { sum[i] += x.ping; cnt[i] += 1 }
        }
        let vals = (0..<n).map { cnt[$0] > 0 ? sum[$0] / cnt[$0] : nil }
        return assemble(vals: vals, down: down, start: first.t, step: step, hourly: false)
    }

    private static func assemble(vals: [Int?], down: [Bool], start: Int, step: Int, hourly: Bool) -> Prepared {
        var pts: [ResponsePoint] = [], bands: [DownBand] = []
        var seg = 0, prevNil = true
        for (i, v) in vals.enumerated() {
            if v == nil { if !prevNil { seg += 1 }; prevNil = true } else { prevNil = false }
            let date = Date(timeIntervalSince1970: TimeInterval(start + i * step + step / 2))
            pts.append(ResponsePoint(id: i, date: date, ms: v, down: down[i], segment: seg))
        }
        var i = 0
        while i < down.count {
            guard down[i] else { i += 1; continue }
            var j = i
            while j + 1 < down.count && down[j + 1] { j += 1 }
            bands.append(DownBand(id: i, start: Date(timeIntervalSince1970: TimeInterval(start + i * step)),
                                  end: Date(timeIntervalSince1970: TimeInterval(start + (j + 1) * step))))
            i = j + 1
        }
        return Prepared(points: pts, bands: bands, hourly: hourly)
    }

    @ViewBuilder
    /// .sec h3: 20 pt yarı kalın, üstte 26, altta 8.
    private func sec(_ t: String) -> some View {
        Text(t).font(TK.secFont).padding(.top, 26).padding(.bottom, 8).accessibilityAddTraits(.isHeader)
    }

    @ViewBuilder
    private var chart: some View {
        if let p = prepared {
            let p95 = week?.p95.flatMap { $0 > 0 ? $0 : nil }
            ResponseChart(points: p.points, bands: p.bands, p95: p95,
                          p95Label: p95.map { L("chart.p95", ResponseChart.msLabel($0)) },
                          hourly: p.hourly, accessibilityText: chartSentence(p, p95: p95),
                          height: 202,
                          now: state.account?.demo == true ? Date(timeIntervalSince1970: TimeInterval(DemoAPI.defaultNow)) : .now,
                          initialSelection: state.account?.demo == true ? Self.peak(p.points) : nil)
                .id(range)
        } else if range == .d30 && month == nil {
            ProgressView().frame(maxWidth: .infinity).frame(height: 202)
        } else {
            Text(L("monitor.noData")).font(.subheadline).foregroundStyle(.secondary)
                .frame(maxWidth: .infinity).frame(height: 202)
        }
    }

    /// Örnek panelde taslaktaki gibi en yüksek nokta seçili açılır.
    private static func peak(_ pts: [ResponsePoint]) -> Int? {
        pts.indices.filter { pts[$0].ms != nil }.max { (pts[$0].ms ?? 0) < (pts[$1].ms ?? 0) }
    }

    private func chartSentence(_ p: Prepared, p95: Int?) -> String {
        let vals = p.points.compactMap(\.ms)
        guard let lo = vals.min(), let hi = vals.max() else { return L("row.a11y.nodata") }
        var s = L("chart.a11y", lo, hi, p.bands.count)
        if let p95 { s += " " + L("chart.a11y.p95", p95) }
        return s
    }

    // MARK: Sayılar

    private func median(_ pts: [SeriesPoint]) -> Int? {
        let v = pts.filter { $0.s == MonitorStatus.up }.compactMap(\.p).filter { $0 >= 0 }.sorted()
        guard !v.isEmpty else { return nil }
        return v[v.count / 2]
    }

    private func stats(_ d: MonitorDetail) -> some View {
        let med = median(raw) ?? d.avgPing24h
        return Grid(alignment: .leading, horizontalSpacing: 12, verticalSpacing: 14) {
            GridRow {
                stat(Fmt.pct(d.uptime24h), L("range.24h"))
                stat(Fmt.pct(d.uptime7d), L("range.7d"))
            }
            GridRow {
                stat(Fmt.pct(d.uptime30d), L("range.30d"))
                stat(med.map { ResponseChart.msLabel($0) } ?? "-", L("monitor.median"))
            }
        }
    }

    private func stat(_ value: String, _ label: String) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(value).font(.system(size: 22, weight: .semibold)).monospacedDigit()
                .lineLimit(1).minimumScaleFactor(0.7)
            Text(label).font(.system(size: 13)).foregroundStyle(TK.ink2).lineLimit(2)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .combine)
    }

    // MARK: Durum basamağı

    /// 7 günün saatlik kovaları 3 saatlik 56 dilime iner: kesik (hiç başarılı yok), kesintili, sorunsuz.
    private func stepsCard(_ w: HourlySeries) -> some View {
        let group = 3
        var slots: [StepSlot] = []
        let pts = w.points
        var k = 0
        while k < pts.count {
            let chunk = pts[k..<min(k + group, pts.count)]
            var level = -1
            for b in chunk {
                let l: Int
                if b.up == 0 && b.down == 0 { l = -1 } else if b.up == 0 { l = 2 } else if b.down > 0 { l = 1 } else { l = 0 }
                level = max(level, l)
            }
            let s = chunk.first!.t
            slots.append(StepSlot(id: k, start: Date(timeIntervalSince1970: TimeInterval(s)),
                                  end: Date(timeIntervalSince1970: TimeInterval(s + group * 3600)), level: level))
            k += group
        }
        let partial = slots.filter { $0.level == 1 }.count, down = slots.filter { $0.level == 2 }.count
        let first = pts.first.map { Date(timeIntervalSince1970: TimeInterval($0.t)) } ?? .now
        return VStack(alignment: .leading, spacing: 6) {
            StatusSteps(slots: slots, accessibilityText: L("steps.a11y", partial * group, down * group))
            HStack {
                Text(first.formatted(.dateTime.day().month(.abbreviated)))
                Spacer()
                Text(L("day.today").lowercased())
            }
            .font(.system(size: 11)).foregroundStyle(TK.ink2)
            .padding(.leading, StatusSteps.labelColumn)
            .accessibilityHidden(true)
        }
        .padding(.horizontal, 16).padding(.vertical, 14)
        .background(TK.surface, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
    }

    // MARK: Konumlar

    private func locations(_ locs: [LocationDot]) -> some View {
        let top = max(locs.compactMap(\.pingMs).max() ?? 1, 1)
        let scale = Double(top) * 1.03
        return VStack(spacing: 0) {
            ForEach(Array(locs.enumerated()), id: \.offset) { i, l in
                if i > 0 { TKSep(leading: 40) }
                let down = l.status == "down"
                VStack(alignment: .leading, spacing: 6) {
                    HStack(spacing: 10) {
                        TKMark(tone: down ? .down : (l.status == "up" ? .ok : .maintenance))
                        Text(l.name).font(.body).lineLimit(1)
                        Spacer(minLength: 8)
                        Text(down ? L("monitors.down") : (l.pingMs.map { L("monitors.ms", $0) } ?? "-"))
                            .font(.system(size: 15)).monospacedDigit()
                            .foregroundStyle(down ? Theme.down : TK.ink2)
                    }
                    .frame(minHeight: 24)
                    if let ms = l.pingMs, ms >= 0, !down {
                        FillMeter(pct: Double(ms) / scale * 100,
                                  accessibilityText: L("monitor.loc.a11y", l.name, ms))
                            .padding(.leading, 24)
                    }
                }
                .padding(.horizontal, 16)
                .padding(.top, 11).padding(.bottom, 10)
                .accessibilityElement(children: .combine)
            }
        }
        .background(TK.surface, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
    }

    // MARK: Son olaylar

    private var incidentList: some View {
        VStack(spacing: 0) {
            ForEach(Array(incidents.enumerated()), id: \.element.id) { i, inc in
                if i > 0 { TKSep(leading: 40) }
                NavigationLink(value: inc.id) {
                    VStack(alignment: .leading, spacing: 6) {
                        HStack(spacing: 10) {
                            TKMark(tone: inc.kind == "monitor" ? .down : .degraded)
                            Text(inc.cause ?? inc.title ?? inc.displayName).font(.body).lineLimit(1)
                            Spacer(minLength: 8)
                            Text(Fmt.duration(inc.duration(now: state.now)))
                                .font(.system(size: 15)).monospacedDigit()
                                .foregroundStyle(inc.isOpen ? Theme.down : TK.ink2)
                        }
                        .frame(minHeight: 24)
                        Text(Fmt.dayTitle(inc.startedAt, now: state.now) + " " + Fmt.time(inc.startedAt))
                            .font(.system(size: 13)).foregroundStyle(TK.ink2)
                            .padding(.leading, 24)
                    }
                    .padding(.horizontal, 16)
                    .padding(.top, 11).padding(.bottom, 10)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityElement(children: .combine)
            }
        }
        .background(TK.surface, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
    }
}
