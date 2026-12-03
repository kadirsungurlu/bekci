import SafariServices
import SwiftUI

/// Daha fazla > Durum sayfaları (MOBIL-TASARIM-2 3.1): liste (ad, adres, izleyici sayısı, son durum), Safari'de aç,
/// sayfa > Duyurular. Yönetim düzeyinde (features.mobile_manage). Sayfa tasarımı uygulamada yok (3.2): not gösterilir.
struct StatusPagesListView: View {
    @Environment(AppState.self) private var state
    @State private var pages: [StatusPageRow]?
    @State private var failed = false
    @State private var safari: SafariTarget?

    private var papi: StatusPagesAPI? { state.api as? StatusPagesAPI }
    private var address: String { state.account?.demo == true ? "https://panel.kadir.app" : (state.account?.address ?? "") }

    var body: some View {
        List {
            if let pages {
                if pages.isEmpty {
                    Section { Text(L("pages.empty")).font(.body).foregroundStyle(.secondary) }
                } else {
                    Section {
                        ForEach(pages) { p in
                            NavigationLink {
                                StatusPageDetailView(page: p, address: address)
                            } label: {
                                StatusPageRowView(page: p, address: address)
                            }
                            .swipeActions(edge: .leading) {
                                if let u = p.publicURL(panel: address) {
                                    Button(L("pages.open")) { safari = SafariTarget(url: u) }.tint(Theme.maintenance)
                                }
                            }
                            .contextMenu {
                                if let u = p.publicURL(panel: address) {
                                    Button { safari = SafariTarget(url: u) } label: { Label(L("pages.open"), systemImage: "safari") }
                                }
                            }
                        }
                    }
                }
            } else if failed {
                Section { Text(L("err.network")).foregroundStyle(.secondary) }
            } else {
                Section { HStack { Spacer(); ProgressView(); Spacer() } }
            }
            Section { EmptyView() } footer: { Text(L("pages.designNote")) }
        }
        .listStyle(.insetGrouped)
        .scrollContentBackground(.hidden)
        .background(Theme.background)
        .navigationTitle(L("more.pages"))
        .navigationBarTitleDisplayMode(.inline)
        .refreshable { await load() }
        .task { await load() }
        .sheet(item: $safari) { t in SafariView(url: t.url).ignoresSafeArea() }
    }

    private func load() async {
        guard let papi else { failed = true; return }
        do {
            pages = try await papi.statusPageRows()
            failed = false
        } catch {
            if pages == nil { failed = true }
        }
    }
}

struct SafariTarget: Identifiable {
    let url: URL
    var id: String { url.absoluteString }
}

/// SFSafariViewController: herkese açık durum sayfası uygulamadan çıkmadan açılır.
struct SafariView: UIViewControllerRepresentable {
    var url: URL
    func makeUIViewController(context: Context) -> SFSafariViewController { SFSafariViewController(url: url) }
    func updateUIViewController(_ vc: SFSafariViewController, context: Context) {}
}

enum PageTone {
    static func color(_ status: String?) -> Color {
        switch status {
        case "up": return Theme.ok
        case "partial": return Theme.degraded
        case "down": return Theme.down
        default: return Theme.maintenance
        }
    }

    static func text(_ status: String?) -> String {
        switch status {
        case "up": return L("pages.status.up")
        case "partial": return L("pages.status.partial")
        case "down": return L("pages.status.down")
        default: return L("pages.status.unknown")
        }
    }
}

struct StatusPageRowView: View {
    var page: StatusPageRow
    var address: String

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 10) {
            Circle().fill(PageTone.color(page.summary?.status)).frame(width: 10, height: 10)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 3) {
                Text(page.title).font(.body).foregroundStyle(Theme.ink)
                Text(page.displayAddress(panel: address)).font(.footnote).foregroundStyle(.secondary).lineLimit(1)
                HStack(spacing: 6) {
                    Text(PageTone.text(page.summary?.status))
                    Text(L("pages.monitors", page.monitorCount))
                    if page.published == false { Text(L("pages.unpublished")) }
                    if page.hasPassword == true { Image(systemName: "lock.fill").accessibilityLabel(L("pages.password")) }
                }
                .font(.footnote)
                .foregroundStyle(.secondary)
            }
        }
        .padding(.vertical, 2)
        .accessibilityElement(children: .combine)
    }
}

// MARK: Sayfa > Duyurular

struct StatusPageDetailView: View {
    @Environment(AppState.self) private var state
    var page: StatusPageRow
    var address: String
    @State private var items: [Announcement]?
    @State private var failed = false
    @State private var form: AnnFormRequest?
    @State private var pendingDelete: Announcement?
    @State private var safari: SafariTarget?

    private var papi: StatusPagesAPI? { state.api as? StatusPagesAPI }

