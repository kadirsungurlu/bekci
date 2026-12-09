import SwiftUI

struct AccountView: View {
    @Environment(AppState.self) private var state
    @State private var confirm = false
    @State private var confirmRemove = false
    @State private var confirmDelete = false
    @State private var removing = false
    @State private var removeFailed = false
    @State private var goUsers = false
    @Environment(\.openURL) private var openURL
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
                    if !a.demo {
                        Section {
                            Button(role: .destructive) { confirmRemove = true } label: {
                                Text(L("account.removeDevice")).frame(minHeight: 44, alignment: .leading)
                            }
                            .disabled(removing)
                        } footer: {
                            Text(L("account.removeDeviceFooter"))
                        }
                    }
                    Section {
                        Button(role: .destructive) { confirmDelete = true } label: {
                            Text(L("account.delete")).frame(minHeight: 44, alignment: .leading)
                        }
                    } footer: {
                        Text(L("account.deleteFooter"))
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
            .confirmationDialog(L("account.removeDeviceConfirm"), isPresented: $confirmRemove, titleVisibility: .visible) {
                Button(L("account.removeDevice"), role: .destructive) { remove() }
                Button(L("common.cancel"), role: .cancel) {}
            } message: {
                Text(L("account.removeDeviceMessage"))
            }
            .alert(L("account.removeDeviceFailed"), isPresented: $removeFailed) {
                Button(L("common.close"), role: .cancel) {}
            } message: {
                Text(L("account.removeDeviceFailedMessage"))
            }
            .confirmationDialog(L("account.deleteConfirm"), isPresented: $confirmDelete, titleVisibility: .visible) {
                if state.canAdmin {
                    Button(L("account.deleteGoUsers")) { goUsers = true }
                } else if let u = webAccountURL {
                    Button(L("account.deleteOpenWeb")) { openURL(u) }
                }
                Button(L("common.cancel"), role: .cancel) {}
            } message: {
                Text(state.isAdmin ? L("account.deleteMessageAdmin") : L("account.deleteMessage"))
            }
            .navigationDestination(isPresented: $goUsers) { UsersListView() }
    }

    /// Panelin web hesabı sayfası (yönetici olmayan kullanıcı silme isteğini oradan iletir).
    private var webAccountURL: URL? {
        guard let a = state.account, !a.demo else { return nil }
        let base = a.address.hasSuffix("/") ? String(a.address.dropLast()) : a.address
        return URL(string: base + "/#/settings/account")
    }

    private func remove() {
        removing = true
        Task {
            let ok = await state.removeDevice()
            removing = false
            if !ok { removeFailed = true }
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
