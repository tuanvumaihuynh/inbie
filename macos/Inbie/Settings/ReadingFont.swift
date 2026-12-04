import SwiftUI

enum ReadingFont: String, Identifiable {
    case system
    case newYork
    case charter
    case iowanOldStyle
    case georgia
    case helveticaNeue
    case avenirNext
    case seravek
    case sfMono
    case menlo

    static let messageFonts: [ReadingFont] = [
        .system, .newYork, .charter, .iowanOldStyle, .georgia, .helveticaNeue, .avenirNext, .seravek,
    ]
    static let fixedWidthFonts: [ReadingFont] = [.sfMono, .menlo]

    var id: Self { self }

    var name: String {
        switch self {
        case .system: "System"
        case .newYork: "New York"
        case .charter: "Charter"
        case .iowanOldStyle: "Iowan Old Style"
        case .georgia: "Georgia"
        case .helveticaNeue: "Helvetica Neue"
        case .avenirNext: "Avenir Next"
        case .seravek: "Seravek"
        case .sfMono: "SF Mono"
        case .menlo: "Menlo"
        }
    }

    var cssStack: String {
        switch self {
        case .system: "-apple-system"
        case .newYork: "ui-serif"
        case .sfMono: "ui-monospace"
        case .charter, .iowanOldStyle, .georgia, .helveticaNeue, .avenirNext, .seravek, .menlo: "\"\(name)\""
        }
    }

    func font(size: CGFloat) -> Font {
        switch self {
        case .system: .system(size: size)
        case .newYork: .system(size: size, design: .serif)
        case .sfMono: .system(size: size, design: .monospaced)
        case .charter, .iowanOldStyle, .georgia, .helveticaNeue, .avenirNext, .seravek, .menlo:
            .custom(name, fixedSize: size)
        }
    }

    func menuFont(size: CGFloat) -> NSFont? {
        switch self {
        case .system: .systemFont(ofSize: size)
        case .newYork:
            NSFont.systemFont(ofSize: size).fontDescriptor.withDesign(.serif).flatMap {
                NSFont(descriptor: $0, size: size)
            }
        case .sfMono: .monospacedSystemFont(ofSize: size, weight: .regular)
        case .charter, .iowanOldStyle, .georgia, .helveticaNeue, .avenirNext, .seravek, .menlo:
            NSFont(descriptor: NSFontDescriptor(fontAttributes: [.family: name]), size: size)
        }
    }
}