    var body: some View {
        List {
            Section {
                VStack(alignment: .leading, spacing: 6) {
                    HStack(spacing: 8) {
                        Circle().fill(PageTone.color(page.summary?.status)).frame(width: 10, height: 10).accessibilityHidden(true)
                        Text(PageTone.text(page.summary?.status)).font(.subheadline.weight(.semibold))
                        Text(L("pages.monitors", page.monitorCount)).font(.subheadline).foregroundStyle(.secondary)
                    }
                    .accessibilityElement(children: .combine)
                    Text(page.displayAddress(panel: address)).font(.footnote).foregroundStyle(.secondary)
                }
                if let u = page.publicURL(panel: address) {
                    Button { safari = SafariTarget(url: u) } label: { Label(L("pages.open"), systemImage: "safari") }
                        .accessibilityIdentifier("pages.open")
                }
            }
            if let items {
                let now = state.now
                if items.isEmpty {
                    Section(L("ann.title")) { Text(L("ann.empty")).font(.body).foregroundStyle(.secondary) }
                }
                group(L("ann.state.live"), items.filter { $0.phase(now: now) == "live" }.sorted { $0.startsAt > $1.startsAt })
                group(L("ann.state.scheduled"), items.filter { $0.phase(now: now) == "scheduled" }.sorted { $0.startsAt < $1.startsAt })
                group(L("ann.state.ended"), Array(items.filter { $0.phase(now: now) == "ended" }.sorted { $0.endsAt > $1.endsAt }.prefix(10)))
            } else if failed {
                Section { Text(L("err.network")).foregroundStyle(.secondary) }
            } else {
                Section { HStack { Spacer(); ProgressView(); Spacer() } }
            }
            Section { EmptyView() } footer: { Text(L("pages.designNote")) }
        }
        .listStyle(.insetGrouped)
        .scrollContentBackground(.hidden)
        .background(Theme.background)
        .navigationTitle(page.title)
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .primaryAction) {
                Button { form = AnnFormRequest(existing: nil) } label: { Image(systemName: "plus") }
                    .accessibilityLabel(L("ann.add"))
                    .accessibilityIdentifier("ann.add")
            }
        }
        .refreshable { await load() }
        .task { await load() }
        .sheet(item: $form, onDismiss: askDelete) { r in
            AnnouncementFormView(pageId: page.id, existing: r.existing,
                                 onSaved: { await load() },
                                 onDelete: { pendingDelete = r.existing })
        }
        .sheet(item: $safari) { t in SafariView(url: t.url).ignoresSafeArea() }
    }

    @ViewBuilder
    private func group(_ title: String, _ list: [Announcement]) -> some View {
        if !list.isEmpty {
            Section(title) {
                ForEach(list) { a in
                    Button { form = AnnFormRequest(existing: a) } label: { AnnouncementRow(a: a, now: state.now) }
                        .swipeActions {
                            Button(L("ann.delete"), role: .destructive) { confirmDelete(a) }
                        }
                        .contextMenu {
                            Button { form = AnnFormRequest(existing: a) } label: { Label(L("ann.edit"), systemImage: "pencil") }
                            Button(role: .destructive) { confirmDelete(a) } label: { Label(L("ann.delete"), systemImage: "trash") }
                        }
                }
            }
        }
    }

    private func askDelete() {
        guard let a = pendingDelete else { return }
        pendingDelete = nil
        confirmDelete(a)
    }

    private func confirmDelete(_ a: Announcement) {
        guard let papi else { return }
        let id = a.id
        state.confirming = ConfirmRequest(title: L("ann.deleteTitle", a.title), detail: L("ann.deleteDetail", page.title),
                                          verb: L("confirm.verb.delete"), destructive: true) { signer in
            try await papi.deleteAnnouncement(id: id, signer: signer)
            await load()
        }
    }

    private func load() async {
        guard let papi else { failed = true; return }
        do {
            items = try await papi.announcements(pageId: page.id)
            failed = false
        } catch {
            if items == nil { failed = true }
        }
    }
}

struct AnnFormRequest: Identifiable {
    let id = UUID()
    var existing: Announcement?
}

enum AnnSeverity {
    static func label(_ s: String) -> String { L("ann.sev.\(Announcement.severities.contains(s) ? s : "info")") }

    static func color(_ s: String) -> Color {
        switch s {
        case "danger": return Theme.down
        case "warning": return Theme.degraded
        default: return Theme.maintenance
        }
    }
}

