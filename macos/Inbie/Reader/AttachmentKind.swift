import InbieMail
import SwiftUI
import UniformTypeIdentifiers

/// The colored well of an attachment card, by the file's type.
struct AttachmentKind {
    let contentType: UTType
    /// The file's extension, as the well shows it; empty for a picture.
    let badge: String
    let fill: AnyShapeStyle

    init(_ attachment: Attachment) {
        let pathExtension = (attachment.fileName as NSString).pathExtension
        contentType =
            UTType(mimeType: attachment.mimeType)
            ?? UTType(filenameExtension: pathExtension)
            ?? .data
        let isImage = contentType.conforms(to: .image)
        badge = isImage ? "" : String(pathExtension.uppercased().prefix(4))
        fill = Self.fill(of: contentType)
    }

    private static func fill(of type: UTType) -> AnyShapeStyle {
        func gradient(_ top: Color, _ bottom: Color) -> AnyShapeStyle {
            AnyShapeStyle(LinearGradient(colors: [top, bottom], startPoint: .top, endPoint: .bottom))
        }
        if type.conforms(to: .pdf) {
            return gradient(Color(red: 1, green: 0.42, blue: 0.37), Color(red: 0.9, green: 0.22, blue: 0.17))
        }
        if type.conforms(to: .spreadsheet) {
            return gradient(Color(red: 0.25, green: 0.79, blue: 0.48), Color(red: 0.12, green: 0.62, blue: 0.34))
        }
        if type.conforms(to: .presentation) {
            return gradient(Color(red: 0.35, green: 0.78, blue: 0.98), Color(red: 0.04, green: 0.52, blue: 1))
        }
        if type.conforms(to: .image) {
            return AnyShapeStyle(
                LinearGradient(
                    colors: [
                        Color(red: 0.99, green: 0.73, blue: 0.45), Color(red: 0.96, green: 0.45, blue: 0.71),
                        Color(red: 0.51, green: 0.55, blue: 0.97),
                    ],
                    startPoint: .topLeading,
                    endPoint: .bottomTrailing
                ))
        }
        if type.conforms(to: .audiovisualContent) {
            return gradient(Color(red: 0.37, green: 0.36, blue: 0.9), Color(red: 0.21, green: 0.2, blue: 0.64))
        }
        return gradient(Color(red: 0.63, green: 0.63, blue: 0.65), Color(red: 0.43, green: 0.43, blue: 0.45))
    }
}
