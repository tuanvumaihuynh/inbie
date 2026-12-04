import Foundation
import InbieKit
import Observation
import os

nonisolated let coreLogger = Logger(subsystem: "dev.vumht.inbie", category: "core")

/// What the window shows of the core.
@MainActor
@Observable
final class CoreModel {
    enum Connection {
        case connecting
        case connected
        case notRunning
    }

    private(set) var connection = Connection.connecting
    private(set) var version: Inbie_V1_GetVersionResponse?
    private(set) var loaded: Inbie_V1_ConfigLoaded?
    private(set) var failure: String?

    let client = CoreClient()

    @ObservationIgnored private let bundledCore = CoreProcess(
        executable: Bundle.main.bundleURL.appending(path: "Contents/Helpers/Inbie Core.app/Contents/MacOS/inbie")
    )
    @ObservationIgnored private var task: Task<Void, Never>?

    /// Starts the bundled core when none answers, and follows the core's events.
    func start() {
        task = Task {
            await startCoreIfNeeded()
            await followEvents()
        }
    }

    /// Stops following the core, and ends the core if this app started it.
    func stop() async {
        task?.cancel()
        await bundledCore.stop()
    }

    private func followEvents() async {
        for await event in client.events() {
            switch event {
            case .configLoaded(let loaded):
                self.loaded = loaded
                if connection != .connected {
                    await connected()
                }
            case .disconnected(let reason):
                if connection != .notRunning {
                    coreLogger.notice("the core is not running: \(reason ?? "the stream ended", privacy: .public)")
                }
                connection = .notRunning
                version = nil
                failure = failure ?? reason
            }
        }
    }

    private func connected() async {
        version = try? await client.version()
        connection = .connected
        failure = nil
        coreLogger.notice("connected to the core, version \(self.version?.version ?? "unknown", privacy: .public)")
    }

    private func startCoreIfNeeded() async {
        do {
            let startup = try await bundledCore.startUnlessAnswered(by: client) { pid in
                coreLogger.notice("started the bundled core, pid \(pid)")
            } onExit: { status in
                if status == CoreProcess.coreRunningStatus {
                    coreLogger.notice("the bundled core gave way to another core on the socket")
                } else {
                    coreLogger.notice("the bundled core exited with status \(status)")
                }
            }
            switch startup {
            case .alreadyRunning:
                coreLogger.notice("the core is already running")
            case .notAnswering:
                // The event stream that follows may wait on a core that never answers, so
                // say so now; a later config event still brings the window to connected.
                connection = .notRunning
                failure = "The core did not answer in time."
                coreLogger.error("the core did not answer before the startup deadline")
            case .answering:
                break
            }
        } catch {
            failure = "The bundled core did not start: \(error.localizedDescription)"
            coreLogger.error("start the bundled core: \(error.localizedDescription, privacy: .public)")
        }
    }
}
