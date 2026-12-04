import SwiftUI

// Daha fazla > Kontrol noktaları ve Etiketler (541, MOBIL-TASARIM-2 3.1). Yalnız yönetim düzeyinde
// (features.mobile_manage) ve panel uçları biliniyorsa açılır; eski panelde satır yalnız değeri gösterir.
// Nokta ekleme ve belirteç panelde kalır (3.2).

extension AppState {
    var probesTagsAPI: ProbesTagsAPI? { api as? ProbesTagsAPI }
    /// Kontrol noktaları ve matris: admin rolü + yönetim düzeyi.
    var canProbes: Bool { canAdmin && api is ProbesTagsAPI }
    /// Etiket listesi: yönetim düzeyi; yazma ayrıca editor ya da admin rolü.
    var canTags: Bool { canManage && features?.mobileManage == true && api is ProbesTagsAPI }
    var canEditTags: Bool { canTags && (account?.role == "admin" || account?.role == "editor") }
}

// MARK: Kontrol noktaları

struct ProbesListView: View {
    @Environment(AppState.self) private var state
    @State private var probes: [ProbeRow]?
    @State private var failed = false
    @State private var note: String?

    private var outdated: [ProbeRow] { (probes ?? []).filter { $0.canUpdate && $0.update?.requested != true } }

    var body: some View {
        List {
            if let probes {
                Section {
                    ForEach(probes) { p in
                        NavigationLink {
                            ProbeDetailView(probe: p, onChange: { await load() })
                        } label: {
                            ProbeRowView(p: p)
                        }
                        .accessibilityIdentifier("probe.\(p.id)")
                    }
                } footer: {
                    VStack(alignment: .leading, spacing: 6) {
                        if let note { Text(note).foregroundStyle(Theme.ink) }
                        Text(L("probes.panelNote"))
                    }
                }
            } else if failed {
                Section { Text(L("err.network")).foregroundStyle(.secondary) }
            } else {
                Section { HStack { Spacer(); ProgressView(); Spacer() } }
            }
        }
        .listStyle(.insetGrouped)
        .scrollContentBackground(.hidden)
        .background(Theme.background)
        .navigationTitle(L("more.probes"))
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if !outdated.isEmpty {
                ToolbarItem(placement: .topBarTrailing) {
                    Button(L("probes.updateAll")) { askUpdateAll() }
                        .accessibilityIdentifier("probes.updateAll")
                }
            }
        }
        .refreshable { await load() }
        .task { await load() }
    }

    private func load() async {
        guard let api = state.probesTagsAPI else { failed = true; return }
        do {
            probes = try await api.probes()
            failed = false
        } catch {
            if probes == nil { failed = true }
        }
    }

    private func askUpdateAll() {
        guard let api = state.probesTagsAPI else { return }
        let names = outdated.map(\.name).joined(separator: ", ")
        state.confirming = ConfirmRequest(title: L("probes.updateAllTitle", outdated.count),
                                          detail: L("probes.updateAllDetail", names),
                                          verb: L("probes.verbUpdate"), destructive: false) { signer in
            let n = try await api.updateAllProbes(signer: signer)
            note = L("probes.requestedN", n)
            await load()
        }
    }
}

struct ProbeRowView: View {
    var p: ProbeRow

    private var tone: Tone { !p.active ? .idle : (p.online ? .ok : .down) }

    var body: some View {
        HStack(spacing: 12) {
            StatusMark(tone: tone)
            VStack(alignment: .leading, spacing: 2) {
                Text(p.name).font(.body.weight(.medium)).lineLimit(1)
                Text(stateText).font(.caption).foregroundStyle(.secondary).lineLimit(1)
            }
            Spacer(minLength: 8)
            HStack(spacing: 5) {
                if p.outdated {
                    Image(systemName: "exclamationmark.triangle.fill").font(.caption).foregroundStyle(Theme.degraded)
                }
                Text(p.version?.isEmpty == false ? p.version! : "-")
                    .font(.subheadline).monospacedDigit()
                    .foregroundStyle(p.outdated ? Theme.degraded : .secondary)
            }
        }
        .padding(.vertical, 2)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(a11y)
    }

