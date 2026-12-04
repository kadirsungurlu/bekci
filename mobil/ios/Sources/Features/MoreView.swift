import SwiftUI

/// Daha fazla sekmesi (MOBIL-TASARIM-2 taslak "Daha fazla"): bakım, durum sayfaları, kanallar,
/// kontrol noktaları, etiketler; yönetici grubu; hesap. Panel /api/mobile/more vermiyorsa
/// yalnız Bakım ve Hesap satırları görünür.
struct MoreView: View {
    @Environment(AppState.self) private var state
    @State private var confirm = false

    enum Dest: Hashable { case maintenance, pages, channels, probes, tags, users, audit, settings, license, account, device, notifications }

    var body: some View {
        @Bindable var s = state
        NavigationStack {
            List {
                if let m = state.more { full(m) } else { fallback }
                accountSection
            }
            .listStyle(.insetGrouped)
            .navigationTitle(L("tab.more"))
            .navigationDestination(for: Dest.self) { d in destination(d) }
            .navigationDestination(isPresented: $s.showAccount) { AccountView(embedded: true) }
            .navigationDestination(isPresented: $s.showDevice) { DeviceView() }
            .confirmationDialog(L("account.signOutConfirm"), isPresented: $confirm, titleVisibility: .visible) {
                Button(L("account.signOut"), role: .destructive) { Task { await state.signOut() } }
                Button(L("common.cancel"), role: .cancel) {}
            }
            .refreshable { await state.refresh() }
        }
    }

    // MARK: Bölümler

    @ViewBuilder
    private func full(_ m: MoreInfo) -> some View {
        Section {
            NavigationLink(value: Dest.maintenance) {
                VStack(alignment: .leading, spacing: 8) {
                    rowTitle(L("more.maint"), maintValue(m.maint), tone: m.maint.active > 0 ? Theme.maintenance : nil)
                    if let blocks = m.maint.strip, !blocks.isEmpty {
                        TimeStrip(blocks: blocks.map { .init(start: $0.start, end: $0.end, ongoing: $0.ongoing) },
                                  now: state.now, accessibilityText: maintValue(m.maint))
                    }
                }
                .padding(.vertical, 4)
            }
            if let n = m.statusPages {
                // Liste ve duyurular yönetim düzeyinin uçları (mobile_scope): değilse satır yalnız sayıyı gösterir.
                if state.canManage && state.features?.mobileManage == true {
                    NavigationLink(value: Dest.pages) { rowTitle(L("more.pages"), L("more.pagesCount", n)) }
                } else {
                    rowTitle(L("more.pages"), L("more.pagesCount", n))
                }
            }
            if let ch = m.channels {
                let t = m.sendTotals
                let content = VStack(alignment: .leading, spacing: 8) {
                    rowTitle(L("more.channels"), L("more.channelsCount", ch.count))
                    if t.sends.contains(where: { $0 > 0 }) {
                        SendBars(sends: t.sends, failed: t.failed,
                                 accessibilityText: L("more.sends.a11y", t.sends.reduce(0, +), t.failed.filter { $0 }.count))
                    }
                }
                .padding(.vertical, 4)
                // Kanal listesi, test ve aç/kapat yönetim düzeyinin uçları (mobile_scope): değilse satır yalnız özeti gösterir.
                if state.canManage && state.features?.mobileManage == true {
                    NavigationLink(value: Dest.channels) { content }
                } else {
                    content
                }
            }
            if let p = m.probes, !p.isEmpty {
                let old = p.filter { $0.outdated == true }.count
                let off = p.filter { !$0.online && $0.active != false }.count
                let row =
                    VStack(alignment: .leading, spacing: 8) {
                        rowTitle(L("more.probes"),
                                 off > 0 ? L("more.probesOffline", off) : (old > 0 ? L("more.probesOld", old) : L("more.probesCount", p.count)),
                                 tone: off > 0 ? Theme.down : (old > 0 ? Theme.degraded : nil))
                        HStack(spacing: 12) {
                            ForEach(p) { pr in
                                HStack(spacing: 5) {
                                    StatusMark(tone: !pr.online ? .down : (pr.outdated == true ? .degraded : .ok), scale: 0.7)
                                    Text(pr.name).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                                }
                            }
                        }
                        .accessibilityHidden(true)
                    }
                    .padding(.vertical, 4)
                // Liste, matris ve güncelleme yönetici + yönetim düzeyi uçları (541): değilse satır yalnız özeti gösterir.
                if state.canProbes { NavigationLink(value: Dest.probes) { row } } else { row }
            }
            if let n = m.tags {
                let row = rowTitle(L("more.tags"), "\(n)")
                if state.canTags { NavigationLink(value: Dest.tags) { row } } else { row }
            }
        } footer: {
            if m.channels != nil { Text(L("more.sendsFooter")) }
        }
        // Yönetici grubu yalnız admin rolünde (542). Alt ekranlar yönetim düzeyinin uçları: değilse yalnız değer.
        if state.isAdmin && (m.users != nil || m.license != nil || m.auditLast != nil) {
            Section(L("more.admin")) {
                if let n = m.users { adminRow(.users, rowTitle(L("more.users"), "\(n)")) }
                if let a = m.auditLast { adminRow(.audit, rowTitle(L("more.audit"), L("more.auditLast", Fmt.time(a)))) }
                adminRow(.settings, rowTitle(L("more.settings"), L("more.settingsView")))
                if let l = m.license {
                    let r = rowTitle(L("more.license"), licenseText(l), tone: (l.daysLeft ?? 99) <= 14 ? Theme.degraded : nil)
                    if state.adminAPI != nil { NavigationLink(value: Dest.license) { r } } else { r }
                }
            }
        }
    }

