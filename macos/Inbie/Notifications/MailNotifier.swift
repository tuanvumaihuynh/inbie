import AppKit
import InbieMail
import UserNotifications
import os

/// Shows a notification for each new message, as Mail does, and opens its thread when the
/// notification is clicked.
@MainActor
final class MailNotifier: NSObject {
    private let mail: MailModel
    private let center = UNUserNotificationCenter.current()
    private nonisolated static let threadKey = "threadID"
    private static let logger = Logger(subsystem: "dev.vumht.inbie", category: "notifications")

    init(mail: MailModel) {
        self.mail = mail
    }

    func start() {
        center.delegate = self
        // Reading a thread takes its notifications away, as Mail does.
        mail.threadOpened = { [weak self] id in
            self?.removeNotifications(of: id)
        }
        Task {
            do {
                _ = try await center.requestAuthorization(options: [.alert, .sound, .badge])
            } catch {
                Self.logger.error("ask to notify: \(error.localizedDescription, privacy: .public)")
            }
        }
        Task {
            for await messages in mail.store.arrivals() {
                for message in messages {
                    await notify(about: message)
                }
            }
        }
    }

    private func notify(about message: ArrivedMessage) async {
        let preferences = NotificationPreferences.stored()
        let space = Space.receiving(message.deliveredTo, among: mail.spaces)
        guard NotificationPreferences.notifies(about: space, alerts: preferences.alerts, quietSpaces: preferences.quietSpaces)
        else {
            return
        }
        // The person is already reading it.
        if NSApp.isActive, mail.selectedThreadID == message.threadID {
            return
        }

        let content = UNMutableNotificationContent()
        content.title = message.sender.name ?? (message.sender.email.isEmpty ? "Unknown Sender" : message.sender.email)
        content.subtitle = message.subject.isEmpty ? "No Subject" : message.subject
        content.body = space?.name ?? message.deliveredTo
        content.threadIdentifier = message.threadID
        content.userInfo = [Self.threadKey: message.threadID]
        if preferences.playsSound {
            content.sound = .default
        }

        do {
            try await center.add(UNNotificationRequest(identifier: UUID().uuidString, content: content, trigger: nil))
        } catch {
            Self.logger.error("notify: \(error.localizedDescription, privacy: .public)")
        }
    }

    private func removeNotifications(of threadID: MailThread.ID) {
        Task {
            let delivered = await center.deliveredNotifications()
            let ids = delivered.filter { $0.request.content.threadIdentifier == threadID }.map(\.request.identifier)
            if !ids.isEmpty {
                center.removeDeliveredNotifications(withIdentifiers: ids)
            }
        }
    }
}

extension MailNotifier: UNUserNotificationCenterDelegate {
    nonisolated func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        willPresent notification: UNNotification
    ) async -> UNNotificationPresentationOptions {
        // While Inbie is in front, the new mail shows in its list, as in Mail.
        [.list]
    }

    nonisolated func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        didReceive response: UNNotificationResponse
    ) async {
        guard response.actionIdentifier == UNNotificationDefaultActionIdentifier,
            let threadID = response.notification.request.content.userInfo[Self.threadKey] as? String
        else {
            return
        }
        await MainActor.run {
            NSApp.activate()
            mail.reveal(threadID)
        }
    }
}
