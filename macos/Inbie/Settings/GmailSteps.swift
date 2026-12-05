import SwiftUI

struct GmailSteps: View {
    @Bindable var addition: AccountAddition
    @Environment(\.openURL) private var openURL

    private static let twoStepVerification = URL(string: "https://myaccount.google.com/signinoptions/twosv")
    private static let appPasswords = URL(string: "https://myaccount.google.com/apppasswords")

    var body: some View {
        Section("Gmail needs an App Password") {
            GmailStep(number: 1, title: "Turn on 2-Step Verification") {
                Text("App Passwords need it on your Google Account.")
                    .font(.callout)
                    .foregroundStyle(.secondary)
                Button("Open 2-Step Verification") {
                    open(Self.twoStepVerification)
                }
            }
            GmailStep(number: 2, title: "Create an App Password") {
                Text("Name it Inbie, then copy the 16-letter password.")
                    .font(.callout)
                    .foregroundStyle(.secondary)
                Button("Open App Passwords") {
                    open(Self.appPasswords)
                }
            }
            GmailStep(number: 3, title: "Paste the App Password") {
                SecureField("App Password", text: $addition.draft.password, prompt: Text("App Password"))
                    .labelsHidden()
                    .textFieldStyle(.roundedBorder)
                if let problem = addition.passwordProblem {
                    PasswordProblem(text: problem)
                }
            }
        }
    }

    private func open(_ url: URL?) {
        if let url {
            openURL(url)
        }
    }
}
