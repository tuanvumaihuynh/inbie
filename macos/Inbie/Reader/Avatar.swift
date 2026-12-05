import InbieMail
import SwiftUI

struct Avatar: View {
    let address: Address
    let diameter: CGFloat

    private static let palette: [Color] = [.blue, .indigo, .purple, .pink, .red, .brown]

    var body: some View {
        let content = AvatarContent(address)
        Text(content.initials)
            .font(.system(size: max(10, diameter * 0.37), weight: .semibold))
            .foregroundStyle(.white)
            .frame(width: diameter, height: diameter)
            .background(Self.palette[content.seed % Self.palette.count].gradient, in: .circle)
            .accessibilityHidden(true)
    }
}
