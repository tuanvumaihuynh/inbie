import InbieMail

extension [MailLabel] {
    /// Every label, each parent followed by its children.
    var outline: [LabelOutlineItem] {
        let ids = Set(map(\.id))
        func items(under parentID: MailLabel.ID?, depth: Int) -> [LabelOutlineItem] {
            filter { label in
                label.parentID.flatMap { ids.contains($0) ? $0 : nil } == parentID
            }
            .flatMap { label in
                [LabelOutlineItem(label: label, depth: depth)] + items(under: label.id, depth: depth + 1)
            }
        }
        return items(under: nil, depth: 0)
    }
}
