import SwiftUI

/// The password, with why a server refused it below.
struct PasswordField: View {
    let title: LocalizedStringKey
    @Bindable var addition: AccountAddition

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            SecureField(title, text: $addition.draft.password)
            if let problem = addition.passwordProblem {
                PasswordProblem(text: problem)
            }
        }
    }
}
