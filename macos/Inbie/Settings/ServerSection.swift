import InbieKit
import InbieMail
import SwiftUI

struct ServerSection: View {
    let title: LocalizedStringKey
    @Binding var server: ServerDraft

    var body: some View {
        Section(title) {
            TextField("Server", text: $server.host)
                .autocorrectionDisabled()
            TextField("Port", text: $server.port)
                .monospacedDigit()
            Picker("Security", selection: $server.security) {
                ForEach(ConnectionSecurity.allCases, id: \.self) { security in
                    Text(verbatim: security.name)
                        .tag(security)
                }
            }
        }
    }
}
