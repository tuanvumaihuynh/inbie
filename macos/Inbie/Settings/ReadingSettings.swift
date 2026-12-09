import InbieMail
import SwiftUI

struct ReadingSettings: View {
    let mail: MailModel
    private let reading = ReadingPreferences()
    @State private var isEditingTrustedSenders = false

    var body: some View {
        Form {
            Section {
                LabeledContent("Message font") {
                    FontPopUpButton(
                        title: "Message font", fonts: ReadingFont.messageFonts, selection: reading.$messageFont
                    )
                    .fixedSize()
                }
                LabeledContent("Size") {
                    Stepper(value: reading.$size, in: ReadingPreferences.sizes) {
                        Text("\(reading.pointSize) pt")
                            .monospacedDigit()
                    }
                    .accessibilityLabel("Size")
                    .accessibilityValue("\(reading.pointSize) pt")
                }
            }

            Section {
                Picker("Fixed-width font", selection: reading.$fixedWidthFont) {
                    ForEach(ReadingFont.fixedWidthFonts) { font in
                        Text(font.name)
                            .font(font.font(size: NSFont.systemFontSize))
                            .tag(font)
                    }
                }
                .pickerStyle(.radioGroup)
                Toggle("Use fixed-width font for plain-text mail", isOn: reading.$usesFixedWidthFontForPlainText)
                    .controlSize(.mini)
            }

            Section {
                Picker(selection: reading.$remoteImageMode) {
                    ForEach(RemoteImageMode.allCases) { mode in
                        Text(mode.title)
                            .tag(mode)
                    }
                } label: {
                    Text("Load remote images")
                    Text("Images from the web can tell senders when you open a message.")
                }
                Toggle(isOn: reading.$loadsRemoteImagesInSpam) {
                    Text("Load images in Spam")
                    Text("Off, mail in Spam asks before it loads images.")
                }
                .controlSize(.mini)
                .disabled(reading.remoteImageMode == .never)
                LabeledContent {
                    Button("Edit…") {
                        isEditingTrustedSenders = true
                    }
                } label: {
                    Text("Trusted senders")
                    Text("People you write to are trusted without being added.")
                }
            } header: {
                Text("Remote Content")
            }
        }
        .formStyle(.grouped)
        .sheet(isPresented: $isEditingTrustedSenders) {
            TrustedSendersSheet(store: mail.store)
        }
    }
}

extension RemoteImageMode {
    var title: String {
        switch self {
        case .always: "Always"
        case .trustedSenders: "Only From Trusted Senders"
        case .never: "Never"
        }
    }
}
