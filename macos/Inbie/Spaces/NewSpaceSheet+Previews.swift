import InbieMail
import InbieMailMock
import SwiftUI

@MainActor
private func previewModel() -> MailModel {
    MailModel(store: MockMailStore())
}

@MainActor
private let previewReceived = [
    ReceivedAddress(email: "john@example.com", messageCount: 48, lastReceivedAt: .now.addingTimeInterval(-120)),
    ReceivedAddress(email: "john.doe@northwind.test", messageCount: 34, lastReceivedAt: .now.addingTimeInterval(-540)),
    ReceivedAddress(email: "hello@studio.test", messageCount: 19, lastReceivedAt: .now.addingTimeInterval(-10_800)),
    ReceivedAddress(email: "founders@studio.test", messageCount: 11, lastReceivedAt: .now.addingTimeInterval(-86_400)),
    ReceivedAddress(email: "old@example.org", messageCount: 3),
]

@MainActor
private func filledDraft() -> NewSpaceDraft {
    let draft = NewSpaceDraft()
    draft.name = "Client Studio"
    draft.color = .indigo
    draft.symbol = SpaceSymbol.app.rawValue
    draft.add(Route(pattern: "hello@studio.test"))
    draft.add(Route(pattern: "founders@studio.test"))
    draft.add(Route(pattern: "*@studio.test"))
    return draft
}

#Preview("Empty") {
    let model = previewModel()
    NewSpaceSheet(model: model, draft: NewSpaceDraft(), received: previewReceived)
        .task { await model.reload() }
}

#Preview("Filled") {
    let model = previewModel()
    NewSpaceSheet(model: model, draft: filledDraft(), received: previewReceived)
        .task { await model.reload() }
}

#Preview("Rejected") {
    let model = previewModel()
    let draft = filledDraft()
    draft.problem = "space \"client-studio\": hello@studio.test is already in space \"studio\""
    return NewSpaceSheet(model: model, draft: draft, received: previewReceived)
        .task { await model.reload() }
}
