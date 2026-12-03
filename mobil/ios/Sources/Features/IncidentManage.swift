import SwiftUI

// Elle olay yönetimi (536, MOBIL-TASARIM-2 3.1 Olaylar): aç, düzenle, güncelleme yaz, kapat, sil.
// Panel uçları: POST /api/incidents, PUT/DELETE /api/incidents/{id}, POST /api/incidents/{id}/updates.
// Görünürlük: features.manual_incident + yönetim düzeyi (canManage); eski panelde düğmeler hiç çıkmaz.

extension AppState {
    /// Elle olay yönetimi açık mı (panel biliyor ve cihaz yönetim düzeyinde).
    var canManageIncidents: Bool { features?.manualIncident == true && canManage }

    /// Hata metni döner (nil: başarılı).
    func createIncident(_ body: ManualIncidentBody) async -> (Incident?, String?) {
        guard let api else { return (nil, L("err.network")) }
        do {
            let inc = try await api.createIncident(body)
            await refresh()
            return (inc, nil)
        } catch { return (nil, Self.errorText(error)) }
    }

    func editIncident(_ id: Int, _ body: ManualIncidentBody) async -> String? {
        guard let api else { return L("err.network") }
        do { _ = try await api.updateIncident(id: id, body) } catch { return Self.errorText(error) }
        await refresh()
        return nil
    }

    func postIncidentUpdate(_ id: Int, state: String, body: String) async -> String? {
        guard let api else { return L("err.network") }
        do { try await api.addIncidentUpdate(id: id, state: state, body: body) } catch { return Self.errorText(error) }
        await refresh()
        return nil
    }

    /// Silme onayı (ConfirmSheet, imzalı DELETE). Bitince onDone çağrılır.
    func confirmDeleteIncident(_ inc: Incident, onDone: @escaping @MainActor () -> Void) {
        confirming = ConfirmRequest(title: L("mi.delete.title", inc.displayName), detail: L("mi.delete.detail"),
                                    verb: L("confirm.verb.delete"), destructive: true) { [weak self] signer in
            guard let self, let api = self.api else { throw BekciError.transport("") }
            try await api.deleteIncident(id: inc.id, signer: signer)
            await self.refresh()
            onDone()
        }
    }

    func statusPageList() async -> [StatusPageBrief] {
        guard let api else { return [] }
        return (try? await api.statusPages()) ?? []
    }
}

enum IncidentText {
    /// Panel önemi uygulamada etki olarak: critical kesinti, major kısmi kesinti, minor bilgi.
    static func impact(_ sev: String?) -> String { L("mi.impact." + (sev ?? "major")) }
    static func state(_ s: String) -> String { L("mi.state." + s) }

    static func impactTone(_ sev: String?) -> Tone {
        switch sev {
        case "critical": return .down
        case "minor": return .maintenance
        default: return .degraded
        }
    }
}

// MARK: Olay aç / düzenle

struct IncidentFormSheet: View {
    @Environment(AppState.self) private var state
    @Environment(\.dismiss) private var dismiss
    /// nil: yeni olay. Düzenlemede yalnız başlık, etki ve izleyiciler değişir (panel PUT).
    var editing: Incident? = nil
    var editingAffected: [Int] = []
    var onCreated: ((Int) -> Void)? = nil

    @State private var title = ""
    @State private var severity = "major"
    @State private var monitorIds: Set<Int> = []
    @State private var phase = "investigating"
    @State private var text = ""
    @State private var pages: [StatusPageBrief] = []
    @State private var pageId: Int?
    @State private var pagesLoaded = false
    @State private var busy = false
    @State private var error: String?

