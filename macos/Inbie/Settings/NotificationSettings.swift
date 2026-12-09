import AppKit
import InbieKit
import InbieMail
import SwiftUI
import UserNotifications

/// New-mail notifications and the Dock badge, as in Mail's General settings.
struct NotificationSettings: View {
    let mail: MailModel
    private let preferences = NotificationPreferences()
    @State private var isAllowed = true

    var body: some View {
        Form {
            if !isAllowed {
                Section {
                    LabeledContent {
                        Button("Open System Settings…", action: openSystemSettings)
                    } label: {
                        Label {
                            Text("Notifications are off for Inbie")
                            Text("Turn them on in System Settings to hear about new mail.")
                        } icon: {
                            Image(systemName: "exclamationmark.triangle.fill")
                                .foregroundStyle(.yellow)
                        }
                    }
                }
            }

            Section {
                Picker(selection: preferences.$alerts) {
                    ForEach(NewMailAlerts.allCases) { alerts in
                        Text(alerts.title)
                            .tag(alerts)
                    }
                } label: {
                    Text("Notify about")
                    Text("A notification shows the sender, the subject, and its Space.")
                }
                if preferences.alerts == .spaces {
                    spaceToggles
                }
                Toggle("Play sound", isOn: preferences.$playsSound)
                    .disabled(preferences.alerts == .off)
            } header: {
                Text("New Mail")
            }

            Section {
                Picker(selection: preferences.$dockBadge) {
                    ForEach(DockBadge.allCases) { badge in
                        Text(badge.title)
                            .tag(badge)
                    }
                } label: {
                    Text("Badge")
                    Text("The number on Inbie's icon in the Dock.")
                }
            } header: {
                Text("Dock")
            }
        }
        .formStyle(.grouped)
        .task {
            await readAuthorization()
        }
        .onReceive(NotificationCenter.default.publisher(for: NSApplication.didBecomeActiveNotification)) { _ in
            Task {
                await readAuthorization()
            }
        }
    }

    @ViewBuilder private var spaceToggles: some View {
        if mail.spaces.isEmpty {
            Text("No Spaces yet. Mail that lands in a Space will notify.")
                .foregroundStyle(.secondary)
        }
        ForEach(Space.nested(mail.spaces), id: \.space.id) { outer, inner in
            toggle(outer)
            ForEach(inner) { space in
                // A Space left out leaves out the Spaces inside it.
                toggle(space, isInner: true, isOuterQuiet: preferences.quietSpaces.ids.contains(outer.id))
            }
        }
    }

    private func toggle(_ space: Space, isInner: Bool = false, isOuterQuiet: Bool = false) -> some View {
        Toggle(isOn: isOuterQuiet ? .constant(false) : notifies(space)) {
            Label {
                Text(verbatim: space.name)
            } icon: {
                Image(systemName: space.symbol)
                    .foregroundStyle(space.color.tint)
            }
        }
        .padding(.leading, isInner ? 22 : 0)
        .disabled(isOuterQuiet)
    }

    private func notifies(_ space: Space) -> Binding<Bool> {
        Binding {
            !preferences.quietSpaces.ids.contains(space.id)
        } set: { isOn in
            var quiet = preferences.quietSpaces
            if isOn {
                quiet.ids.remove(space.id)
            } else {
                quiet.ids.insert(space.id)
            }
            preferences.quietSpaces = quiet
        }
    }

    private func readAuthorization() async {
        let status = await UNUserNotificationCenter.current().notificationSettings().authorizationStatus
        isAllowed = status != .denied
    }

    private func openSystemSettings() {
        let id = Bundle.main.bundleIdentifier ?? ""
        if let url = URL(string: "x-apple.systempreferences:com.apple.Notifications-Settings.extension?id=\(id)") {
            NSWorkspace.shared.open(url)
        }
    }
}
