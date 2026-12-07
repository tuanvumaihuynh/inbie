import SwiftUI

/// A password, with a Show button that reveals what was typed.
struct PasswordField: View {
    let title: LocalizedStringKey
    var prompt: LocalizedStringKey = "Required"
    @Binding var password: String
    @State private var isShown = false

    var body: some View {
        HStack(spacing: 4) {
            Group {
                if isShown {
                    TextField(title, text: $password, prompt: Text(prompt))
                        .autocorrectionDisabled()
                } else {
                    SecureField(title, text: $password, prompt: Text(prompt))
                }
            }
            .labelsHidden()
            Button(isShown ? "Hide" : "Show") {
                isShown.toggle()
            }
            .buttonStyle(.borderless)
            .font(.callout)
            .foregroundStyle(.secondary)
            .help(isShown ? "Hide the password" : "Show the password")
        }
    }
}