    private var isEdit: Bool { editing != nil }
    private var trimmedTitle: String { title.trimmingCharacters(in: .whitespacesAndNewlines) }
    private var canSave: Bool { !trimmedTitle.isEmpty && !busy && (isEdit || pageId != nil) }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField(L("mi.field.title"), text: $title, axis: .vertical)
                        .lineLimit(1...3)
                        .accessibilityLabel(L("mi.field.title"))
                } header: { header(L("mi.sec.what")) }

                Section {
                    Picker(L("mi.field.impact"), selection: $severity) {
                        ForEach(ManualIncidentBody.severities, id: \.self) { s in
                            Text(IncidentText.impact(s)).tag(s)
                        }
                    }
                    .pickerStyle(.segmented)
                    .listRowBackground(Color.clear)
                    .listRowInsets(EdgeInsets())
                } header: { header(L("mi.sec.impact")) } footer: { Text(L("mi.impact.hint." + severity)) }

                Section {
                    if state.monitors.isEmpty {
                        Text(L("mi.monitors.none")).foregroundStyle(.secondary)
                    }
                    ForEach(state.monitors) { m in
                        Button { toggle(m.id) } label: {
                            HStack(spacing: 12) {
                                Image(systemName: monitorIds.contains(m.id) ? "checkmark.circle.fill" : "circle")
                                    .foregroundStyle(monitorIds.contains(m.id) ? Theme.ink : .secondary)
                                    .accessibilityHidden(true)
                                Text(m.name).foregroundStyle(Theme.ink).lineLimit(1)
                                Spacer(minLength: 8)
                                if let t = m.type { Text(t.uppercased()).font(.footnote).foregroundStyle(.secondary) }
                            }
                        }
                        .accessibilityAddTraits(monitorIds.contains(m.id) ? .isSelected : [])
                    }
                } header: { header(L("mi.sec.monitors")) } footer: { Text(L("mi.monitors.hint")) }

                if !isEdit {
                    Section {
                        Picker(L("mi.field.phase"), selection: $phase) {
                            ForEach(IncidentUpdate.states, id: \.self) { Text(IncidentText.state($0)).tag($0) }
                        }
                        TextField(L("mi.field.firstUpdate"), text: $text, axis: .vertical)
                            .lineLimit(3...8)
                    } header: { header(L("mi.sec.first")) }

                    // Panelde elle olay her zaman bir durum sayfasına bağlıdır (page_id zorunlu):
                    // "yayınlama" seçimi sayfa seçimidir, kapatma anahtarı yoktur.
                    Section {
                        if pages.isEmpty {
                            Text(pagesLoaded ? L("mi.pages.none") : L("mi.pages.loading")).foregroundStyle(.secondary)
                        } else {
                            Picker(L("mi.field.page"), selection: $pageId) {
                                ForEach(pages) { Text($0.title).tag(Optional($0.id)) }
                            }
                        }
                    } header: { header(L("mi.sec.announce")) } footer: { Text(L("mi.publish.hint")) }
                }

                if let error {
                    Section { Text(error).font(.subheadline).foregroundStyle(Theme.down) }
                }
            }
            .scrollContentBackground(.hidden)
            .background(Theme.background)
            .navigationTitle(isEdit ? L("mi.edit") : L("incidents.new"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common.cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    if busy { ProgressView() } else {
                        Button(isEdit ? L("mi.save") : L("mi.open")) { save() }
                            .fontWeight(.semibold)
                            .disabled(!canSave)
                    }
                }
            }
            .task { await prepare() }
        }
        .interactiveDismissDisabled(busy)
    }

    private func header(_ t: String) -> some View {
        Text(t).font(.footnote).textCase(nil).foregroundStyle(.secondary)
    }

    private func toggle(_ id: Int) {
        if monitorIds.contains(id) { monitorIds.remove(id) } else { monitorIds.insert(id) }
    }

    private func prepare() async {
        if let e = editing, !pagesLoaded {
            title = e.title ?? e.displayName
            severity = e.severity ?? "major"
            monitorIds = Set(editingAffected)
            pageId = e.pageId
        }
        if state.monitors.isEmpty { await state.refresh() }
        guard !isEdit, !pagesLoaded else { pagesLoaded = true; return }
        pages = await state.statusPageList()
        if pageId == nil { pageId = pages.first?.id }
        pagesLoaded = true
    }

    private func save() {
        busy = true
        error = nil
        let body = ManualIncidentBody(pageId: editing?.pageId ?? pageId ?? 0, title: trimmedTitle, severity: severity,
                                      monitorIds: monitorIds.sorted(), state: phase,
                                      body: text.trimmingCharacters(in: .whitespacesAndNewlines))
        Task {
            if let e = editing {
                error = await state.editIncident(e.id, body)
                busy = false
                if error == nil { dismiss() }
            } else {
                let (inc, err) = await state.createIncident(body)
                busy = false
                error = err
                if let inc { dismiss(); onCreated?(inc.id) }
            }
        }
    }
}

// MARK: Güncelleme yaz / kapat

struct IncidentUpdateSheet: View {
    @Environment(AppState.self) private var state
    @Environment(\.dismiss) private var dismiss
    let incident: Incident
    /// "resolved": Kapat düğmesinden gelir.
    var initialState: String = "investigating"
    var onDone: (() -> Void)? = nil

    @State private var phase = "investigating"
    @State private var text = ""
    @State private var busy = false
    @State private var error: String?
    @State private var ready = false

