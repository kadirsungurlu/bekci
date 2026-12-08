import SwiftUI

struct AccountView: View {
    @Environment(AppState.self) private var state
    @State private var confirm = false
    /// Daha fazla sekmesinin içinde gösterilirken kendi NavigationStack'i olmaz.
    var embedded = false

    var body: some View {
        if embedded { content } else { NavigationStack { content } }
    }

    private var content: some View {
            List {
                if let a = state.account {
                    Section {
                        row(L("account.panel"), a.demo ? L("demo.panelName") : a.address)
                        row(L("account.user"), a.username)
                        row(L("account.role"), roleName(a))
                        row(L("account.device"), a.deviceName)
                        row(L("account.version"), a.panelVersion)
                    }
                    if a.demo {
                        Section {
                            Picker(L("account.demoScenario"), selection: Binding(
                                get: { state.demoScenario },
                                set: { state.setDemoScenario($0) })) {
                                Text(L("demo.scenario.calm")).tag(DemoAPI.Scenario.calm)
                                Text(L("demo.scenario.problem")).tag(DemoAPI.Scenario.problem)
                            }
                            .frame(minHeight: 44)
                        } footer: {
                            Text(L("account.demoScenarioFooter"))
                        }
                    }
                    Section {
                        Button(role: .destructive) { confirm = true } label: {
                            Text(a.demo ? L("account.exitDemo") : L("account.signOut"))
                                .frame(minHeight: 44, alignment: .leading)
                        }
                    } footer: {
                        Text(a.demo ? L("account.demoFooter") : L("account.signOutFooter"))
                    }
                }
            }
            .listStyle(.insetGrouped)
            .navigationTitle(L("tab.account"))
            .confirmationDialog(L("account.signOutConfirm"), isPresented: $confirm, titleVisibility: .visible) {
                Button(L("account.signOut"), role: .destructive) { Task { await state.signOut() } }
                Button(L("common.cancel"), role: .cancel) {}
            }
    }

    private func roleName(_ a: Account) -> String {
        if a.readOnly { return L("role.readOnly") }
        switch a.role {
        case "admin": return L("role.admin")
        case "editor": return L("role.editor")
        default: return L("role.viewer")
        }
    }

    private func row(_ k: String, _ v: String) -> some View {
        HStack(alignment: .firstTextBaseline) {
            Text(k)
            Spacer(minLength: 16)
            Text(v).foregroundStyle(.secondary).multilineTextAlignment(.trailing).lineLimit(2)
        }
        .accessibilityElement(children: .combine)
    }
}
