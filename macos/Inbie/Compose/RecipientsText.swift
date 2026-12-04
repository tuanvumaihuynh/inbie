import InbieMail
import SwiftUI

struct RecipientsText: View {
    let recipients: [Address]

    var body: some View {
        Text(line)
            .textSelection(.enabled)
            .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var line: AttributedString {
        var line = AttributedString()
        for (index, recipient) in recipients.enumerated() {
            if index > 0 {
                line += AttributedString(", ")
            }
            var name = AttributedString(recipient.name ?? recipient.email)
            name.font = .body.weight(.medium)
            line += name
            if recipient.name != nil {
                var email = AttributedString(" <\(recipient.email)>")
                email.foregroundColor = .secondary
                line += email
            }
        }
        return line
    }
}
