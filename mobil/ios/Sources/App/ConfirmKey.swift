import Foundation
import Security
import LocalAuthentication
import CryptoKit

/// Onay anahtarı (MOBIL-TASARIM-2 4.2): Secure Enclave içinde P-256, panel başına bir tane.
/// Erişim: .privateKeyUsage + .biometryCurrentSet; biyometri yoksa .userPresence (cihaz parolası).
/// Biyometri değişince anahtar kullanılamaz; uygulama parolayla yenisini kaydeder.
enum ConfirmKey {
    enum Failure: Error, Equatable {
        case cancelled      // kullanıcı Face ID'yi kapattı
        case unavailable    // anahtar yok ya da biyometri değişti
        case failed(String)
    }

    private static func tag(_ account: String) -> Data { Data("app.kadir.bekci.onay.\(account)".utf8) }

    /// Bu cihazda biyometri var mı; düğme metni için tür.
    static var biometryName: String {
        let ctx = LAContext()
        var err: NSError?
        guard ctx.canEvaluatePolicy(.deviceOwnerAuthenticationWithBiometrics, error: &err) else { return L("confirm.passcode") }
        switch ctx.biometryType {
        case .touchID: return "Touch ID"
        case .opticID: return "Optic ID"
        default: return "Face ID"
        }
    }

    /// Yeni anahtar üretir (eskisini siler), açık anahtarı SPKI base64 döner. Cihazda parola yoksa nil.
    static func create(for account: String) -> String? {
        delete(for: account)
        let bio = LAContext().canEvaluatePolicy(.deviceOwnerAuthenticationWithBiometrics, error: nil)
        let flags: SecAccessControlCreateFlags = bio ? [.privateKeyUsage, .biometryCurrentSet] : [.privateKeyUsage, .userPresence]
        guard let access = SecAccessControlCreateWithFlags(nil, kSecAttrAccessibleWhenPasscodeSetThisDeviceOnly, flags, nil) else { return nil }
        var attrs: [String: Any] = [
            kSecAttrKeyType as String: kSecAttrKeyTypeECSECPrimeRandom,
            kSecAttrKeySizeInBits as String: 256,
            kSecPrivateKeyAttrs as String: [
                kSecAttrIsPermanent as String: true,
                kSecAttrApplicationTag as String: tag(account),
                kSecAttrAccessControl as String: access,
            ] as [String: Any],
        ]
        #if !targetEnvironment(simulator)
        attrs[kSecAttrTokenID as String] = kSecAttrTokenIDSecureEnclave
        #endif
        guard let priv = SecKeyCreateRandomKey(attrs as CFDictionary, nil),
              let pub = SecKeyCopyPublicKey(priv),
              let x963 = SecKeyCopyExternalRepresentation(pub, nil) as Data?,
              let spki = try? P256.Signing.PublicKey(x963Representation: x963).derRepresentation else { return nil }
        return spki.base64EncodedString()
    }

    static func delete(for account: String) {
        let q: [String: Any] = [kSecClass as String: kSecClassKey, kSecAttrApplicationTag as String: tag(account)]
        SecItemDelete(q as CFDictionary)
    }

    /// Tüm onay anahtarları (ilk açılış temizliği: önceki kurulumdan kalanlar).
    static func deleteAll() {
        let q: [String: Any] = [kSecClass as String: kSecClassKey,
                                kSecAttrKeyClass as String: kSecAttrKeyClassPrivate]
        SecItemDelete(q as CFDictionary)
    }

    static func exists(for account: String) -> Bool {
        let ctx = LAContext()
        ctx.interactionNotAllowed = true
        let q: [String: Any] = [kSecClass as String: kSecClassKey, kSecAttrApplicationTag as String: tag(account),
                                kSecUseAuthenticationContext as String: ctx, kSecReturnAttributes as String: true]
        let st = SecItemCopyMatching(q as CFDictionary, nil)
        return st == errSecSuccess || st == errSecInteractionNotAllowed
    }

    /// İmzalayıcı: imza anında Face ID ister (gerekçe metni sistem penceresinde).
    struct Signer: ConfirmSigner {
        let account: String
        let reason: String

        func sign(_ message: Data) async throws -> Data {
            let account = account, reason = reason
            return try await Task.detached(priority: .userInitiated) {
                let ctx = LAContext()
                ctx.localizedReason = reason
                let q: [String: Any] = [kSecClass as String: kSecClassKey, kSecAttrApplicationTag as String: ConfirmKey.tag(account),
                                        kSecAttrKeyClass as String: kSecAttrKeyClassPrivate, kSecReturnRef as String: true,
                                        kSecUseAuthenticationContext as String: ctx]
                var ref: CFTypeRef?
                let st = SecItemCopyMatching(q as CFDictionary, &ref)
                if st == errSecItemNotFound { throw Failure.unavailable }
                if st == errSecUserCanceled { throw Failure.cancelled }
                guard st == errSecSuccess, let ref else { throw Failure.failed("\(st)") }
                let key = ref as! SecKey
                var err: Unmanaged<CFError>?
                guard let sig = SecKeyCreateSignature(key, .ecdsaSignatureMessageX962SHA256, message as CFData, &err) as Data? else {
                    let e = err?.takeRetainedValue()
                    let code = e.map { CFErrorGetCode($0) } ?? 0
                    // LAError.userCancel (-2), appCancel (-9), systemCancel (-4)
                    if code == -2 || code == -4 || code == -9 || code == Int(errSecUserCanceled) { throw Failure.cancelled }
                    // biometryCurrentSet: parmak izi / yüz eklenince anahtar geçersiz
                    throw Failure.unavailable
                }
                return sig
            }.value
        }
    }
}