    private var stateText: String {
        let s = !p.active ? L("probes.inactive") : (p.online ? L("probes.online") : L("probes.offline"))
        guard let r = p.regionText else { return s }
        return L("probes.stateRegion", s, r)
    }

    private var a11y: String {
        var parts = [p.name, stateText, L("probes.versionA11y", p.version ?? "-")]
        if p.outdated { parts.append(L("probes.outdated")) }
        return parts.joined(separator: ", ")
    }
}

struct ProbeDetailView: View {
    @Environment(AppState.self) private var state
    @State var probe: ProbeRow
    var onChange: () async -> Void
    @State private var mesh: MeshMatrix?
    @State private var busy = false
    @State private var error: String?

    var body: some View {
        List {
            Section {
                info(L("probes.status"), !probe.active ? L("probes.inactive") : (probe.online ? L("probes.online") : L("probes.offline")))
                if let t = probe.lastSeenAt, t > 0 {
                    info(L("probes.lastSeen"), L("probes.ago", Fmt.duration(max(0, state.now - t))))
                }
                if let r = probe.regionText { info(L("probes.region"), r) }
                if let ip = probe.lastIp, !ip.isEmpty { info(L("probes.ip"), ip) }
                if let n = probe.monitorCount { info(L("probes.monitors"), "\(n)") }
            }
            Section {
                HStack {
                    Text(L("probes.version"))
                    Spacer(minLength: 8)
                    if probe.outdated {
                        Image(systemName: "exclamationmark.triangle.fill").font(.caption).foregroundStyle(Theme.degraded)
                    }
                    Text(probe.version?.isEmpty == false ? probe.version! : "-").monospacedDigit()
                        .foregroundStyle(probe.outdated ? Theme.degraded : .secondary)
                }
                .accessibilityElement(children: .combine)
                if let p = probe.update?.panel, !p.isEmpty { info(L("probes.panelVersion"), p) }
                if probe.update?.requested == true {
                    Text(L("probes.requested")).foregroundStyle(.secondary)
                } else if probe.canUpdate {
                    Button { Task { await update() } } label: {
                        HStack {
                            Text(L("probes.update"))
                            if busy { Spacer(); ProgressView() }
                        }
                        .frame(minHeight: 44)
                    }
                    .disabled(busy)
                    .accessibilityIdentifier("probe.update")
                }
                if let error { Text(error).font(.footnote).foregroundStyle(Theme.down) }
            } header: {
                Text(L("probes.agent"))
            } footer: {
                if let s = probe.update?.state, !probe.canUpdate, probe.update?.requested != true {
                    Text(Self.stateNote(s, note: probe.update?.note))
                }
            }
            if let mesh {
                let peers = mesh.peers(of: probe.id)
                Section {
                    if mesh.active && !peers.isEmpty {
                        ForEach(peers) { pr in MeshPeerRow(peer: pr, now: state.now) }
                    } else {
                        Text(L("probes.meshOff")).foregroundStyle(.secondary)
                    }
                } header: {
                    Text(L("probes.mesh"))
                } footer: {
                    if mesh.active && !peers.isEmpty { Text(L("probes.meshFooter")) }
                }
            }
        }
        .listStyle(.insetGrouped)
        .scrollContentBackground(.hidden)
        .background(Theme.background)
        .navigationTitle(probe.name)
        .navigationBarTitleDisplayMode(.inline)
        .task { mesh = try? await state.probesTagsAPI?.mesh() }
        .refreshable { mesh = try? await state.probesTagsAPI?.mesh() }
    }

    private func info(_ k: String, _ v: String) -> some View {
        HStack {
            Text(k)
            Spacer(minLength: 8)
            Text(v).foregroundStyle(.secondary).multilineTextAlignment(.trailing)
        }
        .accessibilityElement(children: .combine)
    }

    private func update() async {
        guard let api = state.probesTagsAPI else { return }
        busy = true
        defer { busy = false }
        do {
            probe = try await api.updateProbe(id: probe.id)
            error = nil
            await onChange()
        } catch {
            self.error = AppState.errorText(error)
        }
    }

