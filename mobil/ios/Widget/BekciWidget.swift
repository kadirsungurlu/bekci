import SwiftUI
import WidgetKit

// Widget eklentisi: tek istek GET /api/mobile/home; belirteç Keychain ortak grubundan, panel adresi App Group'tan.
// Zaman çizelgesi 15 dakikada bir; uygulama veri yenileyince WidgetCenter.reloadAllTimelines ile hemen.

@main
struct BekciWidgets: WidgetBundle {
    var body: some Widget {
        WatchWidget()
        IncidentLiveActivity()
    }
}

struct WatchWidget: Widget {
    var body: some WidgetConfiguration {
        StaticConfiguration(kind: "BekciWatch", provider: WatchProvider()) { entry in
            WatchEntryView(entry: entry)
        }
        .configurationDisplayName(L("widget.name"))
        .description(L("widget.desc"))
        .supportedFamilies([.systemSmall, .systemMedium, .accessoryCircular, .accessoryRectangular, .accessoryInline])
    }
}

struct WatchEntry: TimelineEntry {
    let date: Date
    let content: WidgetContent
}

struct WatchProvider: TimelineProvider {
    func placeholder(in context: Context) -> WatchEntry {
        WatchEntry(date: Date(), content: .data(.sample))
    }

    func getSnapshot(in context: Context, completion: @escaping (WatchEntry) -> Void) {
        if context.isPreview, SharedStore.snapshot == nil {
            completion(placeholder(in: context))
            return
        }
        Task { completion(WatchEntry(date: Date(), content: await WidgetLoader.load())) }
    }

    func getTimeline(in context: Context, completion: @escaping (Timeline<WatchEntry>) -> Void) {
        Task {
            let content = await WidgetLoader.load()
            let now = Date()
            completion(Timeline(entries: [WatchEntry(date: now, content: content)],
                                policy: .after(now.addingTimeInterval(15 * 60))))
        }
    }
}

enum WidgetLoader {
    static func load() async -> WidgetContent {
        guard let acc = SharedStore.account else { return .signedOut }
        if acc.demo { return SharedStore.snapshot.map { .data($0) } ?? .empty }
        guard let url = URL(string: acc.address), let token = Keychain.get(acc.address) else { return .signedOut }
        do {
            let snap = WidgetSnapshot(home: try await BekciClient(baseURL: url, token: token).home())
            SharedStore.snapshot = snap
            return .data(snap)
        } catch BekciError.unauthorized {
            return .signedOut
        } catch {
            // Ağ yoksa son özet gösterilir; sistem 15 dk sonra yeniden dener.
            return SharedStore.snapshot.map { .data($0) } ?? .empty
        }
    }
}

struct WatchEntryView: View {
    var entry: WatchEntry
    @Environment(\.widgetFamily) private var family

    private var isAccessory: Bool {
        family == .accessoryCircular || family == .accessoryRectangular || family == .accessoryInline
    }

    var body: some View {
        // İzleyici/sunucu adları kilit ekranında gizlenir (güvenlik 3/3 D9).
        WidgetBody(content: entry.content, family: family, now: Int(entry.date.timeIntervalSince1970))
            .privacySensitive()
            .containerBackground(for: .widget) {
                if isAccessory { Color.clear } else { Theme.surface }
            }
    }
}
