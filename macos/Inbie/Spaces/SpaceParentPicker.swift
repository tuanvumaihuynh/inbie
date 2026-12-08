import InbieMail
import SwiftUI

/// The Inside pop-up: None, then the top-level Spaces a Space can go inside. A Space that holds Spaces
/// can go inside none, so the pop-up is off and says which Spaces it holds.
struct SpaceParentPicker: View {
    /// The Space being edited; nil for a new one.
    let spaceID: Space.ID?
    /// The name the footnote uses for the Space.
    let name: String
    let spaces: [Space]
    @Binding var selection: Space.ID?

    var body: some View {
        let inner = spaceID.map { Space.inner(of: $0, among: spaces) } ?? []
        Picker(selection: $selection) {
            Text("None")
                .tag(Space.ID?.none)
            let choices = Space.parentChoices(for: spaceID, among: spaces)
            if !choices.isEmpty {
                Divider()
            }
            ForEach(choices) { space in
                Text(verbatim: space.name)
                    .tag(Space.ID?.some(space.id))
            }
        } label: {
            Text("Inside")
            if let footnote = footnote(inner: inner) {
                Text(verbatim: footnote)
            }
        }
        .disabled(!inner.isEmpty)
    }

    private func footnote(inner: [Space]) -> String? {
        if !inner.isEmpty {
            let names = inner.map(\.name).formatted(.list(type: .and))
            return "Holds \(names), so it can’t go inside another Space."
        }
        guard let parent = spaces.first(where: { $0.id == selection }) else {
            return nil
        }
        let subject = name.trimmingCharacters(in: .whitespacesAndNewlines)
        return subject.isEmpty
            ? "Its mail also shows in \(parent.name)." : "\(subject)’s mail also shows in \(parent.name)."
    }
}
