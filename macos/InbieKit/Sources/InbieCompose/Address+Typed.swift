import Foundation
import InbieMail

extension Address {
    /// The comma-separated recipients in `text`, or nil unless every one looks like an address.
    public static func list(typed text: String) -> [Address]? {
        let entries = text.split(separator: ",")
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
        let addresses = entries.compactMap { Address(typed: $0) }
        return !addresses.isEmpty && addresses.count == entries.count ? addresses : nil
    }

    /// The comma-separated recipients in `text` that look like addresses, skipping the rest.
    public static func completeList(typed text: String) -> [Address] {
        text.split(separator: ",")
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .compactMap { Address(typed: $0) }
    }

    /// The recipients as `list(typed:)` reads them back.
    public static func typedList(_ addresses: [Address]) -> String {
        addresses.map { address in
            guard let name = address.name, !name.contains(where: { ",<>".contains($0) }) else {
                return address.email
            }
            return "\(name) <\(address.email)>"
        }
        .joined(separator: ", ")
    }

    /// One recipient, as `a@b.test` or `Name <a@b.test>`.
    private init?(typed entry: String) {
        var name: String?
        var email = entry
        if let match = entry.wholeMatch(of: /(.*)<(.*)>/) {
            let typedName = match.1.trimmingCharacters(in: .whitespaces)
            name = typedName.isEmpty ? nil : typedName
            email = match.2.trimmingCharacters(in: .whitespaces)
        }
        guard email.wholeMatch(of: /[^@\s<>]+@[^@\s<>]+\.[^@\s<>]+/) != nil else {
            return nil
        }
        self.init(name: name, email: email)
    }
}
