import UserNotifications

// Opens a sealed notice with the phone's key and shows its title and words; one no key opens keeps the fixed words the push came with.
final class NotificationService: UNNotificationServiceExtension {
  private var handler: ((UNNotificationContent) -> Void)?
  private var shown: UNMutableNotificationContent?

  override func didReceive(_ request: UNNotificationRequest, withContentHandler handler: @escaping (UNNotificationContent) -> Void) {
    self.handler = handler
    guard let content = request.content.mutableCopy() as? UNMutableNotificationContent else { return handler(request.content) }
    shown = content
    if let sealed = Sealed.open(request.content.userInfo) {
      if let title = sealed.title { content.title = title }
      if let body = sealed.body { content.body = body }
      if sealed.quiet == true { content.sound = nil }
      content.userInfo["tap"] = sealed.tap
      if let category = sealed.category { content.categoryIdentifier = category }
    }
    self.handler = nil
    handler(content)
  }

  override func serviceExtensionTimeWillExpire() {
    if let handler, let shown { handler(shown) }
    handler = nil
  }
}
