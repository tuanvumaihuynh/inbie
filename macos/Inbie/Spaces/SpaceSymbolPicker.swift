import SwiftUI

struct SpaceSymbolPicker: View {
    @Binding var selection: SpaceSymbol
    let tint: Color

    var body: some View {
        HStack(spacing: 6) {
            ForEach(SpaceSymbol.allCases) { symbol in
                SymbolButton(symbol: symbol, tint: tint, selection: $selection)
            }
        }
    }
}
