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

    @ObservationIgnored private let helper = CoreHelper()

    func run() async {
        await startCoreIfNeeded()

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

    func stop() {
        helper.stop()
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

        do {
            let pid = try helper.start()
            coreLogger.notice("started the bundled core, pid \(pid)")
        } catch {
            failure = "The bundled core did not start: \(error.localizedDescription)"
            coreLogger.error("start the bundled core: \(error.localizedDescription, privacy: .public)")
            return
        }

        // Wait for it to listen, so the window does not report a core that is starting as not running.
        let deadline = ContinuousClock.now + .seconds(5)
        while helper.isRunning, ContinuousClock.now < deadline, (try? await client.version()) == nil {
            try? await Task.sleep(for: .milliseconds(100))
        }
    }
}