    private var fallback: some View {
        Section {
            NavigationLink(value: Dest.maintenance) { rowTitle(L("more.maint"), "") }
        }
    }

    private var accountSection: some View {
        Section(L("more.account")) {
            if let a = state.account {
                NavigationLink(value: Dest.account) {
                    HStack(spacing: 12) {
                        Text(String(a.username.prefix(2)).uppercased())
                            .font(.footnote.weight(.semibold)).foregroundStyle(.secondary)
                            .frame(width: 34, height: 34)
                            .background(Theme.quiet, in: Circle())
                        VStack(alignment: .leading, spacing: 1) {
                            Text(a.username).font(.body)
                            Text(L("more.accountSub", roleName(a), a.panelName))
                                .font(.footnote).foregroundStyle(.secondary).lineLimit(1)
                        }
                    }
                    .padding(.vertical, 2)
                }
                NavigationLink(value: Dest.device) {
                    rowTitle(L("more.device"), state.features?.mobileManage != nil ? DeviceView.levelName(a)
                             : (a.readOnly ? L("more.deviceRead") : L("more.deviceManage")))
                }
                NavigationLink(value: Dest.notifications) { rowTitle(L("more.notifications"), L("more.notificationsValue")) }
                Button(role: .destructive) { confirm = true } label: {
                    Text(a.demo ? L("account.exitDemo") : L("account.signOut")).frame(minHeight: 44, alignment: .leading)
                }
            }
        }
    }

    // MARK: Yardımcılar

    private func rowTitle(_ title: String, _ value: String, tone: Color? = nil) -> some View {
        HStack {
            Text(title)
            Spacer(minLength: 8)
            Text(value).foregroundStyle(tone ?? .secondary).monospacedDigit()
        }
        .frame(minHeight: 32)
        .accessibilityElement(children: .combine)
    }

    @ViewBuilder
    private func adminRow(_ d: Dest, _ label: some View) -> some View {
        if state.canAdmin { NavigationLink(value: d) { label } } else { label }
    }

    private func maintValue(_ m: MoreInfo.Maint) -> String {
        if m.active == 0 && m.planned == 0 { return L("more.maintNone") }
        if m.active == 0 { return L("more.maintPlanned", m.planned) }
        if m.planned == 0 { return L("more.maintActive", m.active) }
        return L("more.maintBoth", m.active, m.planned)
    }

    private func licenseText(_ l: MoreInfo.License) -> String {
        guard l.active else { return L("more.licenseFree") }
        let plan = l.plan ?? "Pro"
        if let d = l.daysLeft { return L("more.licenseDays", plan, d) }
        return plan
    }

    private func roleName(_ a: Account) -> String {
        switch a.role {
        case "admin": return L("role.admin")
        case "editor": return L("role.editor")
        default: return L("role.viewer")
        }
    }

    @ViewBuilder
    private func destination(_ d: Dest) -> some View {
        switch d {
        case .device: DeviceView()
        case .account, .notifications: AccountView(embedded: true)
        case .maintenance: MaintenanceListView()
        case .pages: StatusPagesListView()
        case .channels: ChannelsListView()
        case .users: UsersListView()
        case .audit: AuditListView()
        case .settings: SettingsReadView()
        case .license: LicenseReadView()
        case .probes: ProbesListView()
        case .tags: TagsListView()
        default: MorePlaceholder(title: title(d))
        }
    }

    private func title(_ d: Dest) -> String {
        switch d {
        case .maintenance: return L("more.maint")
        case .pages: return L("more.pages")
        case .channels: return L("more.channels")
        case .probes: return L("more.probes")
        case .tags: return L("more.tags")
        case .users: return L("more.users")
        case .audit: return L("more.audit")
        case .settings: return L("more.settings")
        case .license: return L("more.license")
        case .account, .device, .notifications: return L("tab.account")
        }
    }
}

/// Henüz yazılmamış alt ekran: tasarlanmış boş durum, panele yönlendirir.
struct MorePlaceholder: View {
    var title: String
    var body: some View {
        VStack(spacing: 14) {
            BrandMark(color: Theme.quiet).frame(width: 44, height: 44)
            Text(L("more.soon.title")).font(.title3.weight(.semibold))
            Text(L("more.soon.text")).font(.body).foregroundStyle(.secondary).multilineTextAlignment(.center)
        }
        .padding(32)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Theme.background)
        .navigationTitle(title)
        .navigationBarTitleDisplayMode(.inline)
    }
}
