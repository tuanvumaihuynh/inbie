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

    @Test(arguments: [
        (RemoteImagePolicy(), false, false),
        (RemoteImagePolicy(), true, false),
        (RemoteImagePolicy(alwaysLoads: true), false, true),
        (RemoteImagePolicy(alwaysLoads: true), true, false),
        (RemoteImagePolicy(alwaysLoads: true, loadsInSpam: true), true, true),
        (RemoteImagePolicy(loadsInSpam: true), true, false),
        (RemoteImagePolicy(loadsInSpam: true), false, false),
    ])
    func loadsImagesByThePolicy(policy: RemoteImagePolicy, isInSpam: Bool, loads: Bool) {
        #expect(policy.loadsImages(isInSpam: isInSpam) == loads)
    }
}
