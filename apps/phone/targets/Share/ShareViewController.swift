import SwiftUI
import UIKit

// The sheet iOS opens when something is shared to Handline: pick the chat, add a line, send. It sends from here, with a connection of its
// own (ShareModel), so the person never leaves the app they shared from.
final class ShareViewController: UIViewController {
  private lazy var model = ShareModel(
    context: extensionContext,
    finish: { [weak self] in self?.extensionContext?.completeRequest(returningItems: nil) },
    cancel: { [weak self] in self?.extensionContext?.cancelRequest(withError: NSError(domain: "dev.handline.share", code: 0)) },
    alert: { [weak self] reason, retry in self?.fail(reason, retry: retry) },
    openApp: { [weak self] in self?.openApp() })

  override func viewDidLoad() {
    super.viewDidLoad()
    let host = UIHostingController(rootView: ShareView(model: model))
    addChild(host)
    host.view.frame = view.bounds
    host.view.autoresizingMask = [.flexibleWidth, .flexibleHeight]
    view.addSubview(host.view)
    host.didMove(toParent: self)
    model.load()
  }

  /** A refused send leaves the sheet open: the reason, and Try Again. */
  private func fail(_ reason: String, retry: @escaping () -> Void) {
    let alert = UIAlertController(title: "Could not send", message: reason, preferredStyle: .alert)
    alert.addAction(UIAlertAction(title: "Cancel", style: .cancel))
    alert.addAction(UIAlertAction(title: "Try Again", style: .default) { _ in retry() })
    present(alert, animated: true)
  }

  /** An extension has no way to open its app that Apple documents; the responder chain reaches the application that hosts it. */
  private func openApp() {
    guard let url = URL(string: "handline://") else { return }
    var responder: UIResponder? = self
    while let next = responder?.next {
      responder = next
      if let application = next as? UIApplication {
        application.open(url)
        break
      }
    }
    extensionContext?.completeRequest(returningItems: nil)
  }
}
