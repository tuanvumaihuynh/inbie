import Foundation

enum FixtureDocument: String, CaseIterable {
    case ciFailure = "ci-failure"
    case pricingNotice = "pricing-notice"
    case pullRequestReview = "pull-request-review"
    case receipt

    var markup: String {
        guard let url = Bundle.module.url(forResource: rawValue, withExtension: "html", subdirectory: "Fixtures"),
            let markup = try? String(contentsOf: url, encoding: .utf8)
        else {
            preconditionFailure("The fixture \(rawValue).html cannot be read from the bundle")
        }
        return markup
    }
}
