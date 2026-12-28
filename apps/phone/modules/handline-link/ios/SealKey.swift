import CryptoKit
import Foundation
import Security

// The phone's key of its own that notices are sealed for: X-Wing (X25519 with ML-KEM-768), so a recording of a notice stays closed if
// X25519 is broken later. One for the phone, made the first time it is asked for and kept in the Keychain group the notice extension
// shares, which opens notices with it (Sealed.swift). Only the seed is kept. iOS before 26 has no X-Wing: such a phone gives no key and
// its notices stay sealed for its X25519 key.
@available(iOS 26.0, *)
enum SealKey {
  private static let account = "phone/seal/xwing"
  /** The HPKE suite the master seals with (hpke.MLKEM768X25519, HKDF-SHA256, ChaCha20-Poly1305). */
  static let suite = HPKE.Ciphersuite(kem: .XWingMLKEM768X25519, kdf: .HKDF_SHA256, aead: .chaChaPoly)
  /** The length of the encapsulated key at the front of a notice sealed for it. */
  static let encapsulatedCount = 1120

  /** The kept key; a new one when none is kept yet and `make`. */
  static func privateKey(make: Bool) -> XWingMLKEM768X25519.PrivateKey? {
    if let seed = read(), let key = try? XWingMLKEM768X25519.PrivateKey(seedRepresentation: seed, publicKey: nil) { return key }
    guard make, let key = try? XWingMLKEM768X25519.PrivateKey.generate(), keep(key.seedRepresentation) else { return nil }
    return read().flatMap { try? XWingMLKEM768X25519.PrivateKey(seedRepresentation: $0, publicKey: nil) } ?? key
  }

  /** The public key as the master takes it (base64url, no padding). */
  static func publicKey() -> String? {
    guard let key = privateKey(make: true) else { return nil }
    return key.publicKey.rawRepresentation.base64EncodedString()
      .replacingOccurrences(of: "+", with: "-").replacingOccurrences(of: "/", with: "_").replacingOccurrences(of: "=", with: "")
  }

  private static let service = "dev.handline.phone"
  private static let group = Bundle.main.object(forInfoDictionaryKey: "HandlineKeychainGroup") as? String

  private static func read() -> Data? {
    let q: [CFString: Any] = [
      kSecClass: kSecClassGenericPassword, kSecAttrService: service, kSecAttrAccount: account, kSecReturnData: true,
    ]
    var out: AnyObject?
    return SecItemCopyMatching(q as CFDictionary, &out) == errSecSuccess ? out as? Data : nil
  }

  private static func keep(_ seed: Data) -> Bool {
    var q: [CFString: Any] = [
      kSecClass: kSecClassGenericPassword, kSecAttrService: service, kSecAttrAccount: account, kSecValueData: seed,
      kSecAttrAccessible: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly,
    ]
    if let group { q[kSecAttrAccessGroup] = group }
    let status = SecItemAdd(q as CFDictionary, nil)
    return status == errSecSuccess || status == errSecDuplicateItem
  }
}
