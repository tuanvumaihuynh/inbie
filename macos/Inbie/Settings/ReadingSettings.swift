import SwiftUI

struct ReadingSettings: View {
    private let reading = ReadingPreferences()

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
                Toggle(isOn: reading.$alwaysLoadsRemoteImages) {
                    Text("Always load images")
                    Text("Images from the web can tell senders when you open a message. Off, a message asks first.")
                }
                .controlSize(.mini)
                Toggle(isOn: reading.$loadsRemoteImagesInSpam) {
                    Text("Load images in Spam")
                    Text("Spam asks first unless this is on.")
                }
                .controlSize(.mini)
                .disabled(!reading.alwaysLoadsRemoteImages)
            } header: {
                Text("Remote Content")
            }
        }
        .formStyle(.grouped)
    }
}
