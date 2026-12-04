import Testing

/// Waits up to `timeout` for `condition` to hold, and returns whether it did. It throws
/// when the task is cancelled.
func eventually(
    within timeout: Duration = .seconds(5),
    isolation: isolated (any Actor)? = #isolation,
    _ condition: () async -> Bool
) async throws -> Bool {
    let deadline = ContinuousClock.now + timeout
    while ContinuousClock.now < deadline {
        if await condition() {
            return true
        }
        try await Task.sleep(for: .milliseconds(20))
    }
    return await condition()
}

@Test func eventuallyEndsWhenItsTaskIsCancelled() async {
    let waiting = Task {
        try await eventually(within: .seconds(30)) { false }
    }

    waiting.cancel()

    await #expect(throws: CancellationError.self) {
        try await waiting.value
    }
}
