import InbieMail
import SwiftUI

struct SecurityPicker: View {
    let title: LocalizedStringKey
    @Binding var security: ConnectionSecurity

    var body: some View {
        Picker(title, selection: $security) {
            Text("SSL / TLS")
                .tag(ConnectionSecurity.tls)
            Text(verbatim: "STARTTLS")
                .tag(ConnectionSecurity.startTLS)
        }
        .labelsHidden()
    }
}
