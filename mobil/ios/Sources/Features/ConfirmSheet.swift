import SwiftUI

/// Geri alınamayan ya da yetki genişleten eylem (MOBIL-TASARIM-2 4.2, taslak "Silme onayı, Face ID").
/// run, imzalayıcıyı alır; eski panelde ya da örnek panelde imzalayıcı nil'dir.
struct ConfirmRequest: Identifiable {
    let id = UUID()
    var title: String
    /// Ne kaybolacak / ne değişecek.
    var detail: String
    /// Düğmedeki eylem: "sil", "kaldır", "aç".
    var verb: String
    var destructive: Bool
    /// İsteğe bağlı silinecek geçmiş: gün başına 0 sorunsuz, 1 kısmi, 2 kesinti (eskiden yeniye).
    var history: [Int]? = nil
    var run: @MainActor (ConfirmSigner?) async throws -> Void

    /// Ekran görüntüsü ve örnek panel için izleyici silme onayı (taslaktaki örnek).
    static func monitorDeleteSample(name: String) -> ConfirmRequest {
        let days = (0..<90).map { i in i == 31 || i == 77 ? 2 : (i == 12 || i == 58 ? 1 : 0) }
        return ConfirmRequest(title: L("confirm.monitorDelete.title", name),
                              detail: L("confirm.monitorDelete.detail", 14, Fmt.countWord(2)),
                              verb: L("confirm.verb.delete"), destructive: true, history: days) { _ in }
    }
}

extension AppState {
    enum ConfirmOutcome: Equatable { case done, cancelled, renewKey, failed(String) }

    /// Onaylanan eylemi çalıştırır. Panel imza istiyorsa (features.confirm_sig) Secure Enclave anahtarıyla imzalar.
    func runConfirmed(_ r: ConfirmRequest) async -> ConfirmOutcome {
        guard let acc = account else { return .cancelled }
        var signer: ConfirmSigner?
        if !acc.demo, features?.confirmSig == true, ConfirmKey.exists(for: acc.keychainKey) {
            signer = ConfirmKey.Signer(account: acc.keychainKey, reason: r.title)
        }
        do {
            try await r.run(signer)
            return .done
        } catch let e as ConfirmKey.Failure {
            switch e {
            case .cancelled: return .cancelled
            case .unavailable: return .renewKey
            case .failed: return .failed(L("err.confirm"))
            }
        } catch BekciError.confirmRequired(let reason) {
            if reason == "no_key" || reason == "invalid" { return .renewKey }
            return .failed(reason == "expired" ? L("err.confirmClock") : L("err.confirm"))
        } catch BekciError.forbidden(.some("mobile_manage_off")) {
            confirming = nil
            manageOffNotice = true
            return .cancelled
        } catch {
            return .failed(Self.errorText(error))
        }
    }

    /// Parolayla yeni onay anahtarı üretip panele kaydeder (biyometri değişince ya da anahtar yoksa).
    func renewConfirmKey(password: String) async -> String? {
        guard let acc = account, let api else { return L("err.network") }
        if acc.demo { return nil }
        guard let key = ConfirmKey.create(for: acc.keychainKey) else { return L("err.noPasscode") }
        do { try await api.registerConfirmKey(key: key, password: password) } catch {
            ConfirmKey.delete(for: acc.keychainKey)
            if case .server? = error as? BekciError { return L("err.password") }
            return Self.errorText(error)
        }
        return nil
    }

    /// Cihaz düzeyi değişince hesabı günceller.
    func updateAccess(_ access: String?) {
        guard var acc = account, let access, acc.access != access else { return }
        acc.access = access
        account = acc
        if !acc.demo { persist(acc) }
    }

    static func errorText(_ e: Error) -> String {
        switch e as? BekciError {
        case .forbidden(.some("mobile_scope")): return L("err.mobileScope")
        case .forbidden(.some("mobile_manage_off")): return L("err.manageOff")
        case .forbidden: return L("err.forbidden")
        case .unauthorized: return L("err.credentials")
        case .rateLimited: return L("err.rate")
        case .server(let m): return m
        default: return L("err.network")
        }
    }
}

/// Ortak onay alt sayfası: başlık, kaybolacaklar, isteğe bağlı geçmiş şeridi, işlem kaydı satırı,
/// "Face ID ile <eylem>" ve Vazgeç. İmza anahtarı geçersizse parolayla yenileyip yeniden dener.
struct ConfirmSheet: View {
    @Environment(AppState.self) private var state
    @Environment(\.dismiss) private var dismiss
    let request: ConfirmRequest
    @State private var busy = false
    @State private var error: String?
    @State private var needPassword = false
    @State private var password = ""

