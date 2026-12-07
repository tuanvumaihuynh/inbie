import Foundation
import InbieMail

/// One mail server as it is typed into a form.
public struct ServerDraft: Sendable, Hashable {
    public enum Service: Sendable, Hashable {
        case imap
        case smtp

        public func defaultPort(_ security: ConnectionSecurity) -> Int {
            switch (self, security) {
            case (.imap, .tls): 993
            case (.imap, .startTLS): 143
            case (.smtp, .tls): 465
            case (.smtp, .startTLS): 587
            }
        }
    }

    public let service: Service
    public var host = ""
    /// Text, so the form knows what is in the field at every keystroke.
    public var port: String
    public var security = ConnectionSecurity.tls {
        didSet {
            // A port the person chose stays.
            if port == String(service.defaultPort(oldValue)) {
                port = String(service.defaultPort(security))
            }
        }
    }

    public init(_ service: Service) {
        self.service = service
        port = String(service.defaultPort(.tls))
    }

    var trimmedHost: String {
        host.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    var trimmedPort: String {
        port.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    var portNumber: Int32? {
        guard let number = Int32(trimmedPort), (1...65535).contains(number)
        else {
            return nil
        }
        return number
    }
}
