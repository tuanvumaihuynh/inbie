import Foundation

/// A core run as a child process of the app. Nothing else signals that process.
@MainActor
public final class CoreProcess {
    public enum Startup: Sendable, Equatable {
        /// A core answered before anything was started.
        case alreadyRunning
        /// A core answers: this process, or another that took the socket first.
        case answering
        /// The process failed, no core answered in time, or the caller was cancelled.
        case notAnswering
    }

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
    /// Nothing is started or waited for once `timeout` has passed.
    public func startUnlessAnswered(
        by client: CoreClient,
        timeout: Duration = .seconds(10),
        onStart: (Int32) -> Void = { _ in },
        onExit: @escaping @Sendable (Int32) -> Void = { _ in }
    ) async throws -> Startup {
        let deadline = ContinuousClock.now + timeout

        if await answers(client, before: deadline) {
            return .alreadyRunning
        }
        guard !Task.isCancelled, ContinuousClock.now < deadline else {
            return .notAnswering
        }
        onStart(try start(onExit: onExit))

        while !Task.isCancelled, ContinuousClock.now < deadline {
            if await answers(client, before: deadline) {
                return .answering
            }
            // A process that ended, such as one that found the socket in use, is not waited on.
            guard isRunning else {
                break
            }
            await pause(.milliseconds(100), before: deadline)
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

        // Foundation has no forced stop, so the signal goes to the process ID. A child it
        // reaps between this check and the signal could have had its ID reused by then. That
        // needs the IDs to wrap around within microseconds, and the risk is accepted.
        if process.isRunning {
            kill(process.processIdentifier, SIGKILL)
            await waitForEnd(of: process, upTo: .seconds(1))
        }
    }

    private func answers(_ client: CoreClient, before deadline: ContinuousClock.Instant) async -> Bool {
        await withTaskGroup(of: Bool.self) { group in
            group.addTask {
                (try? await client.version()) != nil
            }
            group.addTask {
                try? await Task.sleep(until: deadline, clock: .continuous)
                return false
            }
            // Cancelling the other task ends the call that is still waiting.
            let first = await group.next() ?? false
            group.cancelAll()
            return first
        }
    }

    private func pause(_ delay: Duration, before deadline: ContinuousClock.Instant) async {
        try? await Task.sleep(until: min(ContinuousClock.now + delay, deadline), clock: .continuous)
    }

    private func waitForEnd(of process: Process, upTo timeout: Duration) async {
        let deadline = ContinuousClock.now + timeout
        while process.isRunning, ContinuousClock.now < deadline {
            // A task of its own, so a cancelled caller still waits.
            await Task.detached { try? await Task.sleep(for: .milliseconds(20)) }.value
        }
    }
}