    var body: some View {
        GeometryReader { geo in
        ScrollView {
            VStack(spacing: 8) {
                card
                Button(action: primary) {
                    HStack(spacing: 10) {
                        if busy { ProgressView().tint(.white) } else {
                            Image(systemName: bioIcon).font(.title3)
                            Text(needPassword ? L("confirm.renewAnd", request.verb) : L("confirm.button", bioName, request.verb))
                        }
                    }
                }
                .buttonStyle(ConfirmButtonStyle(tone: request.destructive ? Theme.down : Theme.ink))
                .disabled(busy || (needPassword && password.isEmpty))
                Button(L("common.cancel")) { dismiss() }
                    .buttonStyle(ConfirmButtonStyle(tone: nil))
                    .disabled(busy)
            }
            .padding(.horizontal, 8)
            .padding(.top, 16)
            .padding(.bottom, 8)
            .frame(maxWidth: .infinity, minHeight: geo.size.height, alignment: .bottom)
        }
        .defaultScrollAnchor(.bottom)
        .scrollBounceBehavior(.basedOnSize)
        }
        // Taslak: arka ekran karartılır, kartlar doğrudan üstünde (sistem sayfasının cam katmanı yok).
        .background {
            Color.black.opacity(0.32).ignoresSafeArea()
                .onTapGesture { if !busy { dismiss() } }
                .accessibilityHidden(true)
        }
        .presentationBackground(.clear)
        .presentationDragIndicator(.hidden)
        .interactiveDismissDisabled(busy)
    }

    private var card: some View {
        VStack(alignment: .leading, spacing: 0) {
            Text(request.title)
                .font(.system(size: 22, weight: .semibold))
                .fixedSize(horizontal: false, vertical: true)
                .padding(.bottom, 6)
                .accessibilityAddTraits(.isHeader)
            Text(request.detail)
                .font(.system(size: 15)).foregroundStyle(TK.ink2)
                .fixedSize(horizontal: false, vertical: true)
                .padding(.bottom, 14)
            if let h = request.history, !h.isEmpty {
                HistoryStrip(days: h)
                HStack {
                    Text(Date().addingTimeInterval(-Double(h.count - 1) * 86400).formatted(.dateTime.day().month(.wide)))
                    Spacer()
                    Text(L("confirm.historyLabel"))
                    Spacer()
                    Text(L("confirm.today"))
                }
                .font(.system(size: 13)).foregroundStyle(TK.ink2)
                .padding(.top, 4)
                .accessibilityHidden(true)
            }
            if let a = state.account {
                Text(L("confirm.audit", a.username, a.deviceName))
                    .font(.system(size: 13)).foregroundStyle(TK.ink2)
                    .padding(.top, 14)
            }
            if needPassword {
                VStack(alignment: .leading, spacing: 6) {
                    Text(L("confirm.renewHint")).font(.footnote).foregroundStyle(.secondary)
                    SecureField(L("signin.password"), text: $password)
                        .textContentType(.password)
                        .padding(12).frame(minHeight: 48)
                        .background(Theme.quiet, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                }
                .padding(.top, 14)
            }
            if let error {
                Text(error).font(.footnote).foregroundStyle(Theme.down).padding(.top, 10)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.init(top: 22, leading: 20, bottom: 18, trailing: 20))
        .background(TK.surface, in: RoundedRectangle(cornerRadius: 28, style: .continuous))
    }

    private var bioName: String { state.account?.demo == true ? "Face ID" : ConfirmKey.biometryName }
    private var bioIcon: String {
        switch bioName {
        case "Face ID": return "faceid"
        case "Touch ID": return "touchid"
        case "Optic ID": return "opticid"
        default: return "lock"
        }
    }

    private func primary() {
        error = nil
        busy = true
        Task {
            defer { busy = false }
            if needPassword {
                if let e = await state.renewConfirmKey(password: password) { error = e; return }
                needPassword = false
                password = ""
            }
            switch await state.runConfirmed(request) {
            case .done: dismiss()
            case .cancelled: break
            case .renewKey: needPassword = true
            case .failed(let m): error = m
            }
        }
    }
}

/// Onay sayfasının 56 pt düğmesi: tone nil ise sakin (Vazgeç).
private struct ConfirmButtonStyle: ButtonStyle {
    var tone: Color?
    @Environment(\.isEnabled) private var isEnabled

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.system(size: 18, weight: .semibold))
            .foregroundStyle(tone == nil ? Theme.ink : (tone == Theme.ink ? TK.btnOn : .white))
            .frame(maxWidth: .infinity, minHeight: 56)
            .background(RoundedRectangle(cornerRadius: 18, style: .continuous).fill(tone ?? TK.surface))
            .opacity(isEnabled ? (configuration.isPressed ? 0.8 : 1) : 0.45)
    }
}

/// Silinecek geçmiş: gün başına bir çubuk; kesinti tam boy, kısmi turuncu, sorunsuz soluk.
struct HistoryStrip: View {
    var days: [Int]

    var body: some View {
        Canvas { ctx, size in
            let w = size.width / CGFloat(days.count)
            for (i, v) in days.enumerated() {
                // Taslak: sorunsuz gün 10 pt, çizgi rengi .22; uyarı/kesinti tam 16 pt.
                let h: CGFloat = v > 0 ? size.height : 10
                let r = CGRect(x: CGFloat(i) * w + 0.4, y: (size.height - h) / 2, width: max(w - 0.8, 0.5), height: h)
                let color: Color = v == 2 ? Theme.down : (v == 1 ? Theme.degraded : TK.line.opacity(0.22))
                ctx.fill(Path(roundedRect: r, cornerRadius: 1), with: .color(color))
            }
        }
        .frame(height: 16)
        .accessibilityElement()
        .accessibilityLabel(L("confirm.historyA11y", days.count, days.filter { $0 == 2 }.count, days.filter { $0 == 1 }.count))
    }
}
