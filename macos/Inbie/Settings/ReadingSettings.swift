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
        }
        .formStyle(.grouped)
    }
}
