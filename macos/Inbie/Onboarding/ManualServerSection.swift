import InbieKit
import SwiftUI

/// The servers to type in when the core found none: the user name and both hosts, with the ports
/// and security folded under Additional Settings.
struct ManualServerSection: View {
    @Binding var servers: ManualServers
    @State private var showsAdditionalSettings = false

    var body: some View {
        Section {
            field("User Name", text: $servers.username, prompt: Text("Same as email"))
            // Verbatim: a localized string would turn the host into a link.
            field("Incoming Mail Server", text: $servers.incoming.host, prompt: Text(verbatim: "imap.example.com"))
            field("Outgoing Mail Server", text: $servers.outgoing.host, prompt: Text(verbatim: "smtp.example.com"))
            DisclosureGroup(isExpanded: $showsAdditionalSettings) {
                field("Incoming Port", text: $servers.incoming.port)
                SheetFieldRow(title: "Incoming Security") {
                    SecurityPicker(title: "Incoming Security", security: $servers.incoming.security)
                }
                field("Outgoing Port", text: $servers.outgoing.port)
                SheetFieldRow(title: "Outgoing Security") {
                    SecurityPicker(title: "Outgoing Security", security: $servers.outgoing.security)
                }
            } label: {
                HStack {
                    Text("Additional Settings")
                        .fontWeight(.semibold)
                    Spacer()
                    Text(verbatim: servers.summary)
                        .font(.callout.monospaced())
                        .foregroundStyle(.secondary)
                }
            }
        }
    }

    private func field(_ title: LocalizedStringKey, text: Binding<String>, prompt: Text? = nil) -> some View {
        SheetFieldRow(title: title) {
            TextField(title, text: text, prompt: prompt)
                .labelsHidden()
                .autocorrectionDisabled()
                .monospaced()
        }
    }
}
