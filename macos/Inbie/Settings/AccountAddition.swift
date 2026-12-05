import InbieKit
import Observation

/// The account being added in the sheet.
@MainActor
@Observable
final class AccountAddition: Identifiable {
    var draft = AccountDraft() {
        didSet {
            if draft != oldValue {
                problem = nil
            }
        }
    }
    var isSigningIn = false
    var problem: AddAccountProblem?

    var passwordProblem: String? {
        if case .password(let message) = problem {
            message
        } else {
            nil
        }
    }

    var otherProblem: String? {
        if case .other(let message) = problem {
            message
        } else {
            nil
        }
    }
}
