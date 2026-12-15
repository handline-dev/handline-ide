import ExpoModulesCore
import Phone
import Security

// The Go client: the device token is kept here, in the Keychain, and given to Go at each connection; JavaScript never sees it.
public class HandlineLinkModule: Module {
  private lazy var receiver = Receiver(module: self)

  public func definition() -> ModuleDefinition {
    Name("HandlineLink")
    Events("message", "closed")

    Function("joined") { () -> Bool in
      PhoneJoined(Self.home()) && Keychain.token() != nil
    }

    AsyncFunction("join") { (link: String, name: String) -> String in
      var err: NSError?
      let token = PhoneJoin(Self.home(), link, name, &err)
      if let err { throw err }
      try Keychain.save(token)
      return "joined"
    }

    AsyncFunction("connect") { () -> String in
      guard let token = Keychain.token() else { throw NSError(domain: "HandlineLink", code: 1, userInfo: [NSLocalizedDescriptionKey: "not joined"]) }
      var err: NSError?
      let r = PhoneConnect(Self.home(), token, self.receiver, &err)
      if let err { throw err }
      return r
    }

    AsyncFunction("send") { (conn: Int64, data: String) in
      var err: NSError?
      PhoneSend(conn, data, &err)
      if let err { throw err }
    }

    Function("close") { (conn: Int64) in PhoneClose(conn) }
    Function("ways") { () -> String in PhoneWays() }
    // Frames of the main thread since framesStart: how many, how many came late, and the longest gap between two.
    Function("framesStart") { () in DispatchQueue.main.async { Frames.shared.start() } }
    Function("frames") { () -> String in Frames.shared.said }
    Function("setDirectDown") { (down: Bool) in PhoneSetDirectDown(down) }

    // How long ago this process started, in ms: the trial's cold start is measured from it.
    Function("sinceStart") { () -> Double in
      var info = kinfo_proc()
      var size = MemoryLayout<kinfo_proc>.stride
      var mib: [Int32] = [CTL_KERN, KERN_PROC, KERN_PROC_PID, getpid()]
      sysctl(&mib, 4, &info, &size, nil, 0)
      let st = info.kp_proc.p_un.__p_starttime
      return (Date().timeIntervalSince1970 - (Double(st.tv_sec) + Double(st.tv_usec) / 1e6)) * 1000
    }
  }

  static func home() -> String {
    let dir = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0].appendingPathComponent("handline")
    try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
    return dir.path
  }
}

final class Receiver: NSObject, PhoneReceiverProtocol {
  weak var module: HandlineLinkModule?
  init(module: HandlineLinkModule) { self.module = module }
  func message(_ conn: Int64, data: String?) { module?.sendEvent("message", ["conn": conn, "data": data ?? ""]) }
  func closed(_ conn: Int64, why: String?) { module?.sendEvent("closed", ["conn": conn, "why": why ?? ""]) }
}

final class Frames: NSObject {
  static let shared = Frames()
  private var link: CADisplayLink?
  private var last = 0.0, worst = 0.0
  private var n = 0, late = 0
  var said: String { "\(n) frames, \(late) late, longest \(Int(worst * 1000)) ms" }
  func start() {
    last = 0; worst = 0; n = 0; late = 0
    if link != nil { return }
    link = CADisplayLink(target: self, selector: #selector(tick))
    link?.add(to: .main, forMode: .common)
  }
  @objc func tick(_ l: CADisplayLink) {
    let now = CACurrentMediaTime()
    if last > 0 {
      let gap = now - last
      n += 1
      worst = max(worst, gap)
      if gap > l.duration * 1.5 { late += 1 }
    }
    last = now
  }
}

enum Keychain {
  static let query: [String: Any] = [kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: "dev-handline-token"]
  static func token() -> String? {
    var q = query
    q[kSecReturnData as String] = true
    var out: AnyObject?
    guard SecItemCopyMatching(q as CFDictionary, &out) == errSecSuccess, let d = out as? Data else { return nil }
    return String(data: d, encoding: .utf8)
  }
  static func save(_ token: String) throws {
    SecItemDelete(query as CFDictionary)
    var q = query
    q[kSecValueData as String] = Data(token.utf8)
    q[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
    let st = SecItemAdd(q as CFDictionary, nil)
    if st != errSecSuccess { throw NSError(domain: NSOSStatusErrorDomain, code: Int(st)) }
  }
}
