import Foundation

/// bekci://olay/<id>, bekci://izleyici/<id>, bekci://sunucu/<id> (widget ve bildirim için).
enum DeepLink: Equatable {
    case incident(Int)
    case monitor(Int)
    case server(Int)

    init?(url: URL) {
        guard url.scheme?.lowercased() == "bekci", let host = url.host?.lowercased() else { return nil }
        let parts = url.path.split(separator: "/")
        guard let first = parts.first, let id = Int(first), id > 0 else { return nil }
        switch host {
        case "olay": self = .incident(id)
        case "izleyici": self = .monitor(id)
        case "sunucu": self = .server(id)
        default: return nil
        }
    }
}
