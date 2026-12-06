import Connect

/// Why an account was not added, by where the form says so.
public enum AddAccountProblem: Sendable, Equatable {
    /// A server refused the login.
    case password(String)
    case other(String)

    public init(_ error: any Error) {
        if let error = error as? ConnectError, error.code == .invalidArgument {
            self = .password(error.localizedDescription)
        } else {
            self = .other(error.localizedDescription)
        }
    }
}
