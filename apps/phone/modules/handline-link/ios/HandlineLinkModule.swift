import ExpoModulesCore
import Network
import Phone
import UIKit

// The Go client for JavaScript: the clusters this phone joined, and the messages of the connection to the one it shows. No credential
// passes here: Go keeps them in the Keychain (Keychain.swift).
public class HandlineLinkModule: Module {
  // One Go client for the app's life: a JavaScript reload makes the module anew, not the client.
  static let receiver = Receiver()
  static let client: PhoneClient = {
    let keys = Keychain()
    keys.share()
    let client = PhoneClient(keys, recv: receiver)!
    client.setLAN(LanDoors())
    return client
  }()
  private static let network = NetworkWatch(client: client) { receiver.module?.sendEvent("path", [:]) }

  private let calls = DispatchQueue(label: "dev.handline.phone.calls", attributes: .concurrent)
  private let sends = DispatchQueue(label: "dev.handline.phone.sends") // messages leave in the order they were sent

  public func definition() -> ModuleDefinition {
    Name("HandlineLink")
    Events("message", "closed", "removed", "path", "notice")

    OnCreate {
      Self.receiver.module = self
      Self.network.start()
    }

    AsyncFunction("clusters") { () throws -> String in
      var err: NSError?
      let list = Self.client.clusters(&err)
      if let err { throw Refused(err) }
      return list
    }.runOnQueue(calls)

    AsyncFunction("join") { (link: String) throws -> String in
      let name = DispatchQueue.main.sync { UIDevice.current.name }
      var err: NSError?
      let id = Self.client.join(link, name: name, error: &err)
      if let err { throw Refused(err) }
      return id
    }.runOnQueue(calls)

    // With a provider, the system's sign-in sheet first; without one, the sign-in kept for the link.
    AsyncFunction("inviteSignIn") { (link: String, provider: String, promise: Promise) in
      let signIn = { (code: String, verifier: String) in
        self.calls.async {
          var err: NSError?
          let email = Self.client.inviteSign(in: link, code: code, verifier: verifier, error: &err)
          if let err { promise.reject(Refused(err)) } else { promise.resolve(email) }
        }
      }
      if provider.isEmpty { return signIn("", "") }
      let page: PhoneSignInPage
      do { page = try Self.client.inviteSign(inPage: link, provider: provider) } catch { return promise.reject(Refused(error)) }
      SignInSheet.code(page) { got in
        switch got {
        case .success(let code): signIn(code, page.verifier())
        case .failure(let e): promise.reject(e as? Exception ?? Refused(e))
        }
      }
    }

    AsyncFunction("inviteJoin") { (link: String, name: String) throws -> String in
      let device = DispatchQueue.main.sync { UIDevice.current.name }
      var err: NSError?
      let id = Self.client.inviteJoin(link, name: name, device: device, error: &err)
      if let err { throw Refused(err) }
      return id
    }.runOnQueue(calls)

    AsyncFunction("inviteDecline") { (link: String) throws in
      do { try Self.client.inviteDecline(link) } catch { throw Refused(error) }
    }.runOnQueue(calls)

    AsyncFunction("pick") { (cluster: String) throws in
      do { try Self.client.pick(cluster) } catch { throw Refused(error) }
    }.runOnQueue(calls)

    AsyncFunction("leave") { (cluster: String) throws -> Bool in
      var told: ObjCBool = false
      do { try Self.client.leave(cluster, ret0_: &told) } catch { throw Refused(error) }
      return told.boolValue
    }.runOnQueue(calls)

    AsyncFunction("connect") { (cluster: String) throws -> [String: Any] in
      let connection: PhoneConnection
      do { connection = try Self.client.connect(cluster) } catch { throw Refused(error) }
      return ["conn": connection.number, "way": connection.way]
    }.runOnQueue(calls)

    AsyncFunction("send") { (conn: Int64, data: String) throws in
      do { try Self.client.send(conn, data: data) } catch { throw Refused(error) }
    }.runOnQueue(sends)

    Function("close") { (conn: Int64) in Self.client.close(conn) }
    Function("networkAvailable") { () -> Bool? in Self.network.available() }

    View(AgentPageView.self) {
      Events("onPageError", "onPageLoaded")
      Prop("active") { (view: AgentPageView, active: Bool) in view.active = active }
      Prop("connection") { (view: AgentPageView, number: Int64) in view.connection = number }
      Prop("machine") { (view: AgentPageView, machine: String) in view.machine = machine }
      Prop("url") { (view: AgentPageView, url: String) in view.address = url }
      OnViewDidUpdateProps { (view: AgentPageView) in view.update() }
    }

    AsyncFunction("askNotices") { () async -> String in await Notices.shared.ask() }
    AsyncFunction("noticeLeave") { () async -> String in await Notices.shared.leave() }
    Function("openedNotice") { () -> [String: String]? in Notices.shared.takeOpened() }
  }
}

// What Go answered a call with, in its own words.
final class Refused: Exception, @unchecked Sendable {
  private let said: String
  init(_ error: Error) {
    said = error.localizedDescription
    super.init()
  }
  override var reason: String { said }
}

final class Receiver: NSObject, PhoneReceiverProtocol {
  weak var module: HandlineLinkModule? {
    didSet { Notices.shared.ready = { [weak module] tap in module?.sendEvent("notice", tap) } }
  }
  func message(_ conn: Int64, data: String?) { module?.sendEvent("message", ["conn": conn, "data": data ?? ""]) }
  func closed(_ conn: Int64, why: String?) { module?.sendEvent("closed", ["conn": conn, "why": why ?? ""]) }
  func removed(_ cluster: String?, name: String?) {
    module?.sendEvent("removed", ["cluster": cluster ?? "", "name": name ?? ""])
  }
}

// Tells Go when the way to the network changed, and when the app is back in front, as iOS stops its timers and may drop its connections
// while it is away.
final class NetworkWatch {
  private let client: PhoneClient
  private let told: () -> Void
  private let monitor = NWPathMonitor()
  private let queue = DispatchQueue(label: "dev.handline.phone.path")
  private var path: NWPath?
  private var started = false

  init(client: PhoneClient, told: @escaping () -> Void) {
    self.client = client
    self.told = told
  }

  func start() {
    if started { return }
    started = true
    monitor.pathUpdateHandler = { [weak self] new in
      guard let self else { return }
      let was = self.path
      self.path = new
      if let was {
        if was != new { self.changed() }
      } else {
        self.told()
      }
    }
    monitor.start(queue: queue)
    NotificationCenter.default.addObserver(forName: UIApplication.willEnterForegroundNotification, object: nil, queue: nil) { [weak self] _ in
      guard let self else { return }
      self.queue.async { self.changed() }
    }
  }

  func available() -> Bool? {
    queue.sync {
      switch path?.status {
      case .satisfied: return true
      case .unsatisfied: return false
      default: return nil
      }
    }
  }

  private func changed() {
    client.networkChanged()
    told()
  }
}
