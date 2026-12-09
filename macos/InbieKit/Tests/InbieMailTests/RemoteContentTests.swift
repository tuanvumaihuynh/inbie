import InbieMail
import Testing

struct RemoteContentTests {
    @Test(arguments: [
        #"<img src="https://t.example/o.gif">"#,
        "<IMG SRC=http://example.com/a.png>",
        "<img src='//cdn.example/a.png'>",
        #"<img srcset="a.png 1x, https://example.com/a@2x.png 2x">"#,
        #"<td background="https://example.com/bg.jpg">"#,
        #"<video poster="https://example.com/p.jpg">"#,
        #"<div style="background-image: url('https://example.com/bg.png')">"#,
        "<style>@import 'https://example.com/a.css';</style>",
        "<style>p { background: url(//example.com/a.png) }</style>",
    ])
    func findsRemoteContent(markup: String) {
        #expect(RemoteContent.isPresent(in: markup))
    }

    @Test(arguments: [
        "<p>No images</p>",
        #"<img src="cid:logo@example.com">"#,
        #"<img src="data:image/png;base64,AAAA">"#,
        #"<a href="https://example.com">A link</a>"#,
        "<p>Visit https://example.com or write src = https in a sentence</p>",
        #"<div style="background: url(data:image/png;base64,AAAA)">"#,
    ])
    func ignoresLocalContentAndLinks(markup: String) {
        #expect(!RemoteContent.isPresent(in: markup))
    }

    @Test(arguments: [
        #"<img src="https://t.example/o.gif" width="1" height="1">"#,
        #"<img width=0 height=0 src="https://t.example/o.gif">"#,
        #"<img src="https://t.example/o.gif" height="1px" />"#,
        #"<img src="https://t.example/o.gif" style="display:none">"#,
        #"<img src="https://t.example/o.gif" style="width:1px;height:1px">"#,
        #"<img style="visibility: hidden" src="https://t.example/o.gif">"#,
    ])
    func removesTrackingPixels(tag: String) {
        #expect(RemoteContent.removingTrackingPixels(from: "<p>Hi</p>\(tag)<p>Bye</p>") == "<p>Hi</p><p>Bye</p>")
    }

    @Test(arguments: [
        #"<img src="https://example.com/logo.png" width="120" height="40">"#,
        #"<img src="https://example.com/banner.png" width="100%">"#,
        #"<img src="https://example.com/a.png" style="width:10px; max-width:100%">"#,
        #"<img src="https://example.com/a.png" alt="1">"#,
    ])
    func keepsImagesThatShow(tag: String) {
        #expect(RemoteContent.removingTrackingPixels(from: tag) == tag)
    }

    private static func message(allowed: Bool = false, trusted: Bool = false) -> Message {
        Message(
            id: "m1",
            threadID: "t1",
            from: Address(email: "news@shop.example"),
            to: [],
            deliveredTo: "me@stint.dev",
            subject: "Sale",
            date: .distantPast,
            isSeen: false,
            mailbox: .inbox,
            body: .html("<img src=\"https://shop.example/a.png\">"),
            allowsRemoteContent: allowed,
            isFromTrustedSender: trusted
        )
    }

    @Test(arguments: [
        // Always loads, except in Spam unless Spam loads too.
        (RemoteImagePolicy(mode: .always), message(), false, true),
        (RemoteImagePolicy(mode: .always), message(), true, false),
        (RemoteImagePolicy(mode: .always, loadsInSpam: true), message(), true, true),
        // Trusted senders only.
        (RemoteImagePolicy(mode: .trustedSenders), message(), false, false),
        (RemoteImagePolicy(mode: .trustedSenders), message(trusted: true), false, true),
        (RemoteImagePolicy(mode: .trustedSenders), message(trusted: true), true, false),
        (RemoteImagePolicy(mode: .trustedSenders, loadsInSpam: true), message(trusted: true), true, true),
        (RemoteImagePolicy(mode: .trustedSenders, loadsInSpam: true), message(), true, false),
        // Never, even for a trusted sender or with Spam on.
        (RemoteImagePolicy(mode: .never), message(trusted: true), false, false),
        (RemoteImagePolicy(mode: .never, loadsInSpam: true), message(trusted: true), true, false),
        // A message the person loaded keeps loading everywhere.
        (RemoteImagePolicy(mode: .never), message(allowed: true), false, true),
        (RemoteImagePolicy(mode: .trustedSenders), message(allowed: true), true, true),
        (RemoteImagePolicy(mode: .always), message(allowed: true), true, true),
    ])
    func loadsImagesByThePolicy(policy: RemoteImagePolicy, message: Message, isInSpam: Bool, loads: Bool) {
        #expect(policy.loadsImages(of: message, isInSpam: isInSpam) == loads)
    }

    @Test(arguments: [
        ("lena@nordicstudio.co", "Lena@NordicStudio.co", true),
        ("lena@nordicstudio.co", "mai@nordicstudio.co", false),
        ("example.com", "news@example.com", true),
        ("example.com", "news@mail.example.com", true),
        ("example.com", "news@notexample.com", false),
        ("example.com", "example.com", false),
    ])
    func trustedSenderCovers(sender: String, email: String, covers: Bool) {
        #expect(TrustedSender(sender: sender, trustedAt: .distantPast).covers(email) == covers)
    }

    @Test func addressDomain() {
        #expect(Address(email: "Lena@NordicStudio.co").domain == "nordicstudio.co")
        #expect(Address(email: "nobody").domain == "")
    }
}
