import Foundation
import UniformTypeIdentifiers
import WebKit

/// Answers the `cid:` URLs of a message's HTML with the parts the message carries, read through
/// the store. Everything else stays blocked.
@MainActor
final class InlinePartSchemeHandler: NSObject, WKURLSchemeHandler {
    nonisolated static let scheme = "cid"

    var load: InlinePartLoader?
    private var tasks: [ObjectIdentifier: Task<Void, Never>] = [:]

    func webView(_ webView: WKWebView, start urlSchemeTask: any WKURLSchemeTask) {
        let key = ObjectIdentifier(urlSchemeTask)
        guard let url = urlSchemeTask.request.url, let contentID = Self.contentID(of: url), let load else {
            urlSchemeTask.didFailWithError(URLError(.fileDoesNotExist))
            return
        }
        tasks[key] = Task {
            defer { tasks[key] = nil }
            do {
                let file = try await load(contentID)
                let data = try Data(contentsOf: file)
                try Task.checkCancellation()
                let type =
                    UTType(filenameExtension: file.pathExtension)?.preferredMIMEType ?? "application/octet-stream"
                urlSchemeTask.didReceive(
                    URLResponse(url: url, mimeType: type, expectedContentLength: data.count, textEncodingName: nil))
                urlSchemeTask.didReceive(data)
                urlSchemeTask.didFinish()
            } catch is CancellationError {
                // WebKit stopped the task; it must hear nothing more.
            } catch {
                urlSchemeTask.didFailWithError(error)
            }
        }
    }

    func webView(_ webView: WKWebView, stop urlSchemeTask: any WKURLSchemeTask) {
        tasks.removeValue(forKey: ObjectIdentifier(urlSchemeTask))?.cancel()
    }

    func cancelAll() {
        for task in tasks.values {
            task.cancel()
        }
        tasks = [:]
    }

    /// The Content-ID a `cid:` URL names, percent-decoded and without angle brackets.
    nonisolated static func contentID(of url: URL) -> String? {
        let text = url.absoluteString
        guard let colon = text.firstIndex(of: ":"), text[..<colon].lowercased() == scheme else {
            return nil
        }
        var id = String(text[text.index(after: colon)...]).removingPercentEncoding ?? ""
        if id.hasPrefix("<"), id.hasSuffix(">") {
            id = String(id.dropFirst().dropLast())
        }
        return id.isEmpty ? nil : id
    }
}
