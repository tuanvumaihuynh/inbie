import InbieMail

extension MailProvider {
    private static let gmailDomains: Set = ["gmail.com", "googlemail.com"]
    private static let iCloudDomains: Set = ["icloud.com", "me.com", "mac.com"]

    /// The provider an address at `domain` surely belongs to, before any lookup. Nil for every other
    /// domain, which may still turn out to be Gmail, as Google Workspace does.
    public static func known(forDomain domain: String) -> MailProvider? {
        let domain = domain.lowercased()
        if gmailDomains.contains(domain) {
            return .gmail
        }
        if iCloudDomains.contains(domain) {
            return .iCloud
        }
        return nil
    }
}
