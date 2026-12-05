import InbieKit
import SwiftUI

struct CoreSettings: View {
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
