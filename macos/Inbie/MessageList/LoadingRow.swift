import SwiftUI

/// The row after the last thread, which loads the next page when it comes into view.
struct LoadingRow: View {
    let model: MailModel

    var body: some View {
        ProgressView()
            .controlSize(.small)
            .frame(maxWidth: .infinity)
            .padding(.vertical, 8)
            .accessibilityLabel("Loading More Messages")
            .selectionDisabled()
            .task(id: model.rowsRevision) {
                model.loadMoreRows()
            }
    }
}
