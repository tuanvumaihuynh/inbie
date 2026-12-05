import InbieKit
import SwiftUI

struct ProblemRow: View {
    let problem: Inbie_V1_Problem

    var body: some View {
        Label {
            Text(problem.message)
                .textSelection(.enabled)
            if problem.line > 0 {
                Text(verbatim: "Line \(problem.line), column \(problem.column)")
                    .foregroundStyle(.secondary)
            }
        } icon: {
            Image(systemName: isWarning ? "exclamationmark.triangle.fill" : "xmark.octagon.fill")
                .foregroundStyle(isWarning ? .yellow : .red)
                .accessibilityLabel(isWarning ? "Warning" : "Error")
        }
    }

    private var isWarning: Bool {
        problem.severity == .warning
    }
}
