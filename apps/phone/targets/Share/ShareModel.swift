import Foundation
import Phone
import UniformTypeIdentifiers

/** One thing shared: a file kept in this extension's temporary folder, a link, or words that go into the message. */
struct Shared: Identifiable {
  enum Kind { case file, image, link }
  let id = UUID()
  var kind: Kind
  var name: String
  var detail: String
  var path: String?
  var mime: String
}

/** A chat the shared things can go to. */
struct Target: Identifiable, Decodable, Hashable {
  var key: String
  var name: String
  var workspace: String
  var id: String { key }
}

private struct Cluster: Decodable {
  var id: String
  var picked: Bool
}

final class ShareReceiver: NSObject, PhoneReceiverProtocol {
  func message(_ conn: Int64, data: String?) {}
  func closed(_ conn: Int64, why: String?) {}
  func removed(_ cluster: String?, name: String?) {}
}

@MainActor
final class ShareModel: ObservableObject {
  enum Phase { case loading, unpaired, empty, ready }

  @Published var phase = Phase.loading
  @Published var items: [Shared] = []
  @Published var message = ""
  @Published var targets: [Target] = []
  @Published var chosen: Target?
  @Published var sending = false
  @Published var recent: [Target] = []

  private let context: NSExtensionContext?
  private let finish: () -> Void
  private let cancelled: () -> Void
  private let alert: (String, @escaping () -> Void) -> Void
  let openApp: () -> Void
  private let receiver = ShareReceiver()
  private lazy var client: PhoneClient? = {
    let keys = Keychain()
    return PhoneClient(keys, recv: receiver)
  }()
  private var cluster = ""
  private let defaults = UserDefaults.standard
  private let folder = FileManager.default.temporaryDirectory.appendingPathComponent("shared-\(UUID().uuidString)")

  init(
    context: NSExtensionContext?, finish: @escaping () -> Void, cancel: @escaping () -> Void,
    alert: @escaping (String, @escaping () -> Void) -> Void, openApp: @escaping () -> Void
  ) {
    self.context = context
    self.finish = finish
    self.cancelled = cancel
    self.alert = alert
    self.openApp = openApp
  }

  var canSend: Bool { phase == .ready && chosen != nil && !sending && (!items.isEmpty || !message.trimmingCharacters(in: .whitespaces).isEmpty) }

  func cancel() {
    try? FileManager.default.removeItem(at: folder)
    cancelled()
  }

  func load() {
    try? FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
    Task {
      await readItems()
      await readTargets()
    }
  }

  private func readTargets() async {
    var failure: NSError?
    guard let client, let text = client.clusters(&failure).data(using: .utf8), failure == nil,
      let list = try? JSONDecoder().decode([Cluster].self, from: text), let one = list.first(where: { $0.picked }) ?? list.first
    else { return phase = .unpaired }
    cluster = one.id
    do {
      let json = try await Task.detached { [client] () throws -> String in
        var failure: NSError?
        let said = client.shareAgents(one.id, error: &failure)
        if let failure { throw failure }
        return said
      }.value
      targets = try JSONDecoder().decode([Target].self, from: Data(json.utf8))
    } catch {
      return alert(reason(error)) { [weak self] in Task { await self?.readTargets() } }
    }
    guard !targets.isEmpty else { return phase = .empty }
    let keys = defaults.stringArray(forKey: "recent.\(cluster)") ?? []
    recent = keys.compactMap { key in targets.first { $0.key == key } }
    chosen = recent.first ?? targets.first
    if recent.isEmpty { recent = Array(targets.prefix(3)) }
    phase = .ready
  }