struct AnnouncementRow: View {
    var a: Announcement
    var now: Int

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 6) {
                RoundedRectangle(cornerRadius: 2).fill(AnnSeverity.color(a.severity)).frame(width: 4, height: 14)
                    .accessibilityHidden(true)
                Text(AnnSeverity.label(a.severity)).font(.footnote.weight(.semibold)).foregroundStyle(AnnSeverity.color(a.severity))
            }
            Text(a.title).font(.body).foregroundStyle(Theme.ink).multilineTextAlignment(.leading)
            if !a.body.isEmpty {
                Text(a.body).font(.subheadline).foregroundStyle(.secondary).lineLimit(2).multilineTextAlignment(.leading)
            }
            Text(range).font(.footnote).foregroundStyle(.secondary)
        }
        .padding(.vertical, 2)
        .accessibilityElement(children: .combine)
    }

    private var range: String {
        let tz = TimeZone.current
        let s = MaintTime.dayTime(a.startsAt, tz: tz, now: now)
        let e = a.endsAt > 0 ? MaintTime.dayTime(a.endsAt, tz: tz, now: now) : L("ann.indefinite")
        return "\(s) - \(e)"
    }
}

// MARK: Duyuru formu

/// Duyuru ekle / düzenle: başlık, metin, tür, başlangıç (hemen ya da seçilen), bitiş (süresiz ya da seçilen).
struct AnnouncementFormView: View {
    @Environment(AppState.self) private var state
    @Environment(\.dismiss) private var dismiss
    var pageId: Int
    var existing: Announcement?
    var onSaved: () async -> Void
    var onDelete: () -> Void

    @State private var title = ""
    @State private var text = ""
    @State private var severity = "info"
    @State private var startNow = true
    @State private var start = Date()
    @State private var hasEnd = false
    @State private var end = Date().addingTimeInterval(3600)
    @State private var busy = false
    @State private var error: String?
    @State private var loaded = false

    private var papi: StatusPagesAPI? { state.api as? StatusPagesAPI }
    private var trimmedTitle: String { title.trimmingCharacters(in: .whitespacesAndNewlines) }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField(L("ann.titlePlaceholder"), text: $title)
                        .font(.body)
                        .accessibilityLabel(L("ann.fTitle"))
                        .accessibilityIdentifier("ann.title")
                    TextField(L("ann.bodyPlaceholder"), text: $text, axis: .vertical)
                        .lineLimit(3...8)
                        .font(.body)
                        .accessibilityLabel(L("ann.body"))
                }
                Section(L("ann.severity")) {
                    Picker(L("ann.severity"), selection: $severity) {
                        ForEach(Announcement.severities, id: \.self) { s in Text(AnnSeverity.label(s)).tag(s) }
                    }
                    .pickerStyle(.segmented)
                    .labelsHidden()
                }
                Section {
                    if existing == nil {
                        Toggle(L("ann.startNow"), isOn: $startNow.animation())
                    }
                    if existing != nil || !startNow {
                        DatePicker(L("ann.start"), selection: $start)
                    }
                    Toggle(L("ann.hasEnd"), isOn: $hasEnd.animation())
                    if hasEnd {
                        DatePicker(L("ann.end"), selection: $end, in: effectiveStart...)
                    }
                }
                if let error {
                    Section { Text(error).font(.subheadline).foregroundStyle(Theme.down) }
                }
                if existing != nil {
                    Section {
                        Button(L("ann.delete"), role: .destructive) {
                            onDelete()
                            dismiss()
                        }
                    }
                }
            }
            .scrollContentBackground(.hidden)
            .background(Theme.background)
            .navigationTitle(existing == nil ? L("ann.add") : L("ann.edit"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common.cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    if busy { ProgressView() } else {
                        Button(existing == nil ? L("ann.publish") : L("maint.save")) { save() }
                            .disabled(trimmedTitle.isEmpty)
                            .accessibilityIdentifier("ann.save")
                    }
                }
            }
            .disabled(busy)
            .onAppear(perform: setup)
        }
    }

    private var effectiveStart: Date { existing == nil && startNow ? Date() : start }

    private func setup() {
        guard !loaded else { return }
        loaded = true
        guard let a = existing else { return }
        title = a.title; text = a.body; severity = a.severity
        startNow = false
        start = Date(timeIntervalSince1970: TimeInterval(a.startsAt))
        hasEnd = a.endsAt > 0
        if hasEnd { end = Date(timeIntervalSince1970: TimeInterval(a.endsAt)) } else { end = start.addingTimeInterval(3600) }
    }

    private func save() {
        guard let papi else { return }
        let s = existing == nil && startNow ? 0 : Int(start.timeIntervalSince1970) / 60 * 60
        let e = hasEnd ? Int(end.timeIntervalSince1970) / 60 * 60 : 0
        if e > 0 && e <= (s == 0 ? Int(Date().timeIntervalSince1970) : s) {
            error = L("ann.errEnd")
            return
        }
        let input = AnnouncementInput(title: trimmedTitle, body: text.trimmingCharacters(in: .whitespacesAndNewlines),
                                      severity: severity, startsAt: s, endsAt: e)
        busy = true; error = nil
        Task {
            do {
                if let a = existing { try await papi.updateAnnouncement(id: a.id, input) }
                else { try await papi.createAnnouncement(pageId: pageId, input) }
                await onSaved()
                dismiss()
            } catch {
                self.error = AppState.errorText(error)
            }
            busy = false
        }
    }
}
