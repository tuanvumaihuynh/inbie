import Foundation
import Synchronization

final class ChangeBroadcaster: Sendable {
    private let subscribers = Mutex<[UUID: AsyncStream<Void>.Continuation]>([:])

    deinit {
        // Finishing runs `onTermination`, so it must happen outside the lock.
        let remaining = subscribers.withLock { Array($0.values) }
        for continuation in remaining {
            continuation.finish()
        }
    }

    func stream() -> AsyncStream<Void> {
        let (stream, continuation) = AsyncStream.makeStream(of: Void.self)
        let id = UUID()
        subscribers.withLock { $0[id] = continuation }
        continuation.onTermination = { [weak self] _ in
            self?.subscribers.withLock { $0[id] = nil }
        }
        return stream
    }

    func send() {
        let current = subscribers.withLock { Array($0.values) }
        for continuation in current {
            continuation.yield()
        }
    }
}
