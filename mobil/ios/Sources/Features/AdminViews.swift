import SwiftUI

// Daha fazla > Yönetici (542, MOBIL-TASARIM-2 3.1): Kullanıcılar, İşlem kaydı, Ayarlar (okuma), Lisans (okuma).
// Yalnız admin rolünde ve yönetim düzeyinde (features.mobile_manage) açılır. Kullanıcı ekleme, silme,
// parola ve ayar/lisans yazma panelde kalır (3.2).

extension AppState {
    var isAdmin: Bool { account?.role == "admin" }
    /// Yönetici alt ekranları açılabilir mi: admin + yönetim düzeyi + panel uçları biliyor.
    var canAdmin: Bool { isAdmin && canManage && features?.mobileManage == true && api is AdminAPI }
    var adminAPI: AdminAPI? { api as? AdminAPI }
}

enum RoleText {
    static func name(_ r: String) -> String {
        switch r {
        case "admin": return L("role.admin")
        case "editor": return L("role.editor")
        default: return L("role.viewer")
        }
    }
}

// MARK: Kullanıcılar

struct UsersListView: View {
    @Environment(AppState.self) private var state
    @State private var users: [UserRow]?
    @State private var failed = false

    var body: some View {
        List {
            if let users {
                Section {
                    ForEach(users) { u in
                        NavigationLink {
                            UserDetailView(user: u, onChange: { await load() })
                        } label: {
                            UserRowView(u: u, now: state.now, me: u.username == state.account?.username)
                        }
                        .accessibilityIdentifier("user.\(u.username)")
                    }
                } footer: {
                    Text(L("users.panelNote"))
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
        .navigationTitle(L("more.users"))
        .navigationBarTitleDisplayMode(.inline)
        .refreshable { await load() }
        .task { await load() }
    }

    private func load() async {
        guard let api = state.adminAPI else { failed = true; return }
        do {
            users = try await api.users()
            failed = false
        } catch {
            if users == nil { failed = true }
        }
    }
}

struct UserRowView: View {
    var u: UserRow
    var now: Int
    var me: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 8) {
                Text(u.shownName).font(.body.weight(.medium)).lineLimit(1)
                    .foregroundStyle(u.disabled ? .secondary : .primary)
                if me { Text(L("users.me")).font(.caption).foregroundStyle(.secondary) }
                Spacer(minLength: 6)
                Text(RoleText.name(u.role)).font(.subheadline).foregroundStyle(.secondary)
            }
            HStack(spacing: 10) {
                if u.disabled {
                    Label(L("users.disabled"), systemImage: "nosign").foregroundStyle(Theme.degraded)
                } else {
                    Text(lastLogin(u, now: now))
                }
                Spacer(minLength: 6)
                if u.twoFactorEnabled == true {
                    Label(L("users.2fa"), systemImage: "lock.shield").labelStyle(.titleAndIcon)
                }
            }
            .font(.caption)
            .foregroundStyle(.secondary)
        }
        .padding(.vertical, 2)
        .accessibilityElement(children: .combine)
    }
}

func lastLogin(_ u: UserRow, now: Int) -> String {
    guard let t = u.lastLoginAt, t > 0 else { return L("users.neverLogin") }
    return L("users.lastLogin", Fmt.duration(max(0, now - t)))
}

struct UserDetailView: View {
    @Environment(AppState.self) private var state
    @State var user: UserRow
    var onChange: () async -> Void

    private var me: Bool { user.username == state.account?.username }

