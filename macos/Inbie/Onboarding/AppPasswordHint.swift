import InbieMail
import SwiftUI

/// Where to make the app password a provider asks for instead of the account's own password.
struct AppPasswordHint: View {
    let provider: MailProvider

    private static let googleAppPasswords = URL(string: "https://myaccount.google.com/apppasswords")
    private static let appleAccount = URL(string: "https://account.apple.com/account/manage")

    var body: some View {
        switch provider {
        case .gmail:
            hint("Gmail needs an App Password.", link: "Open Google App Passwords ↗", url: Self.googleAppPasswords)
        case .iCloud:
            hint("iCloud Mail needs an app-specific password.", link: "Open Apple Account ↗", url: Self.appleAccount)
        case .other:
            EmptyView()
        }
    }

    @ViewBuilder
    private func hint(_ text: LocalizedStringKey, link: LocalizedStringKey, url: URL?) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(text)
                .foregroundStyle(.secondary)
            if let url {
                Link(link, destination: url)
            }
        }
        .font(.callout)
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}
