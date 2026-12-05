import InbieMail
import Observation

/// What one opening of the label popover changes.
@MainActor
@Observable
final class LabelEditor: Identifiable {
    let model: MailModel
    let threadID: MailThread.ID
    let sender: Address?
    var alwaysForSender = false
    @ObservationIgnored private var addedIDs: Set<MailLabel.ID> = []

    init(model: MailModel, threadID: MailThread.ID, sender: Address?) {
        self.model = model
        self.threadID = threadID
        self.sender = sender
    }

    subscript(hasLabel labelID: MailLabel.ID) -> Bool {
        get { model[isThread: threadID, labeled: labelID] }
        set {
            if newValue {
                addedIDs.insert(labelID)
            } else {
                addedIDs.remove(labelID)
            }
            model.setLabel(labelID, isOn: newValue, on: threadID)
        }
    }

    func close() {
        if alwaysForSender, let sender {
            for labelID in addedIDs.sorted() {
                model.addSenderRule(labelID: labelID, sender: sender.email)
            }
        }
        addedIDs = []
    }
}