  func send() {
    guard let client, let chosen, canSend else { return }
    sending = true
    let links = items.filter { $0.kind == .link }.map(\.detail)
    let body = ([message.trimmingCharacters(in: .whitespacesAndNewlines)] + links).filter { !$0.isEmpty }.joined(separator: "\n\n")
    let files = items.compactMap { item -> [String: String]? in
      guard let path = item.path else { return nil }
      return ["path": path, "name": item.name, "mime": item.mime]
    }
    let list = String(data: (try? JSONSerialization.data(withJSONObject: files)) ?? Data("[]".utf8), encoding: .utf8) ?? "[]"
    let id = cluster
    Task {
      do {
        try await Task.detached { try client.shareSend(id, agent: chosen.key, body: body, files: list) }.value
        remember(chosen)
        try? FileManager.default.removeItem(at: folder)
        finish()
      } catch {
        sending = false
        alert(reason(error)) { [weak self] in self?.send() }
      }
    }
  }

  private func remember(_ target: Target) {
    let keys = ([target.key] + (defaults.stringArray(forKey: "recent.\(cluster)") ?? []).filter { $0 != target.key }).prefix(3)
    defaults.set(Array(keys), forKey: "recent.\(cluster)")
  }

  private func reason(_ error: Error) -> String {
    let said = (error as NSError).localizedDescription
    return said.isEmpty ? "The computer did not take it." : said
  }

  // MARK: reading what was shared

  private func readItems() async {
    let providers = (context?.inputItems as? [NSExtensionItem])?.flatMap { $0.attachments ?? [] } ?? []
    var said: [String] = []
    for provider in providers {
      if let item = await file(provider) {
        items.append(item)
      } else if provider.hasItemConformingToTypeIdentifier(UTType.url.identifier), let url = await link(provider) {
        items.append(Shared(kind: .link, name: url.host ?? url.absoluteString, detail: url.absoluteString, path: nil, mime: ""))
      } else if provider.hasItemConformingToTypeIdentifier(UTType.plainText.identifier), let text = await words(provider) {
        said.append(text)
      }
    }
    message = said.joined(separator: "\n\n")
  }

  private func link(_ provider: NSItemProvider) async -> URL? {
    await withCheckedContinuation { go in
      _ = provider.loadObject(ofClass: URL.self) { url, _ in go.resume(returning: url) }
    }
  }

  private func words(_ provider: NSItemProvider) async -> String? {
    await withCheckedContinuation { go in
      _ = provider.loadObject(ofClass: String.self) { text, _ in go.resume(returning: text) }
    }
  }

  /** A provider that carries a file (a document, a picture, a video) is copied out of iOS's temporary copy, which ends with the call. */
  private func file(_ provider: NSItemProvider) async -> Shared? {
    let types = provider.registeredTypeIdentifiers.compactMap { UTType($0) }
    let isFile =
      provider.hasItemConformingToTypeIdentifier(UTType.fileURL.identifier)
      || types.contains { $0.conforms(to: .image) || $0.conforms(to: .movie) || $0.conforms(to: .pdf) }
    guard isFile else { return nil }
    let type =
      types.first { $0.conforms(to: .image) || $0.conforms(to: .movie) || $0.conforms(to: .pdf) }
      ?? types.first { $0.conforms(to: .data) && $0 != .url && $0 != .fileURL } ?? .data
    let folder = self.folder
    return await withCheckedContinuation { go in
      provider.loadFileRepresentation(forTypeIdentifier: type.identifier) { url, _ in
        guard let url else { return go.resume(returning: nil) }
        let name = provider.suggestedName.map { $0.contains(".") || type.preferredFilenameExtension == nil ? $0 : "\($0).\(type.preferredFilenameExtension!)" } ?? url.lastPathComponent
        let kept = folder.appendingPathComponent(UUID().uuidString).appendingPathComponent(name)
        try? FileManager.default.createDirectory(at: kept.deletingLastPathComponent(), withIntermediateDirectories: true)
        guard (try? FileManager.default.copyItem(at: url, to: kept)) != nil else { return go.resume(returning: nil) }
        let size = (try? kept.resourceValues(forKeys: [.fileSizeKey]).fileSize) ?? 0
        let mime = type.preferredMIMEType ?? "application/octet-stream"
        go.resume(
          returning: Shared(
            kind: type.conforms(to: .image) ? .image : .file, name: name, detail: ByteCountFormatter.string(fromByteCount: Int64(size), countStyle: .file),
            path: kept.path, mime: mime))
      }
    }
  }
}
