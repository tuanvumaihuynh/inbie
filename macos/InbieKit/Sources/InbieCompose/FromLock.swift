/// The From of an answer: locked to the address the answered mail came to, until the person unlocks
/// it to choose another of their addresses.
public struct FromLock: Sendable, Hashable {
    /// The address the answered mail came to; empty when the store does not know it.
    public let receivingAddress: String
    public private(set) var isUnlocked = false
    /// The address chosen while unlocked.
    public var chosenAddress: String

    public init(receivingAddress: String) {
        self.receivingAddress = receivingAddress
        chosenAddress = receivingAddress
    }

    /// Opens unlocked when the answer was written from another address than the one it came to.
    public init(receivingAddress: String, writtenFrom address: String) {
        self.init(receivingAddress: receivingAddress)
        if !address.isEmpty, !Self.isSame(address, receivingAddress) {
            isUnlocked = true
            chosenAddress = address
        }
    }

    /// The address the answer goes out from.
    public var address: String {
        isUnlocked ? chosenAddress : receivingAddress
    }

    /// What `Reply.fromOverride` takes: nil unless another address was chosen.
    public var fromOverride: String? {
        isUnlocked && !Self.isSame(chosenAddress, receivingAddress) ? chosenAddress : nil
    }

    public mutating func unlock() {
        isUnlocked = true
    }

    public mutating func lock() {
        isUnlocked = false
        chosenAddress = receivingAddress
    }

    private static func isSame(_ one: String, _ other: String) -> Bool {
        one.caseInsensitiveCompare(other) == .orderedSame
    }
}
