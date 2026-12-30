import ExpoModulesCore
import Phone
import UIKit
import WebKit

// A platform view whose private WebKit store is the only one given access to its page listener.
final class AgentPageView: ExpoView, WKNavigationDelegate {
  private static let hosts = ["127.0.0.1", "localhost", "[::1]"]

  var active = false
  var connection: Int64 = 0
  var machine = ""
  var address = ""
  let onPageError = EventDispatcher()
  let onPageLoaded = EventDispatcher()

  private var page: PhonePagePort?
  private var web: WKWebView?
  private var shown: Target?

  private struct Target: Equatable {
    let connection: Int64
    let machine: String
    let address: URL
  }

  required init(appContext: AppContext? = nil) {
    super.init(appContext: appContext)
    NotificationCenter.default.addObserver(self, selector: #selector(background), name: UIApplication.didEnterBackgroundNotification, object: nil)
    NotificationCenter.default.addObserver(self, selector: #selector(update), name: UIApplication.didBecomeActiveNotification, object: nil)
  }

  override func didMoveToWindow() {
    super.didMoveToWindow()
    if window == nil { stop() } else { update() }
  }

  @objc private func background() { stop() }

  @objc func update() {
    guard active, window != nil, UIApplication.shared.applicationState != .background,
          connection > 0, !machine.isEmpty, let url = URL(string: address) else {
      stop()
      return
    }
    let target = Target(connection: connection, machine: machine, address: url)
    guard shown != target else { return }
    stop()
    guard url.scheme == "http", Self.loopback(url), url.user == nil, url.password == nil else {
      onPageError(["message": "This page needs an HTTP localhost address"])
      return
    }
    do {
      let port = try HandlineLinkModule.client.openPagePort(target.connection, node: target.machine, port: url.port ?? 80)
      page = port
      shown = target
      show(target, port)
    } catch {
      onPageError(["message": error.localizedDescription])
    }
  }

  private func show(_ target: Target, _ port: PhonePagePort) {
    let config = WKWebViewConfiguration()
    config.websiteDataStore = .nonPersistent()
    // Off by default on iPhone: a video that plays then takes the whole screen, whatever the page's playsinline says.
    config.allowsInlineMediaPlayback = true
    let view = WKWebView(frame: bounds, configuration: config)
    view.autoresizingMask = [.flexibleWidth, .flexibleHeight]
    view.navigationDelegate = self
    web = view
    addSubview(view)

    Task { @MainActor [weak self] in
      do {
        let rule = try await Self.cookieRule(port: target.address.port ?? 80)
        guard self?.web === view else { return }
        view.configuration.userContentController.add(rule)
        let header = "\(port.cookieName())=\(port.cookieValue()); Path=/; HttpOnly; SameSite=Lax"
        for host in Self.hosts {
          guard let origin = URL(string: "http://\(host)/") else { continue }
          let cookies = HTTPCookie.cookies(withResponseHeaderFields: ["Set-Cookie": header], for: origin)
          for cookie in cookies { await config.websiteDataStore.httpCookieStore.setCookie(cookie) }
        }
        if self?.web === view { view.load(URLRequest(url: target.address)) }
      } catch {
        guard self?.web === view else { return }
        self?.stop()
        self?.onPageError(["message": "The page could not be opened"])
      }
    }
  }

  // Cookies are scoped to the host. Strip them on every other port, including redirects and WebSocket upgrades.
  @MainActor private static func cookieRule(port: Int) async throws -> WKContentRuleList {
    var rules = [["trigger": ["url-filter": ".*"], "action": ["type": "block-cookies"]]]
    let suffixes = port == 80 ? ["", ":80"] : [":\(port)"]
    for scheme in ["http", "ws"] {
      for host in hosts {
        let escaped = NSRegularExpression.escapedPattern(for: host)
        for suffix in suffixes {
          rules.append([
            "trigger": ["url-filter": "^\(scheme)://\(escaped)\(suffix)/"],
            "action": ["type": "ignore-previous-rules"]
          ])
        }
      }
    }
    let json = try JSONEncoder().encode(rules)
    guard let rule = try await WKContentRuleListStore.default().compileContentRuleList(
      forIdentifier: "handline-agent-page-\(port)", encodedContentRuleList: String(decoding: json, as: UTF8.self)
    ) else {
      throw CocoaError(.featureUnsupported)
    }
    return rule
  }

  private func stop() {
    web?.navigationDelegate = nil
    web?.stopLoading()
    web?.removeFromSuperview()
    web = nil
    page?.close()
    page = nil
    shown = nil
  }

  deinit { page?.close() }

  private static func loopback(_ url: URL) -> Bool {
    guard let host = url.host?.lowercased() else { return false }
    return hosts.contains(host) || host == "::1"
  }

  func webView(
    _ webView: WKWebView, decidePolicyFor action: WKNavigationAction,
    decisionHandler: @escaping (WKNavigationActionPolicy) -> Void
  ) {
    // The authenticated data store belongs to the page and its aliases on this port.
    guard let url = action.request.url, let target = shown,
          action.targetFrame != nil, url.scheme == "http", Self.loopback(url),
          (url.port ?? 80) == (target.address.port ?? 80) else {
      decisionHandler(.cancel)
      return
    }
    decisionHandler(.allow)
  }

  func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
    guard web === webView, (error as NSError).code != NSURLErrorCancelled else { return }
    stop()
    onPageError(["message": "The page could not be opened"])
  }

  func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
    guard web === webView else { return }
    onPageLoaded()
  }

  func webView(
    _ webView: WKWebView, decidePolicyFor response: WKNavigationResponse,
    decisionHandler: @escaping (WKNavigationResponsePolicy) -> Void
  ) {
    guard web === webView, response.isForMainFrame,
          let http = response.response as? HTTPURLResponse,
          let issue = http.value(forHTTPHeaderField: "Handline-Page-Error") else {
      decisionHandler(.allow)
      return
    }
    decisionHandler(.cancel)
    stop()
    onPageError(["message": issue == "direct" ? "Same network only" : "The page could not be opened"])
  }
}
