import InbieMail

struct LabelOutlineItem: Identifiable {
    var label: MailLabel
    var depth: Int

    var id: MailLabel.ID { label.id }

    /// Menus have no indentation of their own.
    var menuTitle: String {
        String(repeating: "\u{2003}", count: depth) + label.name
    }
}
