import SwiftUI

struct SignInView: View {
    @Environment(AppState.self) private var state
    @State private var address = ""
    @State private var username = ""
    @State private var password = ""
    @State private var code = ""
    /// watch | respond | manage (MOBIL-TASARIM-2 4.1); varsayılan müdahale.
    @State private var access = "respond"
    @State private var challenge: String?
    @State private var busy = false
    @State private var oidc = OIDCLogin()
    @State private var error: String?
    /// http adresi için kullanıcının onayladığı adres; onay bekleyen giriş türü (güvenlik 3/3 D8).
    @State private var insecureOK: String?
    @State private var insecureAsk: InsecureAction?
    enum InsecureAction: Identifiable { case password, sso; var id: Self { self } }
    @FocusState private var focus: Field?
    enum Field { case address, username, password, code }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 20) {
                VStack(alignment: .leading, spacing: 8) {
                    BrandMark(color: Theme.ok)
                        .frame(height: 40)
                    Text(L("signin.title")).font(.largeTitle.weight(.bold))
                    Text(L("signin.subtitle")).font(.body).foregroundStyle(.secondary)
                }
                .padding(.top, 32)

                if let n = state.sessionNotice {
                    Text(n).font(.subheadline).foregroundStyle(Theme.degraded)
                }

                if challenge == nil {
                    field(L("signin.address"), text: $address, prompt: "panel.ornek.com", f: .address)
                        .keyboardType(.URL).textInputAutocapitalization(.never).autocorrectionDisabled()
                        .textContentType(.URL)
                    field(L("signin.username"), text: $username, prompt: "", f: .username)
                        .textInputAutocapitalization(.never).autocorrectionDisabled()
                        .textContentType(.username)
                    VStack(alignment: .leading, spacing: 6) {
                        Text(L("signin.password")).font(.subheadline).foregroundStyle(.secondary)
                        SecureField("", text: $password)
                            .textContentType(.password)
                            .focused($focus, equals: .password)
                            .padding(12).frame(minHeight: 48)
                            .background(Theme.surface, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                    }
                    VStack(alignment: .leading, spacing: 8) {
                        Text(L("signin.access")).font(.subheadline).foregroundStyle(.secondary)
                        Picker(L("signin.access"), selection: $access) {
                            Text(L("access.watch")).tag("watch")
                            Text(L("access.respond")).tag("respond")
                            Text(L("access.manageShort")).tag("manage")
                        }
                        .pickerStyle(.segmented)
                        .frame(minHeight: 44)
                        Text(accessHint).font(.footnote).foregroundStyle(.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                } else {
                    field(L("signin.code"), text: $code, prompt: "123456", f: .code)
                        .keyboardType(.numberPad).textContentType(.oneTimeCode)
                    Text(L("signin.codeHint")).font(.footnote).foregroundStyle(.secondary)
                }

                if let error {
                    Text(error).font(.subheadline).foregroundStyle(Theme.down)
                        .accessibilityLabel(error)
                }

                Button(action: submit) {
                    if busy { ProgressView() } else { Text(challenge == nil ? L("signin.button") : L("signin.verify")) }
                }
                .buttonStyle(ActionButtonStyle(prominent: true))
                .disabled(busy || !canSubmit)

                if challenge != nil {
                    Button(L("signin.back")) { challenge = nil; code = ""; error = nil }
                        .buttonStyle(ActionButtonStyle(prominent: false))
                } else {
                    Button(L("signin.sso")) { ssoLogin() }
                        .buttonStyle(ActionButtonStyle(prominent: false))
                        .disabled(busy)
                    Button(L("signin.demo")) { state.startDemo() }
                        .buttonStyle(ActionButtonStyle(prominent: false))
                    Text(L("signin.demoHint")).font(.footnote).foregroundStyle(.secondary)
                }
            }
            .padding(.horizontal, 20)
            .padding(.bottom, 32)
        }
        .scrollDismissesKeyboard(.interactively)
        .background(Theme.background.ignoresSafeArea())
        .alert(L("signin.http.title"), isPresented: Binding(get: { insecureAsk != nil }, set: { if !$0 { insecureAsk = nil } }),
               presenting: insecureAsk) { action in
            Button(L("signin.http.continue"), role: .destructive) {
                insecureOK = Wire.normalizeAddress(address)?.absoluteString
                if action == .password { submit() } else { ssoLogin() }
            }
            Button(L("common.cancel"), role: .cancel) {}
        } message: { _ in
            Text(L("signin.http.message"))
        }
    }

    /// http adresinde önce onay ister; onaylanmışsa ya da https ise true.
    private func insecureConfirmed(_ url: URL, _ action: InsecureAction) -> Bool {
        if Wire.isInsecure(url), insecureOK != url.absoluteString {
            insecureAsk = action
            return false
        }
        return true
    }

    private var accessHint: String {
        switch access {
        case "watch": return L("access.watchHint")
        case "manage": return L("access.manageHint")
        default: return L("access.respondHint")
        }
    }

    private var canSubmit: Bool {
        if challenge != nil { return code.count >= 6 }
        return !address.trimmingCharacters(in: .whitespaces).isEmpty && !username.isEmpty && !password.isEmpty
    }

    private func field(_ label: String, text: Binding<String>, prompt: String, f: Field) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(label).font(.subheadline).foregroundStyle(.secondary)
            TextField("", text: text, prompt: Text(prompt))
                .focused($focus, equals: f)
                .padding(12).frame(minHeight: 48)
                .background(Theme.surface, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
        }
    }

    private func submit() {
        error = nil
        if let u = Wire.normalizeAddress(address), !insecureConfirmed(u, .password) { return }
        busy = true
        Task {
            defer { busy = false }
            guard let url = Wire.normalizeAddress(address) else { error = L("err.address"); return }
            let client = BekciClient(baseURL: url, token: nil)
            let device = UIDevice.current.name
            let ver = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "1"
            let loc = Locale.current.language.languageCode?.identifier ?? "tr"
            do {
                let info: PanelInfo
                do { info = try await client.info() } catch BekciError.notFound {
                    let h = await client.healthz()
                    if h.alive {
                        self.error = h.version.map { L("err.noMobileVersion", $0) } ?? L("err.noMobile")
                    } else {
                        self.error = L("err.network")
                    }
                    return
                }
                if info.minAppApi > 1 { error = L("err.incompatible"); return }
                // Yeni panel: erişim düzeyi + onay anahtarı. Eski panel access/confirm_key alanlarını yok sayar.
                let readOnly = access == "watch"
                let acc: String? = info.features?.mobileManage != nil ? access : nil
                var key: String?
                if info.features?.confirmSig == true, access != "watch" {
                    key = ConfirmKey.create(for: url.absoluteString)
                }
                if let ch = challenge {
                    let r = try await client.login2FA(.init(challenge: ch, code: code, deviceName: device, appVersion: ver, locale: loc, readOnly: readOnly, access: acc, confirmKey: key))
                    state.completeLogin(address: url, info: info, result: r)
                } else {
                    let out = try await client.login(.init(username: username, password: password, deviceName: device, appVersion: ver, locale: loc, readOnly: readOnly, access: acc, confirmKey: key))
                    switch out {
                    case .done(let r): state.completeLogin(address: url, info: info, result: r)
                    case .twoFactor(let ch): challenge = ch
                    }
                }
            } catch {
                self.error = Self.message(error)
            }
        }
    }

    /// SSO: panelin OIDC sağlayıcısında tarayıcıyla giriş, dönüşte tek kullanımlık kod ile cihaz anahtarı.
    private func ssoLogin() {
        error = nil
        // Adres boşken düğme soluk (devre dışı) değil: koyu temada okunmuyordu. Basınca adrese yönlendir.
        if address.trimmingCharacters(in: .whitespaces).isEmpty {
            error = L("err.address"); focus = .address; return
        }
        if let u = Wire.normalizeAddress(address), !insecureConfirmed(u, .sso) { return }
        busy = true
        Task {
            defer { busy = false }
            guard let url = Wire.normalizeAddress(address) else { error = L("err.address"); return }
            let client = BekciClient(baseURL: url, token: nil)
            do {
                let info = try await client.info()
                guard info.features?.oidcMobile == true else { error = L("err.ssoOff"); return }
                let verifier = OIDCLogin.verifier()
                let code = try await oidc.authorize(base: url, startPath: info.oidcStart, challenge: OIDCLogin.challenge(verifier))
                var key: String?
                if info.features?.confirmSig == true, access != "watch" { key = ConfirmKey.create(for: url.absoluteString) }
                let r = try await client.oidcExchange(.init(
                    code: code, verifier: verifier, deviceName: UIDevice.current.name,
                    appVersion: Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "1",
                    locale: Locale.current.language.languageCode?.identifier ?? "tr",
                    access: info.features?.mobileManage != nil ? access : nil, confirmKey: key))
                state.completeLogin(address: url, info: info, result: r)
            } catch OIDCLogin.Failure.cancelled {
                return
            } catch OIDCLogin.Failure.provider(let c) {
                error = c == "no_account" ? L("err.ssoNoAccount") : L("err.ssoFailed")
            } catch BekciError.notFound {
                error = L("err.noMobile")
            } catch {
                self.error = Self.message(error)
            }
        }
    }

    static func message(_ e: Error) -> String {
        switch e as? BekciError {
        case .unauthorized: return L("err.credentials")
        case .rateLimited: return L("err.rate")
        case .incompatible: return L("err.incompatible")
        case .invalidAddress: return L("err.address")
        case .forbidden: return L("err.forbidden")
        case .decoding, .notFound: return L("err.noMobile")
        default: return L("err.network")
        }
    }
}
