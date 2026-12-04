import InbieMail
import Testing

struct MessageBodyTests {
    @Test(arguments: [
        (MessageBody.plain("a < b"), "a < b"),
        (.html("<p>The <strong>build</strong> failed.</p><p>Again</p>"), "The build failed. Again"),
        (.html("<style>p { color: red }</style>Fish &amp; chips&nbsp;&lt;3"), "Fish & chips <3"),
    ])
    func readsTheTextOfABody(body: MessageBody, text: String) {
        #expect(body.plainText == text)
    }
}
