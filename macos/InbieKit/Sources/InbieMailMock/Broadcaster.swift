import Foundation
import Synchronization

/// Hands each value to every stream that is read.
final class Broadcaster<Value: Sendable>: Sendable {
    private struct State: Sendable {
        var subscribers: [UUID: AsyncStream<Value>.Continuation] = [:]
        var current: Value?
    }

    private let state: Mutex<State>
    private let replaysCurrent: Bool

    init() {
        state = Mutex(State())
        replaysCurrent = false
    }

    /// A new stream starts with the value sent last, `current` before any was sent.
    init(replaying current: Value) {
        state = Mutex(State(current: current))
        replaysCurrent = true
    }

    deinit {
        // Finishing runs `onTermination`, so it must happen outside the lock.
        let remaining = state.withLock { Array($0.subscribers.values) }
        for continuation in remaining {
            continuation.finish()
        }
    }

    func stream() -> AsyncStream<Value> {
        let (stream, continuation) = AsyncStream.makeStream(of: Value.self)
        let id = UUID()
        continuation.onTermination = { [weak self] _ in
            self?.state.withLock { $0.subscribers[id] = nil }
        }
        // Under the lock, so no send slips between the current value and the subscription.
        state.withLock { state in
            if let current = state.current {
                continuation.yield(current)
            }
            state.subscribers[id] = continuation
        }
        return stream
    }

    func send(_ value: Value) {
        let subscribers = state.withLock { state in
            if replaysCurrent {
                state.current = value
            }
            return Array(state.subscribers.values)
        }
        for continuation in subscribers {
            continuation.yield(value)
        }
    }
}
