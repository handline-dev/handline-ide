import Foundation
import Phone
import Security

// What Go keeps of each cluster, as generic passwords: this device only, readable once the phone was unlocked after a start. An entry's
// account is "<home>/<space>/<name>", whose parts are plain names without a slash.
final class Keychain: NSObject, PhoneKeychainProtocol {
  private func query(_ root: String?, _ space: String?, _ name: String?) -> [CFString: Any] {
    [
      kSecClass: kSecClassGenericPassword,
      kSecAttrService: "dev.handline.phone",
      kSecAttrAccount: "\(root ?? "")/\(space ?? "")/\(name ?? "")",
    ]
  }

  private func failure(_ status: OSStatus) -> NSError { NSError(domain: NSOSStatusErrorDomain, code: Int(status)) }

  func get(_ root: String?, space: String?, name: String?, error: NSErrorPointer) -> String {
    var q = query(root, space, name)
    q[kSecReturnData] = true
    var out: AnyObject?
    let status = SecItemCopyMatching(q as CFDictionary, &out)
    if status == errSecItemNotFound { return "" }
    guard status == errSecSuccess, let data = out as? Data, let value = String(data: data, encoding: .utf8) else {
      error?.pointee = failure(status == errSecSuccess ? errSecDecode : status)
      return ""
    }
    return value
  }

  func put(_ root: String?, space: String?, name: String?, value: String?) throws {
    let q = query(root, space, name)
    let kept: [CFString: Any] = [
      kSecValueData: Data((value ?? "").utf8),
      kSecAttrAccessible: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly,
    ]
    var status = SecItemUpdate(q as CFDictionary, kept as CFDictionary)
    if status == errSecItemNotFound { status = SecItemAdd(q.merging(kept) { $1 } as CFDictionary, nil) }
    if status != errSecSuccess { throw failure(status) }
  }

  func delete(_ root: String?, space: String?, name: String?) throws {
    let status = SecItemDelete(query(root, space, name) as CFDictionary)
    if status != errSecSuccess && status != errSecItemNotFound { throw failure(status) }
  }
}
