import Foundation
import XCTest
@testable import AvellaTrayLib

@MainActor
final class NotificationManagerTests: XCTestCase {

  // MARK: Internal

  func testCountNewFilesEmptyPrevious() {
    let mgr = NotificationManager()
    let current = [makeFile("a.txt"), makeFile("b.txt")]
    XCTAssertEqual(mgr.countNewFiles(current: current, previous: []), 2)
  }

  func testCountNewFilesNoChange() {
    let mgr = NotificationManager()
    let files = [makeFile("a.txt", time: "T1"), makeFile("b.txt", time: "T2")]
    XCTAssertEqual(mgr.countNewFiles(current: files, previous: files), 0)
  }

  func testCountNewFilesOneNew() {
    let mgr = NotificationManager()
    let old = [makeFile("a.txt", time: "T1")]
    let current = [makeFile("b.txt", time: "T2"), makeFile("a.txt", time: "T1")]
    XCTAssertEqual(mgr.countNewFiles(current: current, previous: old), 1)
  }

  func testCountNewFilesMultipleNew() {
    let mgr = NotificationManager()
    let old = [makeFile("a.txt", time: "T1")]
    let current = [
      makeFile("c.txt", time: "T3"),
      makeFile("b.txt", time: "T2"),
      makeFile("a.txt", time: "T1"),
    ]
    XCTAssertEqual(mgr.countNewFiles(current: current, previous: old), 2)
  }

  func testCountNewFilesCompletelyDifferent() {
    let mgr = NotificationManager()
    let old = [makeFile("old.txt", time: "T0")]
    let current = [makeFile("x.txt", time: "T1"), makeFile("y.txt", time: "T2")]
    // No match found, so all are considered new.
    XCTAssertEqual(mgr.countNewFiles(current: current, previous: old), 2)
  }

  func testCountNewFilesMatchesOnAllThreeFields() {
    let mgr = NotificationManager()
    // Same filename and time but different rule — should NOT match.
    let old = [makeFile("a.txt", rule: "ruleA", time: "T1")]
    let current = [makeFile("a.txt", rule: "ruleB", time: "T1")]
    XCTAssertEqual(mgr.countNewFiles(current: current, previous: old), 1)
  }

  func testCountNewFilesIgnoresDryRunFlip() {
    let mgr = NotificationManager()
    // Daemon re-emits the head entry with dryRun flipped (dry-run toggle
    // then real execution) while filename/time/rule stay the same — this
    // must NOT be treated as a new file.
    let old = [makeFile("a.txt", dryRun: true, time: "T1")]
    let current = [makeFile("a.txt", dryRun: false, time: "T1")]
    XCTAssertEqual(mgr.countNewFiles(current: current, previous: old), 0)
  }

  func testFirstUpdateSkipsAndStoresFiles() {
    let mgr = NotificationManager()
    XCTAssertTrue(mgr.firstUpdate)

    let files = [makeFile("a.txt")]
    mgr.handleStateUpdate(recentFiles: files)

    XCTAssertFalse(mgr.firstUpdate)
    XCTAssertEqual(mgr.lastSeenFiles.count, 1)
    XCTAssertEqual(mgr.lastSeenFiles[0].filename, "a.txt")
  }

  func testSecondUpdateTracksFiles() {
    let mgr = NotificationManager()

    // First update — skipped.
    mgr.handleStateUpdate(recentFiles: [makeFile("a.txt", time: "T1")])

    // Second update — notifications disabled (setupDone is false), but state should still be tracked.
    let newFiles = [makeFile("b.txt", time: "T2"), makeFile("a.txt", time: "T1")]
    mgr.handleStateUpdate(recentFiles: newFiles)

    XCTAssertEqual(mgr.lastSeenFiles.count, 2)
    XCTAssertEqual(mgr.lastSeenFiles[0].filename, "b.txt")
  }

  func testNotificationCarriesFilePathNotActionLabel() {
    let file = makeFile("clip.mp4", action: "move \u{2192} /media/videos", path: "/media/videos/clip.mp4")
    let content = NotificationManager.makeContent(for: file)
    XCTAssertEqual(
      content.userInfo[NotificationManager.filePathUserInfoKey] as? String,
      "/media/videos/clip.mp4",
    )
    XCTAssertEqual(content.body, "clip.mp4 \u{2192} move \u{2192} /media/videos")
  }

  func testNotificationWithoutPathCarriesNothingToReveal() {
    let file = makeFile("clip.mp4", action: "scp \u{2192} host:/r")
    let content = NotificationManager.makeContent(for: file)
    XCTAssertNil(content.userInfo[NotificationManager.filePathUserInfoKey])
  }

  func testFilesToNotifySkipsFilesTheRuleAlreadyNotified() {
    let mgr = NotificationManager()
    let old = makeFile("a.txt", time: "T1")
    let current = [
      makeFile("c.txt", time: "T3", notified: true),
      makeFile("b.txt", time: "T2"),
      old,
    ]
    let files = mgr.filesToNotify(current: current, previous: [old])
    XCTAssertEqual(files.map(\.filename), ["b.txt"])
  }

  func testDaemonNotificationContent() {
    let notification = DaemonNotification(rule: "videos", message: "Sorted clip.mp4", path: "/media/clip.mp4")
    let content = NotificationManager.makeContent(for: notification)
    XCTAssertEqual(content.title, "Avella: videos")
    XCTAssertEqual(content.body, "Sorted clip.mp4")
    XCTAssertEqual(content.userInfo[NotificationManager.filePathUserInfoKey] as? String, "/media/clip.mp4")
  }

  func testDaemonNotificationWithoutRuleHasPlainTitle() {
    let content = NotificationManager.makeContent(for: DaemonNotification(rule: "", message: "Config reloaded"))
    XCTAssertEqual(content.title, "Avella")
  }

  func testDaemonNotificationWithoutPathCarriesNothingToReveal() {
    let content = NotificationManager.makeContent(for: DaemonNotification(rule: "upload", message: "Uploaded"))
    XCTAssertNil(content.userInfo[NotificationManager.filePathUserInfoKey])
  }

  // MARK: Private

  private func makeFile(
    _ name: String,
    rule: String = "test",
    action: String = "move \u{2192} /dest",
    dryRun: Bool = false,
    time: String = "2026-03-27T10:00:00Z",
    path: String? = nil,
    notified: Bool? = nil,
  ) -> RecentFile {
    let pathField = path.map { #", "path": "\#($0)""# } ?? ""
    let notifiedField = notified.map { #", "notified": \#($0)"# } ?? ""
    let json = """
      {
          "filename": "\(name)",
          "rule": "\(rule)",
          "action": "\(action)",
          "dry_run": \(dryRun),
          "time": "\(time)"\(pathField)\(notifiedField)
      }
      """
    return try! JSONDecoder.avella().decode(RecentFile.self, from: Data(json.utf8))
  }

}
