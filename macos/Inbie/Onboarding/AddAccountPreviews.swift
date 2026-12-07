import InbieKit
import InbieMail
import InbieMailMock
import SwiftUI

/// The Add Account sheet in a state the mock store leads it to.
private struct AddAccountPreview: View {
    @State private var addition: AccountAddition

    private let prepare: @MainActor (AccountAddition) async -> Void

    init(
        email: String = "",
        password: String = "",
        signInDelay: Duration = .zero,
        prepare: @escaping @MainActor (AccountAddition) async -> Void = { _ in }
    ) {
        let addition = AccountAddition(store: MockMailStore(signInDelay: signInDelay))
        addition.email = email
        addition.password = password
        _addition = State(initialValue: addition)
        self.prepare = prepare
    }

    var body: some View {
        AddAccountSheet(addition: addition) { _ in }
            .task {
                await prepare(addition)
            }
    }
}

#Preview("Empty") {
    AddAccountPreview()
}

#Preview("Gmail") {
    AddAccountPreview(email: "vux@gmail.com", password: "abcd efgh ijkl mnop")
}

#Preview("iCloud") {
    AddAccountPreview(email: "vux@icloud.com", password: "qwer-tyui-opas-dfgh")
}

#Preview("Looking Up") {
    AddAccountPreview(email: "vux@studio.dev", signInDelay: .seconds(3600)) { await $0.lookUp() }
}

#Preview("Servers Not Found") {
    AddAccountPreview(email: "vux@selfhosted.org", password: "mail-secret-42") { await $0.lookUp() }
}

#Preview("Microsoft") {
    AddAccountPreview(email: "vux@outlook.com") { await $0.lookUp() }
}

#Preview("Wrong Password") {
    AddAccountPreview(email: "vux@gmail.com", password: "wrong") { await $0.submit() }
}

#Preview("Signing In") {
    AddAccountPreview(email: "vux@gmail.com", password: "abcd efgh ijkl mnop", signInDelay: .seconds(3600)) {
        await $0.submit()
    }
}

#Preview("First Launch", traits: .fixedLayout(width: 1280, height: 800)) {
    // The mock store without its accounts, as on a Mac that has none.
    let store = MockMailStore()
    let mail = MailModel(store: store)
    let accounts = AccountsModel(store: store)
    MainView(model: mail)
        .addAccountSheet(accounts: accounts, mail: mail)
        .task {
            for account in await store.accounts() {
                try? await store.removeAccount(id: account.id)
            }
            accounts.start()
        }
}