    private var trimmed: String { text.trimmingCharacters(in: .whitespacesAndNewlines) }
    // Boş metin yalnız "çözüldü" aşamasında gönderilir (olayı kapatmak için).
    private var canSave: Bool { !busy && (!trimmed.isEmpty || phase == "resolved") }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    Picker(L("mi.field.phase"), selection: $phase) {
                        ForEach(IncidentUpdate.states, id: \.self) { Text(IncidentText.state($0)).tag($0) }
                    }
                    .pickerStyle(.segmented)
                    .listRowBackground(Color.clear)
                    .listRowInsets(EdgeInsets())
                } header: { header(L("mi.sec.phase")) } footer: {
                    Text(incident.isManual ? L("mi.phase.hintManual") : L("mi.phase.hintAuto"))
                }
                Section {
                    TextField(L("mi.field.update"), text: $text, axis: .vertical)
                        .lineLimit(4...10)
                } header: { header(L("mi.sec.text")) } footer: {
                    if let p = incident.pageTitle, !p.isEmpty { Text(L("mi.update.page", p)) }
                }
                if let error {
                    Section { Text(error).font(.subheadline).foregroundStyle(Theme.down) }
                }
            }
            .scrollContentBackground(.hidden)
            .background(Theme.background)
            .navigationTitle(phase == "resolved" && incident.isOpen ? L("mi.close") : L("mi.update"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common.cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    if busy { ProgressView() } else {
                        Button(L("mi.post")) { save() }.fontWeight(.semibold).disabled(!canSave)
                    }
                }
            }
            .onAppear {
                guard !ready else { return }
                ready = true
                phase = initialState
                if initialState == "resolved" && text.isEmpty { text = L("mi.close.defaultText") }
            }
        }
        .presentationDetents([.medium, .large])
        .interactiveDismissDisabled(busy)
    }

    private func header(_ t: String) -> some View {
        Text(t).font(.footnote).textCase(nil).foregroundStyle(.secondary)
    }

    private func save() {
        busy = true
        error = nil
        Task {
            error = await state.postIncidentUpdate(incident.id, state: phase, body: trimmed)
            busy = false
            if error == nil { dismiss(); onDone?() }
        }
    }
}

// MARK: Ayrıntı bölümleri

/// Elle olayın etki, sayfa ve izleyici satırı.
struct ManualIncidentInfo: View {
    let incident: Incident
    let affected: [AffectedMonitor]

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            row(L("mi.field.impact")) {
                HStack(spacing: 6) {
                    StatusMark(tone: IncidentText.impactTone(incident.severity))
                    Text(IncidentText.impact(incident.severity))
                }
            }
            if let p = incident.pageTitle, !p.isEmpty {
                Divider().padding(.leading, 14)
                row(L("mi.field.page")) { Text(p) }
            }
            if !affected.isEmpty {
                Divider().padding(.leading, 14)
                row(L("mi.sec.monitors")) { Text(affected.map(\.name).joined(separator: ", ")).multilineTextAlignment(.trailing) }
            }
            if let by = incident.createdBy, !by.isEmpty {
                Divider().padding(.leading, 14)
                row(L("mi.createdBy")) { Text(by) }
            }
        }
        .background(Theme.surface, in: RoundedRectangle(cornerRadius: 12))
    }

    private func row<V: View>(_ label: String, @ViewBuilder _ value: () -> V) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 12) {
            Text(label).foregroundStyle(.secondary)
            Spacer(minLength: 8)
            value().foregroundStyle(Theme.ink)
        }
        .font(.body)
        .padding(.horizontal, 14).padding(.vertical, 11)
        .accessibilityElement(children: .combine)
    }
}

/// Durum güncellemeleri (yeniden eskiye).
struct IncidentUpdatesList: View {
    let updates: [IncidentUpdate]

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(L("mi.updates"))
            if updates.isEmpty {
                Text(L("mi.updates.empty")).font(.subheadline).foregroundStyle(.secondary)
            }
            ForEach(updates) { u in
                VStack(alignment: .leading, spacing: 3) {
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        Text(IncidentText.state(u.state)).font(.subheadline.weight(.semibold))
                            .foregroundStyle(Theme.ink)
                        Spacer(minLength: 6)
                        Text(Fmt.time(u.time)).font(.footnote.monospacedDigit()).foregroundStyle(.secondary)
                    }
                    if !u.body.isEmpty {
                        Text(u.body).font(.subheadline).foregroundStyle(.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    if let n = u.username, !n.isEmpty {
                        Text(n).font(.footnote).foregroundStyle(.tertiary)
                    }
                }
                .padding(.horizontal, 14).padding(.vertical, 11)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Theme.surface, in: RoundedRectangle(cornerRadius: 12))
                .accessibilityElement(children: .combine)
            }
        }
    }
}
