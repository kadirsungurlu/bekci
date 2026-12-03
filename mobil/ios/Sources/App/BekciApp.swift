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
        }
    }
}

struct RootView: View {
    @Environment(AppState.self) private var state

    var body: some View {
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

struct MainTabs: View {
    @Environment(AppState.self) private var state

    var body: some View {
        @Bindable var s = state
        TabView(selection: $s.tab) {
            StatusView()
                .tabItem { Label(L("tab.status"), systemImage: "waveform.path.ecg") }
                .tag(AppState.Tab.status)
            IncidentsView()
                .tabItem { Label(L("tab.incidents"), systemImage: "exclamationmark.bubble") }
                .badge(state.incidents.filter { $0.isOpen && !$0.isAcked }.count)
                .tag(AppState.Tab.incidents)
            ServersView()
                .tabItem { Label(L("tab.servers"), systemImage: "server.rack") }
                .tag(AppState.Tab.servers)
            AccountView()
                .tabItem { Label(L("tab.account"), systemImage: "person.crop.circle") }
                .tag(AppState.Tab.account)
        }
        .tint(Theme.ink)
    }
}
