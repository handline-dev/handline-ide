import ExpoModulesCore
import Phone
import UIKit
import UserNotifications

// The phone's notices: iOS's leave to show them, the push address each joined cluster's master is given, what a tap opens, the notice
// a newer one or an answer elsewhere takes down, and Allow and Deny given on the notice itself, by Go on a connection of its own.
final class Notices: NSObject, UNUserNotificationCenterDelegate {
  static let shared = Notices()

  private let lock = NSLock()
  private var opened: [String: String]?
  /** Tells JavaScript that a tap waits in openedNotice; nil until the module is there. */
  var ready: (([String: String]) -> Void)? {
    get { lock.lock(); defer { lock.unlock() }; return _ready }
    set { lock.lock(); _ready = newValue; lock.unlock() }
  }
  private var _ready: (([String: String]) -> Void)?

  func start() {
    let center = UNUserNotificationCenter.current()
    center.delegate = self
    let allow = UNNotificationAction(identifier: "allow", title: "Allow", options: [.authenticationRequired])
    let deny = UNNotificationAction(identifier: "deny", title: "Deny", options: [.authenticationRequired, .destructive])
    center.setNotificationCategories([
      UNNotificationCategory(identifier: Sealed.answer, actions: [allow, deny], intentIdentifiers: []),
      UNNotificationCategory(identifier: Sealed.denyOnly, actions: [deny], intentIdentifiers: []),
    ])
    Task {
      if await center.notificationSettings().authorizationStatus == .authorized {
        await MainActor.run { UIApplication.shared.registerForRemoteNotifications() }
      }
    }
  }

  /** Asks iOS for leave once; after that it answers what was decided. */
  func ask() async -> String {
    let center = UNUserNotificationCenter.current()
    if await center.notificationSettings().authorizationStatus == .notDetermined {
      _ = try? await center.requestAuthorization(options: [.alert, .badge, .sound])
    }
    let now = await leave()
    if now == "granted" { await MainActor.run { UIApplication.shared.registerForRemoteNotifications() } }
    return now
  }

  func leave() async -> String {
    switch await UNUserNotificationCenter.current().notificationSettings().authorizationStatus {
    case .notDetermined: return "undecided"
    case .denied: return "denied"
    default: return "granted"
    }
  }

  func takeOpened() -> [String: String]? {
    lock.lock()
    defer { lock.unlock() }
    let tap = opened
    opened = nil
    return tap
  }

  func gotToken(_ token: Data) {
    HandlineLinkModule.client.setPushToken(
      token.map { String(format: "%02x", $0) }.joined(), sandbox: Self.sandbox, sealPub: Self.sealPublicKey)
  }

  /** The phone's X-Wing key notices are sealed for; "" before iOS 26, which has none. */
  private static var sealPublicKey: String {
    if #available(iOS 26.0, *) { return SealKey.publicKey() ?? "" }
    return ""
  }

  /** Whether this build's address is of Apple's sandbox: its provisioning profile says aps-environment development. */
  private static let sandbox: Bool = {
    guard let url = Bundle.main.url(forResource: "embedded", withExtension: "mobileprovision"),
      let text = try? String(contentsOf: url, encoding: .isoLatin1)
    else { return true }  // a simulator build has no profile
    return text.range(of: "<key>aps-environment</key>\\s*<string>development</string>", options: .regularExpression) != nil
  }()

  /** A silent push: one that takes down a notice answered elsewhere. */
  func background(_ payload: [AnyHashable: Any]) -> UIBackgroundFetchResult {
    guard let sealed = Sealed.open(payload), let gone = sealed.withdraw else { return .noData }
    UNUserNotificationCenter.current().removeDeliveredNotifications(withIdentifiers: [gone])
    return .newData
  }

  func userNotificationCenter(
    _ center: UNUserNotificationCenter, willPresent notification: UNNotification
  ) async -> UNNotificationPresentationOptions {
    [.banner, .list, .sound]
  }

  func userNotificationCenter(_ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse) async {
    let content = response.notification.request.content
    let tap = content.userInfo["tap"] as? [String: String] ?? [:]
    switch response.actionIdentifier {
    case "allow", "deny":
      await answer(tap, allow: response.actionIdentifier == "allow", title: content.title)
    case UNNotificationDefaultActionIdentifier:
      guard tap["cluster"]?.isEmpty == false else { return }
      lock.lock()
      opened = tap
      lock.unlock()
      ready?(tap)
    default:
      return
    }
  }

  /** Sends the answer within the time iOS gives; if it cannot, a notice says it was not sent and opens the item. */
  private func answer(_ tap: [String: String], allow: Bool, title: String) async {
    let app = await UIApplication.shared
    let task = await app.beginBackgroundTask(withName: "answer")
    defer { Task { await app.endBackgroundTask(task) } }
    let sent: Bool = await withCheckedContinuation { done in
      DispatchQueue.global().async {
        do {
          try HandlineLinkModule.client.answer(tap["cluster"], kind: tap["kind"], item: tap["id"], subject: tap["subject"], allow: allow)
          done.resume(returning: true)
        } catch {
          done.resume(returning: false)
        }
      }
    }
    if sent { return }
    let notice = UNMutableNotificationContent()
    notice.title = "Not sent"
    notice.body = title
    notice.userInfo = ["tap": tap]
    try? await UNUserNotificationCenter.current().add(UNNotificationRequest(identifier: UUID().uuidString, content: notice, trigger: nil))
  }
}

// Gives Notices what iOS tells the app's delegate.
public final class NoticeDelegate: ExpoAppDelegateSubscriber {
  public func application(_ application: UIApplication, didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]? = nil) -> Bool {
    Notices.shared.start()
    return true
  }

  public func application(_ application: UIApplication, didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data) {
    Notices.shared.gotToken(deviceToken)
  }

  public func application(
    _ application: UIApplication, didReceiveRemoteNotification userInfo: [AnyHashable: Any],
    fetchCompletionHandler completionHandler: @escaping (UIBackgroundFetchResult) -> Void
  ) {
    completionHandler(Notices.shared.background(userInfo))
  }
}
