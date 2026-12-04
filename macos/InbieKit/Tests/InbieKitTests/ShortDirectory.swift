import Foundation

/// A new folder directly under /tmp: a Unix socket path holds at most 103 bytes on macOS.
struct ShortDirectory {
    let url: URL

    init() throws {
        url = URL(filePath: "/tmp/inbie-\(UUID().uuidString.prefix(8))", directoryHint: .isDirectory)
        try FileManager.default.createDirectory(at: url, withIntermediateDirectories: false)
    }

    func path(_ name: String) -> String {
        url.appending(path: name).path(percentEncoded: false)
    }

    func remove() {
        try? FileManager.default.removeItem(at: url)
    }
}
