import ExpoModulesCore
import UIKit

// A view that takes pictures dragged onto it from another app and hands them on as JPEG files.
public class HandlineDropModule: Module {
  public func definition() -> ModuleDefinition {
    Name("HandlineDrop")
    View(DropView.self) {
      Events("onDrop")
    }
  }
}

final class DropView: ExpoView, UIDropInteractionDelegate {
  let onDrop = EventDispatcher()

  required init(appContext: AppContext? = nil) {
    super.init(appContext: appContext)
    addInteraction(UIDropInteraction(delegate: self))
  }

  func dropInteraction(_ interaction: UIDropInteraction, canHandle session: UIDropSession) -> Bool {
    session.canLoadObjects(ofClass: UIImage.self)
  }

  func dropInteraction(_ interaction: UIDropInteraction, sessionDidUpdate session: UIDropSession) -> UIDropProposal {
    UIDropProposal(operation: .copy)
  }

  func dropInteraction(_ interaction: UIDropInteraction, performDrop session: UIDropSession) {
    let group = DispatchGroup()
    let lock = NSLock()
    var files: [(Int, [String: String])] = []
    for (index, item) in session.items.enumerated() where item.itemProvider.canLoadObject(ofClass: UIImage.self) {
      group.enter()
      _ = item.itemProvider.loadObject(ofClass: UIImage.self) { object, _ in
        defer { group.leave() }
        guard let image = object as? UIImage, let data = image.jpegData(compressionQuality: 0.85) else { return }
        let name = "drop-\(UUID().uuidString).jpg"
        let url = FileManager.default.temporaryDirectory.appendingPathComponent(name)
        guard (try? data.write(to: url)) != nil else { return }
        lock.lock()
        files.append((index, ["uri": url.absoluteString, "name": name, "mime": "image/jpeg"]))
        lock.unlock()
      }
    }
    group.notify(queue: .main) { [weak self] in
      let ordered = files.sorted { $0.0 < $1.0 }.map { $0.1 }
      if !ordered.isEmpty { self?.onDrop(["files": ordered]) }
    }
  }
}
