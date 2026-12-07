import InbieCompose
import InbieMail

/// A message waiting in the outbox, with the window it was written in.
struct UndoableSend: Identifiable {
    let queued: OutboxMessage
    let session: ComposeSession

    var id: OutboxMessage.ID {
        queued.id
    }
}
