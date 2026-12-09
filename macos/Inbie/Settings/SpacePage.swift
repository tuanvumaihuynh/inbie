import InbieMail
import SwiftUI

/// One Space: the Space it is inside, its color, symbol and routes, saved as they change, and the
/// button that deletes it. The name is the Space's ID in `config.toml`, so it can't change here.
struct SpacePage: View {
    let mail: MailModel
    let space: Space
    let delete: (Space) -> Void
    /// Why the last change didn't save, in the store's words.
    @State private var problem: String?
    /// The latest change, shown until the store has it, so the next change builds on it.
    @State private var pending: Space?

    var body: some View {
        Form {
            Section {
                SpaceSettingsHeader(
                    title: space.name,
                    description: "Changes are saved as you make them.",
                    symbol: shown.symbol,
                    color: shown.color.tint
                )
            }
            Section("Identity") {
                LabeledContent("Name") {
                    Text(verbatim: space.name)
                        .textSelection(.enabled)
                }
                SpaceParentPicker(
                    spaceID: space.id, name: space.name, spaces: mail.spaces, selection: binding(\.parentID))
                LabeledContent("Color") {
                    SpaceColorPicker(selection: binding(\.color))
                }
                LabeledContent("Symbol") {
                    SpaceSymbolPicker(selection: binding(\.symbol), tint: shown.color.tint)
                }
            }
            Section {
                ForEach(shown.routes, id: \.pattern) { route in
                    SpaceRouteRow(route: route) {
                        remove(route)
                    }
                }
                SpaceAddressField(
                    prompt: "Add alias@example.test or *@domain.test",
                    spaces: mail.spaces,
                    editing: space.id,
                    add: add
                )
            } header: {
                Text("Addresses & Wildcards")
            } footer: {
                if let problem {
                    InlineProblem(text: problem)
                }
            }
            Section {
            } footer: {
                HStack(alignment: .firstTextBaseline, spacing: 12) {
                    Text(verbatim: keptNote)
                        .foregroundStyle(.secondary)
                        .frame(maxWidth: .infinity, alignment: .leading)
                    Button("Delete Space…", role: .destructive) {
                        delete(space)
                    }
                }
            }
        }
        .formStyle(.grouped)
        // Another Space's page starts with nothing to say.
        .onChange(of: space.id) {
            problem = nil
            pending = nil
        }
    }

    private func binding<Value>(_ keyPath: WritableKeyPath<Space, Value>) -> Binding<Value> {
        Binding {
            shown[keyPath: keyPath]
        } set: { value in
            save { $0[keyPath: keyPath] = value }
        }
    }

    private var shown: Space {
        pending ?? space
    }

    private var keptNote: String {
        guard let parent = mail.spaces.first(where: { $0.id == shown.parentID }) else {
            return "Mail in this Space stays in All Inboxes."
        }
        return "Mail in this Space stays in All Inboxes and in \(parent.name)."
    }

    private func add(_ route: Route) {
        guard !shown.routes.contains(where: { $0.pattern.caseInsensitiveCompare(route.pattern) == .orderedSame }) else {
            return
        }
        save { $0.routes.append(route) }
    }

    private func remove(_ route: Route) {
        // A top-level Space may have no address of its own; a Space inside another
        // receives mail only through its own.
        guard shown.routes.count > 1 || shown.parentID == nil else {
            problem = "A Space inside another needs at least one address."
            return
        }
        save { $0.routes.removeAll { $0 == route } }
    }

    private func save(_ change: (inout Space) -> Void) {
        var updated = shown
        change(&updated)
        problem = nil
        pending = updated
        // One at a time, so the core gets them in order.
        mail.enqueue {
            problem = await mail.updateSpace(updated)
            if pending == updated || problem != nil {
                pending = nil
            }
        }
    }
}
