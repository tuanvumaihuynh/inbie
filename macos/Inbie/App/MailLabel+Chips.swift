import InbieMail

extension [MailLabel] {
    func chips(among ids: some Sequence<MailLabel.ID>) -> [MailLabel] {
        let ids = Set(ids)
        return filter { !$0.isTab && ids.contains($0.id) }
    }
}
