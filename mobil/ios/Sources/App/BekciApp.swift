import SwiftUI

@main
struct BekciApp: App {
    @UIApplicationDelegateAdaptor(AppDelegate.self) private var delegate
    @State private var state = AppState.shared
    @Environment(\.scenePhase) private var scenePhase

    var body: some Scene {
        WindowGroup {
            RootView()
                .environment(state)
                .task { await state.bootstrap() }
                .onChange(of: scenePhase) { _, phase in
                    if phase == .active, state.phase == .signedIn { Task { await state.refresh() } }
                }
                // 519 uygulama kilidi: açılışta (initial) ve arka plandan dönüşte.
                .onChange(of: scenePhase, initial: true) { _, phase in AppLock.shared.scenePhaseChanged(phase) }
        }
    }
}

struct RootView: View {
    @Environment(AppState.self) private var state

    private var forced: ColorScheme? {
        let a = ProcessInfo.processInfo.arguments
        if a.contains("-BekciForceDark") { return .dark }
        if a.contains("-BekciForceLight") { return .light }
        return nil
    }

    var body: some View {
        Group {
            if ProcessInfo.processInfo.arguments.contains("-BekciWidgetGallery") {
                WidgetGallery()
            } else if ProcessInfo.processInfo.arguments.contains("-BekciLockDemo") {
                LockScreen(demo: true).environment(AppLock.shared)
            } else {
            switch state.phase {
            case .launching:
                Theme.background.ignoresSafeArea()
            case .signedOut:
                SignInView()
            case .signedIn:
                MainTabs()
            }
            }
        }
        .preferredColorScheme(forced)
    }
}

struct MainTabs: View {
    @Environment(AppState.self) private var state
    @Environment(\.horizontalSizeClass) private var sizeClass

    private static let tabs: [AppState.Tab] = [.status, .monitors, .incidents, .servers, .more]

    var body: some View {
        @Bindable var s = state
        Group {
            if sizeClass == .regular {
                split
            } else {
                tabBar
            }
        }
        .tint(Theme.ink)
        .toggleStyle(SwitchToggleStyle(tint: Theme.toggleOn))
        .onOpenURL { _ = state.open(url: $0) }
        // Onay: sistem sayfası değil şeffaf tam ekran kaplama (taslak: kartlar karartılmış ekranın üstünde, cam katman yok).
        // Örnek düzenleme formu açıkken onayı form sunar (bir sayfanın üstüne ikinci sayfa ancak oradan açılır).
        .fullScreenCover(item: s.editingDemo ? .constant(nil) : $s.confirming) { r in ConfirmSheet(request: r) }
        .sheet(isPresented: $s.editingDemo) { MonitorEditView(monitorId: 3) }
        .alert(L("err.manageOff"), isPresented: $s.manageOffNotice) {
            Button(L("device.enable")) { state.tab = .more; state.showDevice = true }
            Button(L("common.cancel"), role: .cancel) {}
        } message: {
            Text(L("device.manageOffMessage"))
        }
    }

    private var openIncidents: Int { state.incidents.filter { $0.isOpen && !$0.isAcked }.count }

    private var tabBar: some View {
        @Bindable var s = state
        return TabView(selection: $s.tab) {
            ForEach(Self.tabs, id: \.self) { t in
                root(t)
                    .tabItem { Label(title(t), systemImage: icon(t)) }
                    .badge(t == .incidents ? openIncidents : 0)
                    .tag(t)
            }
        }
    }

    /// 522 iPad (regular genişlik): sabit kenar çubuğu + seçili sekmenin kök görünümü. Kök görünümler
    /// kendi NavigationStack'lerini taşır; kenar çubuğu gizlenemez (kökler gezinme çubuğunu gizliyor).
    private var split: some View {
        NavigationSplitView(columnVisibility: .constant(.all)) {
            List(selection: Binding<AppState.Tab?>(get: { state.tab }, set: { if let t = $0 { state.tab = t } })) {
                ForEach(Self.tabs, id: \.self) { t in
                    Label(title(t), systemImage: icon(t))
                        .badge(t == .incidents ? openIncidents : 0)
                        .frame(minHeight: 44)
                        .tag(t)
                }
            }
            .safeAreaInset(edge: .top, spacing: 0) { sidebarHeader }
            .safeAreaInset(edge: .bottom, spacing: 0) { sidebarAccount }
            .toolbar(removing: .sidebarToggle)
            .toolbar(.hidden, for: .navigationBar)
            .navigationSplitViewColumnWidth(min: 220, ideal: 260, max: 320)
        } detail: {
            root(state.tab).id(state.tab)
        }
        .navigationSplitViewStyle(.balanced)
    }

    /// Kenar çubuğunun üstü: işaret + bağlı panelin adı.
    private var sidebarHeader: some View {
        HStack(spacing: 10) {
            BrandMark(color: Theme.ink).frame(width: 28, height: 28)
            Text(state.account?.panelName ?? "Bekci").font(.headline).foregroundStyle(Theme.ink)
                .lineLimit(1).truncationMode(.middle)
            Spacer(minLength: 0)
        }
        .padding(.horizontal, 20).padding(.top, 16).padding(.bottom, 12)
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isHeader)
    }

    /// Kenar çubuğunun altı: hesap satırı, Daha fazla > Hesap ekranını açar.
    @ViewBuilder
    private var sidebarAccount: some View {
        if let a = state.account {
            Button {
                state.tab = .more
                state.showAccount = true
            } label: {
                HStack(spacing: 12) {
                    AccountInitials(username: a.username)
                    VStack(alignment: .leading, spacing: 1) {
                        Text(a.username).font(.body).foregroundStyle(Theme.ink).lineLimit(1)
                        Text(a.roleName).font(.system(size: 13)).foregroundStyle(TK.ink2).lineLimit(1)
                    }
                    Spacer(minLength: 0)
                }
                .padding(.horizontal, 20).frame(minHeight: 58)
                .contentShape(Rectangle())
                .accessibilityElement(children: .combine)
            }
            .buttonStyle(.plain)
            .padding(.bottom, 8)
            .accessibilityIdentifier("sidebar.account")
        }
    }

    @ViewBuilder
    private func root(_ t: AppState.Tab) -> some View {
        switch t {
        case .status: StatusView()
        case .monitors: MonitorsTab()
        case .incidents: IncidentsView()
        case .servers: ServersView()
        case .more: MoreView()
        }
    }

    private func title(_ t: AppState.Tab) -> String {
        switch t {
        case .status: return L("tab.status")
        case .monitors: return L("tab.monitors")
        case .incidents: return L("tab.incidents")
        case .servers: return L("tab.servers")
        case .more: return L("tab.more")
        }
    }

    private func icon(_ t: AppState.Tab) -> String {
        switch t {
        case .status: return "waveform.path.ecg"
        case .monitors: return "list.bullet"
        case .incidents: return "exclamationmark.bubble"
        case .servers: return "server.rack"
        case .more: return "ellipsis.circle"
        }
    }
}
