import InbieMail

/// An edit on the undo or redo stack.
@MainActor
final class MailEditRecord {
    let edit: MailEdit
    var revert: MailEdit.Revert?
    var wasSelected = false

    init(_ edit: MailEdit) {
        self.edit = edit
    }
}
