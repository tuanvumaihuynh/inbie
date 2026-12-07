import InbieKit
import InbieMail
import SwiftUI

/// How an account's sync goes, in a word and a color: a spinner while it syncs, a dot otherwise.
struct AccountStatusLabel: View {
    let status: AccountStatus

    var body: some View {
        HStack(spacing: 5) {
            if status == .syncing {
                ProgressView()
                    .controlSize(.mini)
            } else {
                Circle()
                    .fill(color)
                    .frame(width: 7, height: 7)
                    .accessibilityHidden(true)
            }
            Text(status.title)
                .foregroundStyle(color)
        }
        .font(.callout)
        .accessibilityElement(children: .combine)
    }

    private var color: Color {
        switch status {
        case .ok: .green
        case .syncing: .accentColor
        case .authFailed: .red
        case .connectionError, .paused: .orange
        }
    }
}
