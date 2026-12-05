import SwiftUI

struct PlainTextBody: View {
    let text: String
    private let reading = ReadingPreferences()

    var body: some View {
        Text(verbatim: text)
            .font(reading.plainTextFont)
            .lineSpacing(CGFloat(reading.pointSize) / 3)
            .textSelection(.enabled)
            .frame(maxWidth: .infinity, alignment: .leading)
    }
}