    /// Güncelleme sunulamayan durumların açıklaması (panel agentupdate.go updateRefusal).
    static func stateNote(_ s: String, note: String?) -> String {
        switch s {
        case "current": return L("probes.st.current")
        case "unsupported": return L("probes.st.unsupported")
        case "unsigned": return L("probes.st.unsigned")
        case "unversioned": return L("probes.st.unversioned")
        case "newer": return L("probes.st.newer")
        case "off": return L("probes.st.off")
        case "readonly": return L("probes.st.readonly")
        default: return note?.isEmpty == false ? note! : L("probes.st.unknown")
        }
    }
}

/// Bağlantı matrisi özeti: bir eşle iki yön. Sağda giden yönün gecikmesi ya da durum.
struct MeshPeerRow: View {
    var peer: MeshMatrix.Peer
    var now: Int

    var body: some View {
        HStack(spacing: 12) {
            StatusMark(tone: peer.tone, scale: 0.85)
            VStack(alignment: .leading, spacing: 2) {
                Text(peer.name).lineLimit(1)
                Text(L("probes.dirs", dir(peer.out), dir(peer.inn))).font(.caption).foregroundStyle(.secondary).lineLimit(2)
            }
            Spacer(minLength: 8)
            Text(trailing).font(.subheadline).monospacedDigit()
                .foregroundStyle(peer.tone == .ok ? Color.secondary : peer.tone.color)
        }
        .padding(.vertical, 2)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(peer.name), \(trailing), \(L("probes.dirs", dir(peer.out), dir(peer.inn)))")
    }

    private var trailing: String {
        switch peer.tone {
        case .ok: return peer.out?.rttMs.map { L("probes.ms", $0) } ?? L("probes.linkUp")
        case .down: return L("probes.linkDown")
        case .degraded: return L("probes.oneWay")
        default: return L("probes.linkUnknown")
        }
    }

    private func dir(_ l: MeshMatrix.Link?) -> String {
        switch l?.state {
        case "up": return L("probes.dirUp")
        case "down":
            if let t = l?.lastOkAt, t > 0 { return L("probes.dirDownSince", Fmt.duration(max(0, now - t))) }
            return L("probes.dirDown")
        default: return L("probes.dirUnknown")
        }
    }
}

// MARK: Etiketler

struct TagsListView: View {
    @Environment(AppState.self) private var state
    @State private var tags: [TagRow]?
    @State private var failed = false
    @State private var editing: TagEdit?

    struct TagEdit: Identifiable {
        var tag: TagRow?
        var id: Int { tag?.id ?? 0 }
    }

    var body: some View {
        List {
            if let tags {
                Section {
                    if tags.isEmpty { Text(L("tags.empty")).foregroundStyle(.secondary) }
                    ForEach(tags) { t in
                        Button { if state.canEditTags { editing = TagEdit(tag: t) } } label: { TagRowView(t: t) }
                            .foregroundStyle(.primary)
                            .accessibilityIdentifier("tag.\(t.id)")
                            .swipeActions(edge: .trailing, allowsFullSwipe: false) {
                                if state.canEditTags {
                                    Button(L("tags.delete"), role: .destructive) { askDelete(t) }
                                }
                            }
                            .contextMenu {
                                if state.canEditTags {
                                    Button(L("tags.edit"), systemImage: "pencil") { editing = TagEdit(tag: t) }
                                    Button(L("tags.delete"), systemImage: "trash", role: .destructive) { askDelete(t) }
                                }
                            }
                    }
                } footer: {
                    Text(L("tags.footer"))
                }
            } else if failed {
                Section { Text(L("err.network")).foregroundStyle(.secondary) }
            } else {
                Section { HStack { Spacer(); ProgressView(); Spacer() } }
            }
        }
        .listStyle(.insetGrouped)
        .scrollContentBackground(.hidden)
        .background(Theme.background)
        .navigationTitle(L("more.tags"))
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if state.canEditTags {
                ToolbarItem(placement: .topBarTrailing) {
                    Button { editing = TagEdit(tag: nil) } label: { Image(systemName: "plus") }
                        .accessibilityLabel(L("tags.add"))
                        .accessibilityIdentifier("tags.add")
                }
            }
        }
        .sheet(item: $editing) { e in
            TagFormView(tag: e.tag, onSaved: { await load() }, onDelete: { t in
                // Onay sayfası kökte açılır: form kapanınca.
                Task { try? await Task.sleep(nanoseconds: 450_000_000); askDelete(t) }
            })
        }
        .refreshable { await load() }
        .task { await load() }
    }

    private func load() async {
        guard let api = state.probesTagsAPI else { failed = true; return }
        do {
            tags = try await api.tags()
            failed = false
        } catch {
            if tags == nil { failed = true }
        }
    }

    private func askDelete(_ t: TagRow) {
        guard let api = state.probesTagsAPI else { return }
        let n = t.monitorCount ?? 0
        state.confirming = ConfirmRequest(title: L("tags.deleteTitle", t.name),
                                          detail: n > 0 ? L("tags.deleteDetailN", n) : L("tags.deleteDetail"),
                                          verb: L("confirm.verb.delete"), destructive: true) { signer in
            try await api.deleteTag(id: t.id, signer: signer)
            await load()
        }
    }
}

