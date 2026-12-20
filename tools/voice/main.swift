// handline-voice: the Mac app's speech, one JSON object per line each way (apps/electron/src/voice.ts drives it). Dictation is the
// iPhone app's own (apps/phone/modules/handline-link/ios/Dictation.swift); record is the microphone alone, for the app's own model
// (Recorder.swift); reading aloud is the system's voices. It exits when its input closes, so it goes with the app.
//
// In:  {"op":"listen","lang":"ko-KR"} {"op":"record"} {"op":"stop"} {"op":"cancel"} {"op":"voices"}
//      {"op":"say","n":1,"text":"...","voice":"<id>"|null,"lang":"ko-KR"} {"op":"pause"} {"op":"resume"} {"op":"hush"}
// Out: {"ev":"started"} {"ev":"partial","text"} {"ev":"final","text"} {"ev":"level","db"} {"ev":"ended","reason"}
//      {"ev":"audio","pcm":"<base64 16 kHz mono 16-bit little-endian>"} {"ev":"denied","what"} {"ev":"failed","message"}
//      {"ev":"voices","voices":[{id,name,lang,quality}]} {"ev":"said","n"}
import AVFoundation
import Foundation

func emit(_ object: [String: Any]) {
  guard let data = try? JSONSerialization.data(withJSONObject: object), var line = String(data: data, encoding: .utf8) else { return }
  line += "\n"
  FileHandle.standardOutput.write(line.data(using: .utf8)!)
}

@MainActor
final class Reader: NSObject, @preconcurrency AVSpeechSynthesizerDelegate {
  private let synth = AVSpeechSynthesizer()
  private var said: [ObjectIdentifier: Int] = [:]

  override init() {
    super.init()
    synth.delegate = self
  }

  func voices() -> [[String: Any]] {
    AVSpeechSynthesisVoice.speechVoices().map {
      ["id": $0.identifier, "name": $0.name, "lang": $0.language, "quality": $0.quality.rawValue]
    }
  }

  func say(n: Int, text: String, voice: String?, lang: String, speed: Double) {
    let u = AVSpeechUtterance(string: text)
    u.rate = min(AVSpeechUtteranceMaximumSpeechRate, AVSpeechUtteranceDefaultSpeechRate * Float(speed))
    u.voice = voice.flatMap { AVSpeechSynthesisVoice(identifier: $0) } ?? AVSpeechSynthesisVoice(language: lang)
    said[ObjectIdentifier(u)] = n
    synth.speak(u)
  }

  func pause() { synth.pauseSpeaking(at: .immediate) }
  func resume() { synth.continueSpeaking() }
  func hush() { synth.stopSpeaking(at: .immediate) }

  func speechSynthesizer(_ s: AVSpeechSynthesizer, didFinish u: AVSpeechUtterance) {
    if let n = said.removeValue(forKey: ObjectIdentifier(u)) { emit(["ev": "said", "n": n]) }
  }

  func speechSynthesizer(_ s: AVSpeechSynthesizer, didCancel u: AVSpeechUtterance) {
    said.removeValue(forKey: ObjectIdentifier(u))
  }
}

@MainActor
func wire() -> (([String: Any]) -> Void) {
  let reader = Reader()
  let dictation = Dictation { e in
    switch e {
    case .started: emit(["ev": "started"])
    case .partial(let t): emit(["ev": "partial", "text": t])
    case .final(let t): emit(["ev": "final", "text": t])
    case .level(let db): emit(["ev": "level", "db": Double(db)])
    case .ended(let r): emit(["ev": "ended", "reason": r])
    case .denied(let w): emit(["ev": "denied", "what": w])
    case .failed(let m): emit(["ev": "failed", "message": m])
    }
  }
  let recorder = Recorder(send: emit)
  // The hold under way is a dictation's or a recording's: stop and cancel go to that one, so a cancel is answered once.
  var recording = false
  return { cmd in
    switch cmd["op"] as? String {
    case "listen":
      recording = false
      Task { await dictation.start(language: cmd["lang"] as? String ?? Locale.preferredLanguages.first ?? "en-US") }
    case "record":
      recording = true
      recorder.start()
    case "stop":
      if recording { recorder.stop() } else { Task { await dictation.stop() } }
    case "cancel":
      if recording { recorder.cancel() } else { Task { await dictation.cancel() } }
    case "voices": emit(["ev": "voices", "voices": reader.voices()])
    case "say":
      reader.say(
        n: cmd["n"] as? Int ?? 0, text: cmd["text"] as? String ?? "", voice: cmd["voice"] as? String,
        lang: cmd["lang"] as? String ?? "en-US", speed: cmd["speed"] as? Double ?? 1)
    case "pause": reader.pause()
    case "resume": reader.resume()
    case "hush": reader.hush()
    default: emit(["ev": "failed", "message": "unknown op"])
    }
  }
}

let handle = MainActor.assumeIsolated { wire() }
Thread.detachNewThread {
  while let line = readLine() {
    guard let data = line.data(using: .utf8), let cmd = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else { continue }
    DispatchQueue.main.async { MainActor.assumeIsolated { handle(cmd) } }
  }
  exit(0)
}
dispatchMain()
