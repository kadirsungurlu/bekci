import SwiftUI

/// Daha fazla > Hesap > Bu cihaz (MOBIL-TASARIM-2 4.1): erişim düzeyi, yönetimi aç (parola + Face ID) /
/// kapat (onaysız), onay anahtarı, diğer cihazlar ve kaldırma (imzalı). Panel features.mobile_manage
/// vermiyorsa yalnız cihaz bilgisi görünür.
struct DeviceView: View {
    @Environment(AppState.self) private var state
    @State private var devices: [MobileDeviceItem] = []
    @State private var loaded = false
    @State private var error: String?
    @State private var askPassword: PasswordPurpose?
    @State private var password = ""
    @State private var busy = false

    enum PasswordPurpose: Identifiable { case enable, renewKey; var id: Self { self } }

    private var supported: Bool { state.features?.mobileManage != nil }
    private var panelAllows: Bool { state.features?.mobileManage == true }

    var body: some View {
        List {
            if let a = state.account {
                Section {
                    row(L("account.device"), a.deviceName)
                    row(L("device.level"), Self.levelName(a))
                    if supported, state.features?.confirmSig == true {
                        row(L("device.key"), keyText(a))
                    }
                } footer: {
                    Text(levelFooter(a))
                }
                if supported { actions(a) }
                if supported, !others.isEmpty { othersSection }
            }
            if let error {
                Section { Text(error).font(.footnote).foregroundStyle(Theme.down) }
            }
        }
        .listStyle(.insetGrouped)
        .navigationTitle(L("more.device"))
        .navigationBarTitleDisplayMode(.inline)
        .task { await load() }
        .refreshable { await load() }
        .alert(askPassword == .enable ? L("device.enableTitle") : L("device.renewTitle"),
               isPresented: Binding(get: { askPassword != nil }, set: { if !$0 { askPassword = nil } }),
               presenting: askPassword) { p in
            SecureField(L("signin.password"), text: $password)
            Button(L("common.continue")) { continueWithPassword(p) }
            Button(L("common.cancel"), role: .cancel) { password = "" }
        } message: { p in
            Text(p == .enable ? L("device.enableMessage") : L("device.renewMessage"))
        }
    }

    // MARK: Bölümler

    @ViewBuilder
    private func actions(_ a: Account) -> some View {
        Section {
            if a.access == "manage" {
                Button(L("device.disable")) { disable() }
                    .disabled(busy)
                    .frame(minHeight: 44, alignment: .leading)
            } else if a.canAct && panelAllows {
                Button(L("device.enable")) { askPassword = .enable }
                    .disabled(busy)
                    .frame(minHeight: 44, alignment: .leading)
            }
            if state.features?.confirmSig == true, !a.demo, !ConfirmKey.exists(for: a.keychainKey) {
                Button(L("device.renewKey")) { askPassword = .renewKey }
                    .frame(minHeight: 44, alignment: .leading)
            }
        } footer: {
            if !panelAllows { Text(L("device.panelOff")) }
        }
    }

    private var others: [MobileDeviceItem] {
        devices.filter { $0.current != true && ($0.revokedAt ?? 0) == 0 && $0.id != state.account?.deviceId }
    }

    private var othersSection: some View {
        Section {
            ForEach(others) { d in
                HStack(alignment: .center, spacing: 12) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(d.name).font(.body).lineLimit(1)
                        Text(subtitle(d)).font(.footnote).foregroundStyle(.secondary).lineLimit(1)
                    }
                    Spacer(minLength: 8)
                    Button(L("device.remove")) { confirmRemove(d) }
                        .buttonStyle(.borderless)
                        .foregroundStyle(Theme.down)
                        .frame(minWidth: 44, minHeight: 44)
                }
                .accessibilityElement(children: .combine)
                .accessibilityAction(named: L("device.remove")) { confirmRemove(d) }
            }
        } header: {
            Text(L("device.others"))
        }
    }

    // MARK: Eylemler

    private func load() async {
        guard supported, let api = state.api else { return }
        do {
            devices = try await api.mobileDevices()
            if let cur = devices.first(where: { $0.current == true }) { state.updateAccess(cur.access) }
            error = nil
        } catch {
            self.error = AppState.errorText(error)
        }
        loaded = true
    }

    private func disable() {
        guard let api = state.api else { return }
        busy = true
        Task {
            defer { busy = false }
            do {
                let d = try await api.setManage(on: false, password: "", signer: nil)
                state.updateAccess(d?.access ?? "respond")
                error = nil
            } catch { self.error = AppState.errorText(error) }
        }
    }

    private func continueWithPassword(_ p: PasswordPurpose) {
        let pw = password
        password = ""
        guard !pw.isEmpty else { return }
        switch p {
        case .renewKey:
            Task {
                busy = true
                defer { busy = false }
                error = await state.renewConfirmKey(password: pw)
                await load()
            }
        case .enable:
            guard let api = state.api else { return }
            state.confirming = ConfirmRequest(title: L("device.enableConfirmTitle"), detail: L("device.enableConfirmDetail"),
                                              verb: L("confirm.verb.enable"), destructive: false) { signer in
                let d = try await api.setManage(on: true, password: pw, signer: signer)
                state.updateAccess(d?.access ?? "manage")
            }
        }
    }

    private func confirmRemove(_ d: MobileDeviceItem) {
        guard let api = state.api else { return }
        state.confirming = ConfirmRequest(title: L("device.removeTitle", d.name), detail: L("device.removeDetail"),
                                          verb: L("confirm.verb.remove"), destructive: true) { signer in
            try await api.revokeOtherDevice(id: d.id, signer: signer)
            devices.removeAll { $0.id == d.id }
        }
    }

    // MARK: Yardımcılar

    static func levelName(_ a: Account) -> String {
        if a.readOnly || a.access == "watch" || a.role == "viewer" { return L("access.watch") }
        return a.access == "manage" ? L("access.manage") : L("access.respond")
    }

    private func levelFooter(_ a: Account) -> String {
        if a.readOnly || a.access == "watch" { return L("access.watchHint") }
        return a.access == "manage" ? L("access.manageHint") : L("access.respondHint")
    }

    private func keyText(_ a: Account) -> String {
        if a.demo { return L("device.keyOn") }
        return ConfirmKey.exists(for: a.keychainKey) ? L("device.keyOn") : L("device.keyOff")
    }

    private func subtitle(_ d: MobileDeviceItem) -> String {
        let level = d.access == "manage" ? L("access.manage") : (d.access == "watch" ? L("access.watch") : L("access.respond"))
        guard let t = d.lastUsedAt, t > 0 else { return level }
        return L("device.lastUsed", level, Fmt.relative(t, now: state.now))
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
