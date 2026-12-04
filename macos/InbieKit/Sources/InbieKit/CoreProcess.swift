import Foundation

/// A core run as a child process of the app. Nothing else signals that process.
@MainActor
public final class CoreProcess {
    public enum Startup: Sendable, Equatable {
        /// A core answered before anything was started.
        case alreadyRunning
        /// A core answers: this process, or the one it gave way to.
        case answering
        /// The process failed, no core answered in time, or the caller was cancelled.
        case notAnswering
    }

    /// What `inbie server run` exits with when another core serves the socket.
    public nonisolated static let coreRunningStatus: Int32 = 3

    private let executable: URL
    private let arguments: [String]
    private let output: FileHandle?
    private var process: Process?

    /// The process writes to `output`, or where its caller does when that is nil.
    public init(executable: URL, arguments: [String] = ["server", "run"], output: FileHandle? = nil) {
        self.executable = executable
        self.arguments = arguments
        self.output = output
    }

    public var isRunning: Bool {
        process?.isRunning ?? false
    }

    /// Whether the process ended because another core serves the socket.
    public var gaveWayToAnotherCore: Bool {
        guard let process, !process.isRunning else {
            return false
        }

        return process.terminationReason == .exit && process.terminationStatus == Self.coreRunningStatus
    }

    /// Starts the process and returns its ID. `onExit` gets the exit status when it ends.
    @discardableResult
    public func start(onExit: @escaping @Sendable (Int32) -> Void = { _ in }) throws -> Int32 {
        let process = Process()
        process.executableURL = executable
        process.arguments = arguments
        process.standardInput = FileHandle.nullDevice
        if let output {
            process.standardOutput = output
            process.standardError = output
        }
        process.terminationHandler = { process in
            onExit(process.terminationStatus)
        }
        try process.run()
        self.process = process

        return process.processIdentifier
    }

    /// Starts the process unless a core already answers `client`, and waits until one does.
    ///
    /// A process that gives way to a core that does not answer is started again after a
    /// backoff: that core may be shutting down and still hold the socket.
    public func startUnlessAnswered(
        by client: CoreClient,
        timeout: Duration = .seconds(10),
        onStart: (Int32) -> Void = { _ in },
        onExit: @escaping @Sendable (Int32) -> Void = { _ in }
    ) async throws -> Startup {
        if await answers(client) {
            return .alreadyRunning
        }

        // The caller may have been cancelled while the core was asked.
        if Task.isCancelled {
            return .notAnswering
        }

        let deadline = ContinuousClock.now + timeout
        var retryDelay = Duration.milliseconds(100)
        onStart(try start(onExit: onExit))

        while !Task.isCancelled, ContinuousClock.now < deadline {
            if await answers(client) {
                return .answering
            }

            if gaveWayToAnotherCore {
                try? await Task.sleep(for: retryDelay)
                if Task.isCancelled {
                    break
                }
                onStart(try start(onExit: onExit))
                retryDelay = min(retryDelay * 2, .seconds(1))
            } else if isRunning {
                try? await Task.sleep(for: .milliseconds(100))
            } else {
                break
            }
        }

        return .notAnswering
    }

    /// Asks the process to end and waits until it has, killing one that is still running
    /// after `timeout`.
    public func stop(timeout: Duration = .seconds(2)) async {
        guard let process, process.isRunning else {
            return
        }

        process.terminate()
        await waitForEnd(of: process, upTo: timeout)

        // Only a process Foundation still reports as running is signalled: once it has
        // reaped one, the ID may belong to another.
        if process.isRunning {
            kill(process.processIdentifier, SIGKILL)
            await waitForEnd(of: process, upTo: .seconds(1))
        }
    }

    private func answers(_ client: CoreClient) async -> Bool {
        (try? await client.version()) != nil
    }

    private func waitForEnd(of process: Process, upTo timeout: Duration) async {
        let deadline = ContinuousClock.now + timeout
        while process.isRunning, ContinuousClock.now < deadline {
            // A task of its own, so a cancelled caller still waits.
            await Task.detached { try? await Task.sleep(for: .milliseconds(20)) }.value
        }
    }
}
