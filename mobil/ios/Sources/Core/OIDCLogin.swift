import AuthenticationServices
import CryptoKit
import Foundation
import UIKit

/// SSO (OIDC) mobil girişi (503): ASWebAuthenticationSession ile /api/mobile/oidc/start,
/// bekci://oidc?code=... dönüşü, sonra POST /api/mobile/oidc/exchange (PKCE S256 doğrulayıcı).
@MainActor
final class OIDCLogin: NSObject, ASWebAuthenticationPresentationContextProviding {
    enum Failure: Error { case cancelled, provider(String), invalid }

    private var session: ASWebAuthenticationSession?

    struct ExchangeBody: Encodable {
        var code: String
        var verifier: String
        var deviceName: String
        var platform = "ios"
        var appVersion: String
        var locale: String
        var access: String?
        var confirmKey: String?
        enum CodingKeys: String, CodingKey {
            case code, verifier, platform, locale, access
            case deviceName = "device_name"
            case appVersion = "app_version"
            case confirmKey = "confirm_key"
        }
    }

    static func verifier() -> String {
        var b = [UInt8](repeating: 0, count: 48)
        _ = SecRandomCopyBytes(kSecRandomDefault, b.count, &b)
        return base64url(Data(b))
    }

    static func challenge(_ verifier: String) -> String {
        base64url(Data(SHA256.hash(data: Data(verifier.utf8))))
    }

    private static func base64url(_ d: Data) -> String {
        d.base64EncodedString().replacingOccurrences(of: "+", with: "-")
            .replacingOccurrences(of: "/", with: "_").replacingOccurrences(of: "=", with: "")
    }

    /// Tarayıcı oturumunu açar, tek kullanımlık kodu döndürür.
    func authorize(base: URL, startPath: String?, challenge: String) async throws -> String {
        let path = (startPath?.isEmpty == false ? startPath! : "/api/mobile/oidc/start")
        guard var comps = URLComponents(url: base.appendingPathComponent(path), resolvingAgainstBaseURL: false) else { throw Failure.invalid }
        comps.queryItems = [
            .init(name: "redirect", value: "bekci://oidc"),
            .init(name: "challenge", value: challenge),
            .init(name: "challenge_method", value: "S256"),
        ]
        guard let url = comps.url else { throw Failure.invalid }
        return try await withCheckedThrowingContinuation { cont in
            let s = ASWebAuthenticationSession(url: url, callbackURLScheme: "bekci") { cb, err in
                if let err = err as? ASWebAuthenticationSessionError, err.code == .canceledLogin {
                    cont.resume(throwing: Failure.cancelled); return
                }
                guard let cb, let items = URLComponents(url: cb, resolvingAgainstBaseURL: false)?.queryItems else {
                    cont.resume(throwing: Failure.invalid); return
                }
                if let code = items.first(where: { $0.name == "code" })?.value, !code.isEmpty {
                    cont.resume(returning: code)
                } else {
                    cont.resume(throwing: Failure.provider(items.first(where: { $0.name == "error" })?.value ?? "server"))
                }
            }
            s.presentationContextProvider = self
            s.prefersEphemeralWebBrowserSession = false
            session = s
            if !s.start() { cont.resume(throwing: Failure.invalid) }
        }
    }

    nonisolated func presentationAnchor(for session: ASWebAuthenticationSession) -> ASPresentationAnchor {
        MainActor.assumeIsolated {
            UIApplication.shared.connectedScenes.compactMap { ($0 as? UIWindowScene)?.keyWindow }.first ?? ASPresentationAnchor()
        }
    }
}

extension BekciClient {
    func oidcExchange(_ body: OIDCLogin.ExchangeBody) async throws -> LoginResult {
        let data = try await request("POST", "/api/mobile/oidc/exchange", body: body)
        do { return try Wire.decoder.decode(LoginResult.self, from: data) } catch { throw BekciError.decoding }
    }
}
