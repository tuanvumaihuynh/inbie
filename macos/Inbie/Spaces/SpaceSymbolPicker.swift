import SwiftUI

struct SpaceSymbolPicker: View {
    /// An SF Symbol name; one the picker doesn't offer selects nothing.
    @Binding var selection: String
    let tint: Color

    var body: some View {
        HStack(spacing: 6) {
            ForEach(SpaceSymbol.allCases) { symbol in
                SymbolButton(symbol: symbol, tint: tint, selection: $selection)
            }
        }
    }
}
