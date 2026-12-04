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
    func stop() {
        task?.cancel()
        bundledCore.stop()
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
        if (try? await client.version()) != nil {
            coreLogger.notice("the core is already running")
            return
        }

        // The app may have started to quit while the core was asked for its version.
        if Task.isCancelled {
            return
        }

        do {
            let pid = try bundledCore.start { status in
                if status == CoreProcess.coreRunningStatus {
                    coreLogger.notice("another core is running, so the app uses that one")
                } else {
                    coreLogger.notice("the bundled core exited with status \(status)")
                }
            }
            coreLogger.notice("started the bundled core, pid \(pid)")
        } catch {
            failure = "The bundled core did not start: \(error.localizedDescription)"
            coreLogger.error("start the bundled core: \(error.localizedDescription, privacy: .public)")
            return
        }

        // Wait for a core to listen, the bundled one or the one it gave way to, so the window
        // does not report a core that is starting as not running.
        let deadline = ContinuousClock.now + .seconds(5)
        while !Task.isCancelled, bundledCore.isRunning || bundledCore.gaveWayToAnotherCore,
            ContinuousClock.now < deadline, (try? await client.version()) == nil
        {
            try? await Task.sleep(for: .milliseconds(100))
        }
    }
}
