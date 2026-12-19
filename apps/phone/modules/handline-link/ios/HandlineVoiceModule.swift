import ExpoModulesCore
import UIKit

// Push-to-talk for JavaScript (src/voice.ts): Dictation's events as "heard", one object each, in the shape the app's dictation reads.
// Reading aloud is expo-speech's.
public class HandlineVoiceModule: Module {
  private var dictation: Dictation?

  public func definition() -> ModuleDefinition {
    Name("HandlineVoice")
    Events("heard")

    Function("language") { () -> String in Locale.preferredLanguages.first ?? "en-US" }
    AsyncFunction("listen") { (lang: String) async -> Void in await self.listen(lang) }
    AsyncFunction("stop") { () async -> Void in await self.stop() }
    AsyncFunction("cancel") { () async -> Void in await self.cancel() }
    AsyncFunction("openSettings") { () async -> Void in await self.openSettings() }
  }

  @MainActor private func ear() -> Dictation {
    if let d = dictation { return d }
    let d = Dictation { [weak self] e in self?.sendEvent("heard", Self.event(e)) }
    dictation = d
    return d
  }

  @MainActor private func listen(_ lang: String) async { await ear().start(language: lang) }
  @MainActor private func stop() async { await ear().stop() }
  @MainActor private func cancel() async { await ear().cancel() }

  @MainActor private func openSettings() async {
    guard let url = URL(string: UIApplication.openSettingsURLString) else { return }
    await UIApplication.shared.open(url)
  }

  private static func event(_ e: DictationEvent) -> [String: Any] {
    switch e {
    case .started: return ["ev": "started"]
    case .partial(let t): return ["ev": "partial", "text": t]
    case .final(let t): return ["ev": "final", "text": t]
    case .level(let db): return ["ev": "level", "db": Double(db)]
    case .ended(let r): return ["ev": "ended", "reason": r]
    case .denied(let w): return ["ev": "denied", "what": w]
    case .failed(let m): return ["ev": "failed", "message": m]
    }
  }
}
