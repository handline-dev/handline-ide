import CryptoKit
import Foundation
import Security

// A notice as the master sealed it for this phone (docs/account-server.md, What is sealed), opened with the phone's own key of the
// cluster it came from. The app and the notice extension both open it; neither writes anything.
struct Sealed: Decodable {
  var title: String?
  var body: String?
  var kind: String?
  var id: String?
  var ask: String?
  var subject: String?
  var quiet: Bool?
  var withdraw: String?
  /** The cluster whose key opened it. */
  var cluster = ""

  private enum CodingKeys: String, CodingKey { case title, body, kind, id, ask, subject, quiet, withdraw }

  static let answer = "answer"
  static let denyOnly = "deny-only"

  static let service = "dev.handline.phone"
  private static let info = "handline notice v1 "

  /** The notice in a push's payload, nil when none of the joined clusters' keys opens it (or the iOS is older than HPKE). */
  static func open(_ payload: [AnyHashable: Any]) -> Sealed? {
    guard #available(iOS 17.0, *), let text = payload["sealed"] as? String, let raw = base64url(text), raw.count > 32 else { return nil }
    for cluster in clusters() {
      guard let token = joinedToken(cluster) else { continue }
      let hash = SHA256.hash(data: Data(token.utf8)).map { String(format: "%02x", $0) }.joined()
      let info = Data((info + hash).utf8)
      // The hybrid seal first, for the phone that gave its X-Wing key; a notice sealed before it did is opened with the X25519 key.
      guard var s = openHybrid(raw, info) ?? openOld(raw, info, cluster) else { continue }
      s.cluster = cluster
      return s
    }
    return nil
  }

  @available(iOS 17.0, *)
  private static func openHybrid(_ raw: Data, _ info: Data) -> Sealed? {
    guard #available(iOS 26.0, *), raw.count > SealKey.encapsulatedCount, let key = SealKey.privateKey(make: false),
      var r = try? HPKE.Recipient(
        privateKey: key, ciphersuite: SealKey.suite, info: info, encapsulatedKey: raw.prefix(SealKey.encapsulatedCount)),
      let plain = try? r.open(raw.dropFirst(SealKey.encapsulatedCount))
    else { return nil }
    return try? JSONDecoder().decode(Sealed.self, from: plain)
  }

  @available(iOS 17.0, *)
  private static func openOld(_ raw: Data, _ info: Data, _ cluster: String) -> Sealed? {
    guard let key = privateKey(cluster),
      var r = try? HPKE.Recipient(
        privateKey: key, ciphersuite: .Curve25519_SHA256_ChachaPoly, info: info, encapsulatedKey: raw.prefix(32)),
      let plain = try? r.open(raw.dropFirst(32))
    else { return nil }
    return try? JSONDecoder().decode(Sealed.self, from: plain)
  }

  /** The clusters that keep a key of the phone's own here: the roots of the "<root>/relay-keys/static" entries. */
  private static func clusters() -> [String] {
    let q: [CFString: Any] = [
      kSecClass: kSecClassGenericPassword, kSecAttrService: service, kSecMatchLimit: kSecMatchLimitAll, kSecReturnAttributes: true,
    ]
    var out: AnyObject?
    guard SecItemCopyMatching(q as CFDictionary, &out) == errSecSuccess, let items = out as? [[CFString: Any]] else { return [] }
    return items.compactMap { item in
      guard let account = item[kSecAttrAccount] as? String, account.hasSuffix("/relay-keys/static") else { return nil }
      return String(account.dropLast("/relay-keys/static".count))
    }
  }

  private static func entry(_ account: String) -> Data? {
    let q: [CFString: Any] = [
      kSecClass: kSecClassGenericPassword, kSecAttrService: service, kSecAttrAccount: account, kSecReturnData: true,
    ]
    var out: AnyObject?
    return SecItemCopyMatching(q as CFDictionary, &out) == errSecSuccess ? out as? Data : nil
  }

  private static func privateKey(_ cluster: String) -> Curve25519.KeyAgreement.PrivateKey? {
    struct Kept: Decodable { let Private: String }
    guard let data = entry("\(cluster)/relay-keys/static"), let kept = try? JSONDecoder().decode(Kept.self, from: data),
      let raw = base64url(kept.Private)
    else { return nil }
    return try? Curve25519.KeyAgreement.PrivateKey(rawRepresentation: raw)
  }

  /** The phone's device token at the cluster's master, whose hash the notice was sealed with. */
  private static func joinedToken(_ cluster: String) -> String? {
    struct Kept: Decodable { let token: String }
    guard let data = entry("\(cluster)/master/credential") else { return nil }
    return try? JSONDecoder().decode(Kept.self, from: data).token
  }

  private static func base64url(_ s: String) -> Data? {
    var b = s.replacingOccurrences(of: "-", with: "+").replacingOccurrences(of: "_", with: "/")
    b += String(repeating: "=", count: (4 - b.count % 4) % 4)
    return Data(base64Encoded: b)
  }

  /** What a tap opens, kept on the shown notice. */
  var tap: [String: String] {
    var tap = ["cluster": cluster, "kind": kind ?? "", "id": id ?? ""]
    tap["subject"] = subject
    return tap
  }

  /** The actions available on the notice. The daemon includes a subject when a proposal can take Allow. */
  var category: String? {
    guard ask == "allow" else { return nil }
    switch kind {
    case "prompt": return Self.answer
    case "proposal": return subject?.isEmpty == false ? Self.answer : Self.denyOnly
    default: return nil
    }
  }
}
