import Foundation

/// A core run as a child process of its caller.
public final class CoreProcess {
    /// What `inbie server run` exits with when another core serves the socket.
    public static let coreRunningStatus: Int32 = 3

    private let executable: URL
    private let arguments: [String]
    private let output: FileHandle?
    private var process: Process?
    private var exited = DispatchSemaphore(value: 0)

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

        let exited = DispatchSemaphore(value: 0)
        process.terminationHandler = { process in
            exited.signal()
            onExit(process.terminationStatus)
        }
        try process.run()
        self.process = process
        self.exited = exited

        return process.processIdentifier
    }

    /// Asks the process to end and waits for it, killing one that is still running after
    /// `timeout`. It blocks the caller for little longer than that at most.
    public func stop(timeout: TimeInterval = 2) {
        guard let process, process.isRunning else {
            return
        }

        process.terminate()
        if exited.wait(timeout: .now() + timeout) == .timedOut {
            kill(process.processIdentifier, SIGKILL)
            _ = exited.wait(timeout: .now() + 1)
        }
    }
}
