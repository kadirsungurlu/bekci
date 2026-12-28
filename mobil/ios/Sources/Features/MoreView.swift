import SwiftUI

/// Daha fazla sekmesi (MOBIL-TASARIM-2 taslak "Daha fazla"): bakım, durum sayfaları, kanallar,
/// kontrol noktaları, etiketler; yönetici grubu; hesap. Panel /api/mobile/more vermiyorsa
/// yalnız Bakım ve Hesap satırları görünür.
struct MoreView: View {
    @Environment(AppState.self) private var state
    @State private var confirm = false
    @AppStorage(AppLock.key) private var appLock = false

    enum Dest: Hashable { case maintenance, pages, channels, probes, tags, users, audit, settings, license, account, device, notifications, appSettings, privacy, about, licenses }

    var body: some View {
        @Bindable var s = state
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    TKLargeTitle(L("tab.more"))
                    if let m = state.more { full(m) } else { fallback }
                    appSection
                    accountSection
                }
                .padding(.horizontal, 20).tkReadable()
                .padding(.top, 4)
                .padding(.bottom, 32)
            }
            .background(TK.bg)
            .toolbar(.hidden, for: .navigationBar)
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

    // MARK: Bölümler (taslak S.more: .fg grupları, .fh başlıkları)

    @ViewBuilder
    private func full(_ m: MoreInfo) -> some View {
        let manage = state.canManage && state.features?.mobileManage == true
        TKGroup {
            link(.maintenance, true) {
                TKFRow(glyph: .maint, title: L("more.maint"), value: maintValue(m.maint)) {
                    if let blocks = m.maint.strip, !blocks.isEmpty {
                        TKStrip(blocks: blocks.map { .init(start: $0.start, end: $0.end, ongoing: $0.ongoing) },
                                now: state.now, height: 10, accessibilityText: maintValue(m.maint))
                    }
                }
            }
            if let n = m.statusPages {
                TKSep(leading: 48)
                // Liste ve duyurular yönetim düzeyinin uçları (mobile_scope): değilse satır yalnız sayıyı gösterir.
                link(.pages, manage) {
                    TKFRow(glyph: .page, title: L("more.pages"), value: L("more.pagesCount", n), chevron: manage)
                }
            }
            if let ch = m.channels {
                let t = m.sendTotals
                TKSep(leading: 48)
                // Kanal listesi, test ve aç/kapat yönetim düzeyinin uçları (mobile_scope).
                link(.channels, manage) {
                    TKFRow(glyph: .bell, title: L("more.channels"), value: L("more.channelsCount", ch.count), chevron: manage) {
                        if t.sends.contains(where: { $0 > 0 }) {
                            SendBars(sends: t.sends, failed: t.failed,
                                     accessibilityText: L("more.sends.a11y", t.sends.reduce(0, +), t.failed.filter { $0 }.count))
                        }
                    }
                }
            }
            if let p = m.probes, !p.isEmpty {
                let old = p.filter { $0.outdated == true }.count
                let off = p.filter { !$0.online && $0.active != false }.count
                TKSep(leading: 48)
                // Liste, matris ve güncelleme yönetici + yönetim düzeyi uçları (541).
                link(.probes, state.canProbes) {
                    TKFRow(glyph: .probe, title: L("more.probes"),
                           value: off > 0 ? L("more.probesOffline", off) : (old > 0 ? L("more.probesOld", old) : L("more.probesCount", p.count)),
                           valueColor: off > 0 ? Theme.down : (old > 0 ? Theme.degraded : TK.ink2),
                           chevron: state.canProbes) {
                        probeLine(p)
                    }
                }
            }
            if let n = m.tags {
                TKSep(leading: 48)
                link(.tags, state.canTags) {
                    TKFRow(glyph: .tag, title: L("more.tags"), value: "\(n)", chevron: state.canTags)
                }
            }
        }
        if m.channels != nil { TKFooter(L("more.sendsFooter")) }

        // Yönetici grubu yalnız admin rolünde (542). Alt ekranlar yönetim düzeyinin uçları: değilse yalnız değer.
        if state.isAdmin && (m.users != nil || m.license != nil || m.auditLast != nil) {
            TKHeader(L("more.admin"), top: 26)
            TKGroup {
                if let n = m.users {
                    link(.users, state.canAdmin) { TKFRow(glyph: .users, title: L("more.users"), value: "\(n)", chevron: state.canAdmin) }
                    TKSep(leading: 48)
                }
                if let a = m.auditLast {
                    link(.audit, state.canAdmin) {
                        TKFRow(glyph: .log, title: L("more.audit"), value: L("more.auditLast", Fmt.time(a)), chevron: state.canAdmin)
                    }
                    TKSep(leading: 48)
                }
                link(.settings, state.canAdmin) {
                    TKFRow(glyph: .gear, title: L("more.settings"), value: L("more.settingsView"), chevron: state.canAdmin)
                }
                if let l = m.license {
                    TKSep(leading: 48)
                    link(.license, state.adminAPI != nil) {
                        TKFRow(glyph: .key, title: L("more.license"), value: licenseText(l),
                               valueColor: (l.daysLeft ?? 99) <= 14 ? Theme.degraded : TK.ink2,
                               chevron: state.adminAPI != nil)
                    }
                }
            }
        }
    }

    /// Kontrol noktaları alt satırı: 13 pt, 7 pt nokta (eski sürüm üçgen, çevrimdışı kare).
    private func probeLine(_ p: [MoreInfo.Probe]) -> some View {
        HStack(spacing: 14) {
            ForEach(p) { pr in
                HStack(spacing: 5) {
                    Group {
                        if !pr.online {
                            RoundedRectangle(cornerRadius: 1.5).fill(Theme.down).frame(width: 7, height: 7)
                        } else if pr.outdated == true {
                            TriangleShape().fill(Theme.degraded).frame(width: 8, height: 7)
                        } else {
                            Circle().fill(Theme.ok).frame(width: 7, height: 7)
                        }
                    }
                    Text(pr.name).font(.system(size: 13)).foregroundStyle(TK.ink2).lineLimit(1)
                }
            }
        }
        .accessibilityHidden(true)
    }

    private var fallback: some View {
        TKGroup {
            link(.maintenance, true) { TKFRow(glyph: .maint, title: L("more.maint")) }
        }
    }

    /// 515 Uygulama: ayarlar, gizlilik, destek (dış bağlantı), hakkında, lisanslar.
    private var appSection: some View {
        VStack(alignment: .leading, spacing: 0) {
            TKHeader(L("more.app"), top: 26)
            TKGroup {
                link(.appSettings, true) {
                    TKFRow(glyph: .lock, title: L("app.settings"), value: appLock ? L("app.lockOn") : "")
                }
                TKSep(leading: 48)
                link(.privacy, true) { TKFRow(glyph: .hand, title: L("app.privacy")) }
                TKSep(leading: 48)
                Link(destination: AppLinks.support) {
                    HStack(spacing: 10) {
                        TKGlyph(kind: .help)
                        Text(L("app.support")).font(.body).foregroundStyle(Theme.ink)
                        Spacer(minLength: 0)
                        Image(systemName: "arrow.up.right").font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(TK.ink3).accessibilityHidden(true)
                    }
                    .frame(minHeight: 46).padding(.leading, 16).padding(.trailing, 14)
                    .contentShape(Rectangle())
                }
                .buttonStyle(TKRowButtonStyle())
                TKSep(leading: 48)
                link(.about, true) { TKFRow(glyph: .info, title: L("app.about"), value: AppLinks.versionShort) }
                TKSep(leading: 48)
                link(.licenses, true) { TKFRow(glyph: .doc, title: L("app.licenses")) }
            }
        }
    }

    @ViewBuilder
    private var accountSection: some View {
        if let a = state.account {
            TKHeader(L("more.account"), top: 26)
            TKGroup {
                link(.account, true) {
                    HStack(spacing: 12) {
                        AccountInitials(username: a.username)
                        VStack(alignment: .leading, spacing: 1) {
                            Text(a.username).font(.body).foregroundStyle(Theme.ink)
                            Text(L("more.accountSub", a.roleName, a.panelName))
                                .font(.system(size: 13)).foregroundStyle(TK.ink2).lineLimit(1)
                        }
                        Spacer(minLength: 0)
                        TKChevron()
                    }
                    .frame(minHeight: 58)
                    .padding(.leading, 16).padding(.trailing, 14)
                    .contentShape(Rectangle())
                    .accessibilityElement(children: .combine)
                }
                TKSep(leading: 62)
                link(.device, true) {
                    TKFRow(glyph: .phone, title: L("more.device"),
                           value: state.features?.mobileManage != nil ? DeviceView.levelName(a)
                               : (a.readOnly ? L("more.deviceRead") : L("more.deviceManage")))
                }
                TKSep(leading: 48)
                link(.notifications, true) {
                    TKFRow(glyph: .bell, title: L("more.notifications"), value: L("more.notificationsValue"))
                }
                TKSep(leading: 48)
                Button { confirm = true } label: {
                    Text(a.demo ? L("account.exitDemo") : L("account.signOut"))
                        .font(.body).foregroundStyle(Theme.down)
                        .frame(maxWidth: .infinity, minHeight: 46, alignment: .leading)
                        .padding(.leading, 48)
                        .contentShape(Rectangle())
                }
                .buttonStyle(TKRowButtonStyle())
            }
        }
    }

    // MARK: Yardımcılar

    /// Yetki varsa satır NavigationLink, yoksa düz satır (yalnız değer).
    @ViewBuilder
    private func link<Row: View>(_ d: Dest, _ enabled: Bool, @ViewBuilder _ label: () -> Row) -> some View {
        if enabled {
            NavigationLink(value: d) { label() }.buttonStyle(TKRowButtonStyle())
        } else {
            label().accessibilityElement(children: .combine)
        }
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
        case .appSettings: AppSettingsView()
        case .privacy: PrivacyView()
        case .about: AboutView()
        case .licenses: LicensesView()
        }
    }
}

/// Hesabın baş harfleri: Daha fazla'nın hesap satırı ve iPad kenar çubuğu.
struct AccountInitials: View {
    let username: String

    var body: some View {
        Text(String(username.prefix(2)).uppercased())
            .font(.system(size: 13, weight: .semibold)).foregroundStyle(TK.ink2)
            .frame(width: 34, height: 34)
            .background(TK.quiet, in: Circle())
            .accessibilityHidden(true)
    }
}

extension Account {
    /// Görünen rol; "yalnız izle" hesapta rolün önüne geçer.
    var roleName: String {
        if readOnly { return L("role.readOnly") }
        switch role {
        case "admin": return L("role.admin")
        case "editor": return L("role.editor")
        default: return L("role.viewer")
        }
    }
}
