import InbieMail
import SwiftUI

struct OutboxProblemList: View {
    let model: MailModel
    let messages: [OutboxMessage]

    private static let width: CGFloat = 320
    private static let maximumHeight: CGFloat = 320
    @State private var rowsHeight: CGFloat = 0

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 10) {
                ForEach(messages) { message in
                    if message.id != messages.first?.id {
                        Divider()
                    }
                    OutboxProblemRow(model: model, message: message)
                }
            }
            .font(.callout)
            .padding(14)
            .onGeometryChange(for: CGFloat.self) { proxy in
                proxy.size.height
            } action: { height in
                rowsHeight = height
            }
        }
        .scrollBounceBehavior(.basedOnSize)
        .frame(width: Self.width, height: min(rowsHeight, Self.maximumHeight))
    }
}
