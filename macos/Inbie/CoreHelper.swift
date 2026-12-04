import Foundation

/// The core bundled in the app, run as a child process.
@MainActor
final class CoreHelper {
    private var process: Process?

    var isRunning: Bool {
        process?.isRunning ?? false
    }

    /// Starts the core on its default socket and config, and returns its process ID.
    func start() throws -> Int32 {
        let process = Process()
        process.executableURL = Bundle.main.bundleURL
            .appending(path: "Contents/Helpers/Inbie Core.app/Contents/MacOS/inbie")
        process.arguments = ["server", "run"]
        process.standardInput = FileHandle.nullDevice
        process.terminationHandler = { process in
            coreLogger.notice("the bundled core exited with status \(process.terminationStatus)")
        }
        try process.run()
        self.process = process

        return process.processIdentifier
    }

    /// Asks the core to shut down and waits until it has, if this app started it.
    func stop() {
        guard let process, process.isRunning else {
            return
        }

        process.terminate()
        process.waitUntilExit()
    }
}
