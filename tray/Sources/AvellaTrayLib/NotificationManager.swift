import AppKit
import Foundation
import Observation
import UserNotifications

/// Posts native macOS notifications: a generic banner for each newly
/// processed file, and the messages of the daemon's rule `notify` actions.
///
/// `@Observable` so SwiftUI views can read `isEnabled` (directly or through
/// `TrayViewModel`) without a manually synced mirror property.
@MainActor
@Observable
final class NotificationManager: NSObject, UNUserNotificationCenterDelegate {

  // MARK: Lifecycle

  override init() {
    notificationsEnabled = UserDefaults.standard.object(forKey: "notificationsEnabled") as? Bool ?? true
    super.init()
  }

  // MARK: Internal

  static let shared = NotificationManager()

  /// Key under which the destination file path is stashed in a
  /// notification's `userInfo`, read back when the banner is tapped.
  nonisolated static let filePathUserInfoKey = "filePath"

  var lastSeenFiles = [RecentFile]()
  var firstUpdate = true
  var setupDone = false

  private(set) var notificationsEnabled: Bool {
    didSet {
      UserDefaults.standard.set(notificationsEnabled, forKey: "notificationsEnabled")
    }
  }

  var isEnabled: Bool {
    notificationsEnabled
  }

  /// Builds the banner for a processed file.
  static func makeContent(for file: RecentFile) -> UNMutableNotificationContent {
    let content = UNMutableNotificationContent()
    content.title = file.dryRun ? "[dry-run] Avella: \(file.rule)" : "Avella: \(file.rule)"
    content.body = "\(file.filename) \u{2192} \(file.action)"
    content.sound = .default
    // Carry the file's location so a tap can reveal it in Finder. `action`
    // is only a display label ("move → /dir"), never a usable path.
    if let url = file.revealURL {
      content.userInfo = [Self.filePathUserInfoKey: url.path]
    }
    return content
  }

  /// Builds the banner for a message the daemon sent: a rule's `notify`
  /// action or a daemon event such as a config reload.
  static func makeContent(for notification: DaemonNotification) -> UNMutableNotificationContent {
    let content = UNMutableNotificationContent()
    // Daemon messages such as config reloads carry no rule.
    content.title = notification.rule.isEmpty ? "Avella" : "Avella: \(notification.rule)"
    content.body = notification.message
    content.sound = .default
    if let url = notification.revealURL {
      content.userInfo = [Self.filePathUserInfoKey: url.path]
    }
    return content
  }

  /// Must be called after NSApplication is running and bundle is available.
  func setup() {
    guard !setupDone else { return }
    setupDone = true
    UNUserNotificationCenter.current().delegate = self
    Task {
      do {
        _ = try await UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound])
      } catch {
        print("Notification auth error: \(error)")
      }
    }
  }

  func setEnabled(_ enabled: Bool) {
    notificationsEnabled = enabled
  }

  func handleStateUpdate(recentFiles: [RecentFile]) {
    // Skip notifications on the very first update to avoid flooding
    // from processExistingFiles at startup.
    if firstUpdate {
      firstUpdate = false
      lastSeenFiles = recentFiles
      return
    }

    guard notificationsEnabled, setupDone else {
      lastSeenFiles = recentFiles
      return
    }

    for file in filesToNotify(current: recentFiles, previous: lastSeenFiles) {
      post(Self.makeContent(for: file))
    }

    lastSeenFiles = recentFiles
  }

  /// Shows a message the daemon sent as it happened.
  func handleNotification(_ notification: DaemonNotification) {
    guard notificationsEnabled, setupDone else { return }
    post(Self.makeContent(for: notification))
  }

  /// Show notifications even when the app is in the foreground.
  nonisolated func userNotificationCenter(
    _: UNUserNotificationCenter,
    willPresent _: UNNotification,
    withCompletionHandler completionHandler: @escaping (UNNotificationPresentationOptions) -> Void,
  ) {
    completionHandler([.banner, .sound])
  }

  /// Tapping a banner reveals the processed file in Finder.
  nonisolated func userNotificationCenter(
    _: UNUserNotificationCenter,
    didReceive response: UNNotificationResponse,
    withCompletionHandler completionHandler: @escaping () -> Void,
  ) {
    let path = response.notification.request.content.userInfo[Self.filePathUserInfoKey] as? String
    completionHandler()

    guard let path, !path.isEmpty else { return }
    // Delegate callbacks are nonisolated; NSWorkspace is main-actor bound.
    Task { @MainActor in
      NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: path)])
    }
  }

  /// The new files that get the generic banner: a file whose rule sent
  /// its own notification already got one.
  func filesToNotify(current: [RecentFile], previous: [RecentFile]) -> [RecentFile] {
    let newCount = countNewFiles(current: current, previous: previous)
    return current.prefix(newCount).filter { $0.notified != true }
  }

  func countNewFiles(current: [RecentFile], previous: [RecentFile]) -> Int {
    guard let firstOld = previous.first else { return current.count }
    // Match on filename+time+rule only: the daemon legitimately re-emits
    // the head entry with a flipped dryRun (dry-run toggle then real
    // execution) or a changed action while these three fields stay the
    // same — that must not be treated as a new file.
    return current.firstIndex {
      $0.filename == firstOld.filename && $0.time == firstOld.time && $0.rule == firstOld.rule
    } ?? current.count
  }

  // MARK: Private

  private func post(_ content: UNMutableNotificationContent) {
    let request = UNNotificationRequest(
      identifier: UUID().uuidString,
      content: content,
      trigger: nil,
    )
    UNUserNotificationCenter.current().add(request)
  }

}