    var body: some View {
        List {
            Section {
                info(L("users.username"), user.username)
                info(L("users.lastLoginTitle"), lastLogin(user, now: state.now))
                info(L("users.2fa"), user.twoFactorEnabled == true ? L("users.2faOn") : L("users.2faOff"))
                if user.oidc == true { info(L("users.oidc"), L("users.oidcOn")) }
                if user.role == "viewer" && user.allMonitors == false {
                    info(L("users.scope"), L("users.scopeLimited"))
                }
            }
            Section {
                ForEach(["admin", "editor", "viewer"], id: \.self) { r in
                    Button {
                        if r != user.role { askRole(r) }
                    } label: {
                        HStack {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(RoleText.name(r)).foregroundStyle(me ? .secondary : .primary)
                                Text(L("users.roleHint.\(r)")).font(.caption).foregroundStyle(.secondary)
                            }
                            Spacer()
                            if r == user.role { Image(systemName: "checkmark").foregroundStyle(Theme.ink) }
                        }
                        .frame(minHeight: 44)
                        .contentShape(Rectangle())
                    }
                    .disabled(me)
                    .accessibilityAddTraits(r == user.role ? .isSelected : [])
                    .accessibilityIdentifier("role.\(r)")
                }
            } header: {
                Text(L("users.role"))
            } footer: {
                if me { Text(L("users.selfNote")) }
            }
            Section {
                Button(role: user.disabled ? nil : .destructive) { askDisable() } label: {
                    Text(user.disabled ? L("users.enable") : L("users.disable")).frame(minHeight: 44)
                }
                .disabled(me)
                if user.twoFactorEnabled == true {
                    Button(role: .destructive) { askReset2FA() } label: {
                        Text(L("users.reset2fa")).frame(minHeight: 44)
                    }
                }
            } footer: {
                Text(L("users.signedNote"))
            }
        }
        .listStyle(.insetGrouped)
        .scrollContentBackground(.hidden)
        .background(Theme.background)
        .navigationTitle(user.shownName)
        .navigationBarTitleDisplayMode(.inline)
    }

    private func info(_ k: String, _ v: String) -> some View {
        HStack {
            Text(k)
            Spacer(minLength: 8)
            Text(v).foregroundStyle(.secondary).multilineTextAlignment(.trailing)
        }
        .accessibilityElement(children: .combine)
    }

    private func save(role: String, disabled: Bool, title: String, detail: String, verb: String, destructive: Bool) {
        guard let api = state.adminAPI else { return }
        let u = user
        state.confirming = ConfirmRequest(title: title, detail: detail, verb: verb, destructive: destructive) { signer in
            try await api.updateUser(id: u.id, UserUpdate(u, role: role, disabled: disabled), signer: signer)
            user.role = role
            user.disabled = disabled
            await onChange()
        }
    }

    private func askRole(_ r: String) {
        save(role: r, disabled: user.disabled,
             title: L("users.roleTitle", user.shownName),
             detail: L("users.roleDetail", RoleText.name(user.role), RoleText.name(r)),
             verb: L("confirm.verb.change"), destructive: false)
    }

    private func askDisable() {
        let off = !user.disabled
        save(role: user.role, disabled: off,
             title: off ? L("users.disableTitle", user.shownName) : L("users.enableTitle", user.shownName),
             detail: off ? L("users.disableDetail") : L("users.enableDetail"),
             verb: off ? L("confirm.verb.disable") : L("confirm.verb.enable"), destructive: off)
    }

    private func askReset2FA() {
        guard let api = state.adminAPI else { return }
        let id = user.id
        state.confirming = ConfirmRequest(title: L("users.reset2faTitle", user.shownName), detail: L("users.reset2faDetail"),
                                          verb: L("confirm.verb.reset"), destructive: true) { signer in
            try await api.resetTwoFactor(id: id, signer: signer)
            user.twoFactorEnabled = false
            await onChange()
        }
    }
}

// MARK: İşlem kaydı

struct AuditListView: View {
    @Environment(AppState.self) private var state
    @State private var rows: [AuditRow]?
    @State private var failed = false
    @State private var more = false
    @State private var loadingMore = false
    @State private var facets = AuditFacets(users: nil, actions: nil)
    @State private var user = ""
    @State private var action = ""

    private let page = 50

