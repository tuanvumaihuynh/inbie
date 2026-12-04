import InbieKit
import SwiftUI

struct CoreView: View {
    let model: CoreModel

    var body: some View {
        Form {
            Section {
                LabeledContent("Status") {
                    ConnectionLabel(connection: model.connection)
                }
                LabeledContent("Version", value: model.version?.version ?? "—")
                PathRow(title: "Socket", path: model.client.socketPath)
                if let path = model.loaded?.path {
                    PathRow(title: "Config", path: path)
                }
            } header: {
                Text("Core")
            } footer: {
                if model.connection == .notRunning, let failure = model.failure {
                    Text(failure)
                        .foregroundStyle(.secondary)
                        .textSelection(.enabled)
                }
            }

            Section("Config Problems") {
                if let loaded = model.loaded {
                    if loaded.problems.isEmpty {
                        Text("No problems")
                            .foregroundStyle(.secondary)
                    }
                    ForEach(Array(loaded.problems.enumerated()), id: \.offset) { _, problem in
                        ProblemRow(problem: problem)
                    }
                } else {
                    Text("Waiting for the core")
                        .foregroundStyle(.secondary)
                }
            }
        }
        .formStyle(.grouped)
    }
}

private struct ConnectionLabel: View {
    let connection: CoreModel.Connection

    var body: some View {
        switch connection {
        case .connecting:
            label("Connecting", symbol: "circle.dotted", color: .secondary)
        case .connected:
            label("Connected", symbol: "checkmark.circle.fill", color: .green)
        case .notRunning:
            label("Not running", symbol: "xmark.circle.fill", color: .red)
        }
    }

    private func label(_ title: LocalizedStringKey, symbol: String, color: Color) -> some View {
        Label {
            Text(title)
        } icon: {
            Image(systemName: symbol)
                .foregroundStyle(color)
        }
    }
}

private struct PathRow: View {
    let title: LocalizedStringKey
    let path: String

    var body: some View {
        LabeledContent(title) {
            Text(path)
                .lineLimit(1)
                .truncationMode(.middle)
                .textSelection(.enabled)
                .help(path)
        }
    }
}

private struct ProblemRow: View {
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
