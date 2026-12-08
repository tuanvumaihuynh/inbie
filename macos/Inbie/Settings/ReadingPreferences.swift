import InbieMail
import SwiftUI

struct ReadingPreferences: DynamicProperty {
    static let sizes = 12...24

    @AppStorage("messageFont") var messageFont = ReadingFont.system
    @AppStorage("messageFontSize") var size = 15
    @AppStorage("fixedWidthFont") var fixedWidthFont = ReadingFont.sfMono
    @AppStorage("usesFixedWidthFontForPlainText") var usesFixedWidthFontForPlainText = false
    @AppStorage("alwaysLoadsRemoteImages") var alwaysLoadsRemoteImages = false
    @AppStorage("loadsRemoteImagesInSpam") var loadsRemoteImagesInSpam = false

    var remoteImages: RemoteImagePolicy {
        RemoteImagePolicy(alwaysLoads: alwaysLoadsRemoteImages, loadsInSpam: loadsRemoteImagesInSpam)
    }

    var pointSize: Int {
        min(max(size, Self.sizes.lowerBound), Self.sizes.upperBound)
    }

    var subjectFont: Font {
        messageFont.font(size: CGFloat(pointSize + 7))
    }

    var plainTextFont: Font {
        (usesFixedWidthFontForPlainText ? fixedWidthFont : messageFont).font(size: CGFloat(pointSize))
    }
}
