import InbieMail

struct MenuContent: Equatable {
    var target: ThreadTarget?
    var spaces: [Space] = []
    var labels: [MailLabel] = []
    var unreadOnly = false
    var isShowingSheet = false
}
