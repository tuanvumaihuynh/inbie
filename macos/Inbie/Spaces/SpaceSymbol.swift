/// The symbols the New Space sheet offers, by SF Symbol name.
enum SpaceSymbol: String, CaseIterable, Identifiable {
    case person = "person.crop.circle"
    case briefcase
    case app = "app.badge"
    case shippingbox
    case globe
    case star
    case bolt
    case folder

    var id: Self {
        self
    }

    var title: String {
        switch self {
        case .person: "Person"
        case .briefcase: "Work"
        case .app: "App"
        case .shippingbox: "Package"
        case .globe: "Web"
        case .star: "Star"
        case .bolt: "Energy"
        case .folder: "Folder"
        }
    }
}
