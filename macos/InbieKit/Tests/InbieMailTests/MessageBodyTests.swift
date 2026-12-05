import InbieMail
import Testing

struct MessageBodyTests {
    @Test(arguments: [
        (MessageBody.plain("a < b"), "a < b"),
        (.html("<p>The <strong>build</strong> failed.</p><p>Again</p>"), "The build failed. Again"),
        (.html("<style>p { color: red }</style>Fish &amp; chips&nbsp;&lt;3"), "Fish & chips <3"),
        (
            .html("<head><title>Notice</title></head><!--[if mso]>96<![endif]--><p>Hi&#160;John\u{200B}&#847;</p>"),
            "Hi John"
        ),
    ])
    func readsTheTextOfABody(body: MessageBody, text: String) {
        #expect(body.plainText == text)
    }
}
