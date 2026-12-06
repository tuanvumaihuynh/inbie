import InbieMail

/// A message waiting in the outbox, with what it takes to bring it back.
struct UndoableSend: Identifiable {
    enum Draft {
        case message(ComposeDraft)
        case reply(ReplyDraft, sent: Reply)
    }

    let queued: OutboxMessage
    let draft: Draft

    var id: OutboxMessage.ID {
        queued.id
    }
}
