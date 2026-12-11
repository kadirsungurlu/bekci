import Foundation
import Security

/// Cihaz belirteci yalnız Keychain'de tutulur (bu cihaza özel, ilk kilit açılışından sonra erişilir).
/// Ortak erişim grubunda yazılır; widget aynı belirteçle /api/mobile/home ister.
enum Keychain {
    private static let service = "app.kadir.bekci.token"
    /// project.yml: keychain-access-groups = $(AppIdentifierPrefix)app.kadir.bekci.shared
    static let sharedGroup = "6R984FTPZ7.app.kadir.bekci.shared"

    static func set(_ value: String, for account: String) {
        let base: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
        ]
        SecItemDelete(base as CFDictionary)
        var add = base
        add[kSecValueData as String] = Data(value.utf8)
        add[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        var shared = add
        shared[kSecAttrAccessGroup as String] = sharedGroup
        // İmzasız derlemede (simülatör testleri) ortak grup yetkisi yoktur: varsayılan gruba düşülür.
        if SecItemAdd(shared as CFDictionary, nil) != errSecSuccess {
            SecItemAdd(add as CFDictionary, nil)
        }
    }

    static func get(_ account: String) -> String? {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
            kSecReturnData as String: true,
            kSecMatchLimit as String: kSecMatchLimitOne,
        ]
        var out: CFTypeRef?
        guard SecItemCopyMatching(query as CFDictionary, &out) == errSecSuccess,
              let data = out as? Data else { return nil }
        return String(data: data, encoding: .utf8)
    }

    /// Bu servisin tüm kayıtları (belirteçler, widget hesabı/özeti, bekleyen iptaller), her erişim grubunda.
    static func deleteAll() {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
        ]
        SecItemDelete(query as CFDictionary)
    }

    static func delete(_ account: String) {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
        ]
        SecItemDelete(query as CFDictionary)
    }
}
