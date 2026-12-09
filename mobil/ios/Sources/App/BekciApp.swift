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

    var body: some View {
        @Bindable var s = state
        TabView(selection: $s.tab) {
            StatusView()
                .tabItem { Label(L("tab.status"), systemImage: "waveform.path.ecg") }
                .tag(AppState.Tab.status)
            MonitorsTab()
                .tabItem { Label(L("tab.monitors"), systemImage: "list.bullet") }
                .tag(AppState.Tab.monitors)
            IncidentsView()
                .tabItem { Label(L("tab.incidents"), systemImage: "exclamationmark.bubble") }
                .badge(state.incidents.filter { $0.isOpen && !$0.isAcked }.count)
                .tag(AppState.Tab.incidents)
            ServersView()
                .tabItem { Label(L("tab.servers"), systemImage: "server.rack") }
                .tag(AppState.Tab.servers)
            MoreView()
                .tabItem { Label(L("tab.more"), systemImage: "ellipsis.circle") }
                .tag(AppState.Tab.more)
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
}