    var body: some View {
        List {
            if user != "" || action != "" {
                Section {
                    HStack {
                        Text(filterText).font(.subheadline).foregroundStyle(.secondary)
                        Spacer()
                        Button(L("audit.clear")) { user = ""; action = "" }.font(.subheadline)
                    }
                }
            }
            if let rows {
                if rows.isEmpty {
                    Section { Text(L("audit.empty")).foregroundStyle(.secondary) }
                } else {
                    Section {
                        ForEach(rows) { r in AuditRowView(r: r) }
                        if more {
                            Button { Task { await loadMore() } } label: {
                                HStack {
                                    Text(L("audit.older"))
                                    if loadingMore { Spacer(); ProgressView() }
                                }
                                .frame(minHeight: 44)
                            }
                            .disabled(loadingMore)
                        }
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
        .navigationTitle(L("more.audit"))
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Menu {
                    Picker(L("audit.user"), selection: $user) {
                        Text(L("audit.userAny")).tag("")
                        ForEach(facets.users ?? [], id: \.self) { Text($0).tag($0) }
                    }
                    .pickerStyle(.menu)
                    Picker(L("audit.action"), selection: $action) {
                        Text(L("audit.actionAny")).tag("")
                        ForEach(facets.actions ?? [], id: \.self) { Text(AuditText.action($0)).tag($0) }
                    }
                    .pickerStyle(.menu)
                } label: {
                    Image(systemName: user != "" || action != "" ? "line.3.horizontal.decrease.circle.fill"
                                                                 : "line.3.horizontal.decrease.circle")
                        .frame(minWidth: 44, minHeight: 44)
                }
                .accessibilityLabel(L("audit.filter"))
                .accessibilityIdentifier("audit.filter")
            }
        }
        .refreshable { await load() }
        .task { await loadFacets(); await load() }
        .onChange(of: user) { Task { await load() } }
        .onChange(of: action) { Task { await load() } }
    }

    private var filterText: String {
        [user, action == "" ? "" : AuditText.action(action)].filter { !$0.isEmpty }.joined(separator: ", ")
    }

    private func loadFacets() async {
        if let f = try? await state.adminAPI?.auditFacets() { facets = f }
    }

    private func load() async {
        guard let api = state.adminAPI else { failed = true; return }
        do {
            let list = try await api.audit(user: user, action: action, before: 0, limit: page)
            rows = list
            more = list.count == page
            failed = false
        } catch {
            if rows == nil { failed = true }
        }
    }

    private func loadMore() async {
        guard let api = state.adminAPI, let last = rows?.last else { return }
        loadingMore = true
        defer { loadingMore = false }
        if let list = try? await api.audit(user: user, action: action, before: last.id, limit: page) {
            rows = (rows ?? []) + list
            more = list.count == page
        }
    }
}

enum AuditText {
    /// Web İşlem kaydı etiketleri (audit.action.<kod>); bilinmeyen kod olduğu gibi.
    static func action(_ code: String) -> String {
        let k = "audit.action." + code
        let s = L(k)
        return s == k ? code : s
    }
}

struct AuditRowView: View {
    var r: AuditRow

    var body: some View {
        let p = r.parts
        VStack(alignment: .leading, spacing: 4) {
            HStack(alignment: .firstTextBaseline) {
                Text(AuditText.action(r.action)).font(.body.weight(.medium))
                Spacer(minLength: 8)
                Text(Date(timeIntervalSince1970: TimeInterval(r.time)).formatted(date: .abbreviated, time: .shortened))
                    .font(.caption).foregroundStyle(.secondary).monospacedDigit()
            }
            if let t = r.targetName, !t.isEmpty {
                Text(t).font(.subheadline).lineLimit(1).truncationMode(.middle)
            }
            if !p.text.isEmpty {
                Text(p.text).font(.caption).foregroundStyle(.secondary).lineLimit(3)
            }
            HStack(spacing: 12) {
                Label(r.username, systemImage: "person").labelStyle(.titleAndIcon)
                if let d = p.device {
                    Label(d, systemImage: "iphone").lineLimit(1)
                } else if let k = p.apiKey {
                    Label(k, systemImage: "key").lineLimit(1)
                }
                if p.faceID {
                    Label(L("audit.faceID"), systemImage: "faceid").foregroundStyle(Theme.ink)
                }
            }
            .font(.caption)
            .foregroundStyle(.secondary)
        }
        .padding(.vertical, 2)
        .accessibilityElement(children: .combine)
    }
}

// MARK: Ayarlar (okuma)

struct SettingsReadView: View {
    @Environment(AppState.self) private var state
    @State private var s: PanelSettings?
    @State private var failed = false

    var body: some View {
        List {
            if let s {
                Section(L("settings.retention")) {
                    days(L("settings.rawDays"), s.retentionRawDays)
                    days(L("settings.hourlyDays"), s.retentionHourlyDays)
                    days(L("settings.incidentDays"), s.retentionIncidentDays)
                    days(L("settings.captureDays"), s.retentionCaptureDays)
                    days(L("settings.auditDays"), s.retentionAuditDays)
                }
                Section(L("settings.alerts")) {
                    row(L("settings.certDays"), list(s.certDays))
                    row(L("settings.domainDays"), list(s.domainDays))
                    row(L("settings.systemMail"), (s.systemMailChannelId ?? 0) > 0 ? L("settings.set") : L("settings.unset"))
                    row(L("settings.notifyLang"), s.notifyLang == "en" ? "English" : "Türkçe")
                }
                Section(L("settings.system")) {
                    row(L("settings.agentUpdate"), onOff(s.agentAutoUpdate ?? true))
                    row(L("settings.updateCheck"), onOff(s.updateCheck ?? true))
                    row(L("settings.mobileManage"), onOff(s.mobileManage ?? true))
                    row(L("settings.mesh"), onOff(s.meshEnabled ?? true))
                    if let n = s.localLocationName, !n.isEmpty { row(L("settings.location"), n) }
                    if let b = s.backupKeep, b > 0 { row(L("settings.backupKeep"), "\(b)") }
                }
                Section { EmptyView() } footer: { Text(L("settings.panelNote")) }
            } else if failed {
                Section { Text(L("err.network")).foregroundStyle(.secondary) }
            } else {
                Section { HStack { Spacer(); ProgressView(); Spacer() } }
            }
        }
        .listStyle(.insetGrouped)
        .scrollContentBackground(.hidden)
        .background(Theme.background)
        .navigationTitle(L("more.settings"))
        .navigationBarTitleDisplayMode(.inline)
        .refreshable { await load() }
        .task { await load() }
    }

    private func row(_ k: String, _ v: String) -> some View {
        HStack {
            Text(k)
            Spacer(minLength: 8)
            Text(v).foregroundStyle(.secondary).monospacedDigit().multilineTextAlignment(.trailing)
        }
        .accessibilityElement(children: .combine)
    }

    @ViewBuilder
    private func days(_ k: String, _ v: Int?) -> some View {
        if let v { row(k, v > 0 ? L("settings.days", v) : L("settings.forever")) }
    }

    private func list(_ v: [Int]?) -> String {
        guard let v, !v.isEmpty else { return L("settings.unset") }
        return L("settings.daysList", v.map(String.init).joined(separator: ", "))
    }

    private func onOff(_ b: Bool) -> String { b ? L("settings.on") : L("settings.off") }

    private func load() async {
        guard let api = state.adminAPI else { failed = true; return }
        do {
            s = try await api.panelSettings()
            failed = false
        } catch {
            if s == nil { failed = true }
        }
    }
}

// MARK: Lisans (okuma)

struct LicenseReadView: View {
    @Environment(AppState.self) private var state
    @State private var l: LicenseInfo?
    @State private var failed = false

    var body: some View {
        List {
            if let l {
                Section {
                    HStack(spacing: 12) {
                        BrandMark(color: l.etkin ? Theme.ink : Theme.quiet).frame(width: 36, height: 36)
                        VStack(alignment: .leading, spacing: 2) {
                            Text(l.etkin ? L("license.active") : L("license.free")).font(.headline)
                            Text(statusLine(l)).font(.subheadline)
                                .foregroundStyle((l.kalanGun ?? 99) <= 14 && l.etkin ? Theme.degraded : .secondary)
                        }
                    }
                    .padding(.vertical, 4)
                    .accessibilityElement(children: .combine)
                }
                Section {
                    if let t = l.tur, !t.isEmpty { row(L("license.kind"), kindText(t)) }
                    if let e = date(l.bitis) { row(L("license.ends"), e) }
                    if let e = date(l.kiraBitis) { row(L("license.lease"), e) }
                    if let e = date(l.denemeBitis) { row(L("license.trial"), e) }
                    if let m = l.musteri, !m.isEmpty { row(L("license.customer"), m) }
                    if let k = l.lisansKimlik, !k.isEmpty { row(L("license.id"), k) }
                    if l.cevrimdisi == true { row(L("license.mode"), L("license.offline")) }
                    if let e = date(l.sonBasari) { row(L("license.lastOk"), e) }
                    if let h = l.sonHata, !h.isEmpty { row(L("license.lastError"), h) }
                }
                if let f = l.ozellikler, !f.isEmpty {
                    Section(L("license.features")) {
                        ForEach(f, id: \.self) { x in Text(featureText(x)) }
                    }
                }
                Section { EmptyView() } footer: { Text(L("license.panelNote")) }
            } else if failed {
                Section { Text(L("err.network")).foregroundStyle(.secondary) }
            } else {
                Section { HStack { Spacer(); ProgressView(); Spacer() } }
            }
        }
        .listStyle(.insetGrouped)
        .scrollContentBackground(.hidden)
        .background(Theme.background)
        .navigationTitle(L("more.license"))
        .navigationBarTitleDisplayMode(.inline)
        .refreshable { await load() }
        .task { await load() }
    }

    private func row(_ k: String, _ v: String) -> some View {
        HStack(alignment: .firstTextBaseline) {
            Text(k)
            Spacer(minLength: 8)
            Text(v).foregroundStyle(.secondary).multilineTextAlignment(.trailing).textSelection(.enabled)
        }
        .accessibilityElement(children: .combine)
    }

    private func statusLine(_ l: LicenseInfo) -> String {
        if !l.etkin { return l.proDerleme == true ? L("license.noKey") : L("license.freeBuild") }
        if let d = l.kalanGun { return L("license.daysLeft", d) }
        return L("license.noEnd")
    }

    private func kindText(_ t: String) -> String {
        let k = "license.kind." + t
        let s = L(k)
        return s == k ? t : s
    }

    private func featureText(_ f: String) -> String {
        let k = "license.feature." + f
        let s = L(k)
        return s == k ? f : s
    }

    private func date(_ iso: String?) -> String? {
        guard let iso, !iso.isEmpty, let d = try? Date(iso, strategy: .iso8601) else { return nil }
        return d.formatted(date: .long, time: .omitted)
    }

    private func load() async {
        guard let api = state.adminAPI else { failed = true; return }
        do {
            // Ayrıntı yönetim düzeyinde; olmazsa (lisans servisi yok, eski panel) özet yeter.
            if let d = try? await api.licenseDetail() { l = d } else { l = try await api.license() }
            failed = false
        } catch {
            if l == nil { failed = true }
        }
    }
}
