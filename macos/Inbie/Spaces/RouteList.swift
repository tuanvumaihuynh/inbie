import SwiftUI

/// The addresses a new Space can take. As tall as its rows, until they need to scroll.
struct RouteList: View {
    let model: MailModel
    let draft: NewSpaceDraft
    @State private var rowsHeight: CGFloat = 0

    private static let maximumHeight: CGFloat = 240

    var body: some View {
        ScrollView {
            VStack(spacing: 0) {
                ForEach(model.routeCandidates) { candidate in
                    if candidate.id != model.routeCandidates.first?.id {
                        Divider()
                    }
                    RouteRow(candidate: candidate, owner: model.space(listing: candidate.address), draft: draft)
                }
            }
            .onGeometryChange(for: CGFloat.self) { proxy in
                proxy.size.height
            } action: { height in
                rowsHeight = height
            }
        }
        .scrollBounceBehavior(.basedOnSize)
        .frame(height: min(rowsHeight, Self.maximumHeight))
        .background(.background)
        .clipShape(.rect(cornerRadius: 8))
        .overlay {
            RoundedRectangle(cornerRadius: 8).strokeBorder(.separator)
        }
    }
}