struct TagRowView: View {
    var t: TagRow
    var body: some View {
        HStack(spacing: 12) {
            Circle().fill(Color(hexString: t.color) ?? Theme.quiet).frame(width: 12, height: 12)
                .overlay(Circle().stroke(Color.primary.opacity(0.15), lineWidth: 0.5))
            Text(t.name).lineLimit(1)
            Spacer(minLength: 8)
            Text(L("tags.monitors", t.monitorCount ?? 0)).font(.subheadline).foregroundStyle(.secondary).monospacedDigit()
        }
        .frame(minHeight: 32)
        .contentShape(Rectangle())
        .accessibilityElement(children: .combine)
    }
}

struct TagFormView: View {
    @Environment(AppState.self) private var state
    @Environment(\.dismiss) private var dismiss
    var tag: TagRow?
    var onSaved: () async -> Void
    var onDelete: (TagRow) -> Void
    @State private var name = ""
    @State private var color = TagPalette.defaultColor
    @State private var saving = false
    @State private var error: String?

    private var trimmed: String { name.trimmingCharacters(in: .whitespaces) }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField(L("tags.name"), text: $name)
                        .textInputAutocapitalization(.words)
                        .submitLabel(.done)
                        .accessibilityIdentifier("tag.name")
                } header: {
                    Text(L("tags.name"))
                } footer: {
                    if let error { Text(error).foregroundStyle(Theme.down) }
                }
                Section {
                    LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 10), count: 5), spacing: 12) {
                        ForEach(Array(TagPalette.colors.enumerated()), id: \.element) { i, c in
                            Button { color = c } label: {
                                ZStack {
                                    Circle().fill(Color(hexString: c) ?? Theme.quiet)
                                        .overlay(Circle().stroke(Color.primary.opacity(0.15), lineWidth: 0.5))
                                    if c == color {
                                        Circle().stroke(Theme.ink, lineWidth: 2).padding(-4)
                                    }
                                }
                                .frame(width: 32, height: 32)
                                .frame(minWidth: 44, minHeight: 44)
                                .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)
                            .accessibilityLabel(L("tags.colorN", i + 1, c))
                            .accessibilityAddTraits(c == color ? .isSelected : [])
                        }
                    }
                    .padding(.vertical, 4)
                } header: {
                    Text(L("tags.color"))
                }
                if let tag {
                    Section {
                        Button(L("tags.delete"), role: .destructive) {
                            dismiss()
                            onDelete(tag)
                        }
                        .frame(minHeight: 44)
                    } footer: {
                        Text(L("tags.signedNote"))
                    }
                }
            }
            .navigationTitle(tag == nil ? L("tags.new") : L("tags.edit"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common.cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button(L("tags.save")) { Task { await save() } }
                        .disabled(trimmed.isEmpty || trimmed.count > 50 || saving)
                        .accessibilityIdentifier("tag.save")
                }
            }
            .onAppear {
                if let tag { name = tag.name; color = tag.color.lowercased() }
            }
        }
        .presentationDetents([.medium, .large])
    }

    private func save() async {
        guard let api = state.probesTagsAPI else { return }
        saving = true
        defer { saving = false }
        do {
            _ = try await api.saveTag(id: tag?.id, name: trimmed, color: color)
            await onSaved()
            dismiss()
        } catch {
            self.error = AppState.errorText(error)
        }
    }
}
