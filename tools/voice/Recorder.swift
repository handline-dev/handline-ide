// The microphone for a model that hears after release (the Mac app's Best engine runs in the app, not here): no recognizer, the audio
// as 16 kHz mono 16-bit samples sent while the hold goes on, then ended("stopped") once the last of them is sent.
import AVFoundation

@MainActor
final class Recorder {
  private let send: ([String: Any]) -> Void
  private var engine: AVAudioEngine?
  private var lastLevel = Date.distantPast
  /// Each hold's own number: a buffer or a permission answer of an ended hold is dropped.
  private var hold = 0

  init(send: @escaping ([String: Any]) -> Void) { self.send = send }

  /// The hold is counted at once, so a cancel that comes while the permission is asked ends it before the microphone opens.
  func start() {
    close()
    hold += 1
    let mine = hold
    Task {
      let allowed = await Dictation.microphoneAllowed()
      guard hold == mine else { return }
      guard allowed else { return send(["ev": "denied", "what": "microphone"]) }
      do {
        try open(mine)
        send(["ev": "started"])
      } catch {
        close()
        send(["ev": "failed", "message": error.localizedDescription])
      }
    }
  }

  /// The audio already queued goes first: the main queue keeps the order the buffers came in, and a buffer the audio thread was still
  /// handing on when the microphone closed is given a moment to be queued.
  func stop() {
    guard engine != nil else { return }
    close()
    let mine = hold
    DispatchQueue.main.asyncAfter(deadline: .now() + 0.1) { [weak self] in
      guard let self, self.hold == mine else { return }
      self.send(["ev": "ended", "reason": "stopped"])
    }
  }

  func cancel() {
    close()
    hold += 1
    send(["ev": "ended", "reason": "cancelled"])
  }

  private func open(_ mine: Int) throws {
    let engine = AVAudioEngine()
    let node = engine.inputNode
    let source = node.outputFormat(forBus: 0)
    guard source.sampleRate > 0, source.channelCount > 0,
      let format = AVAudioFormat(commonFormat: .pcmFormatInt16, sampleRate: 16000, channels: 1, interleaved: true),
      let converter = AVAudioConverter(from: source, to: format)
    else { throw RecorderError("no microphone") }
    node.installTap(onBus: 0, bufferSize: 1024, format: source) { [weak self] buffer, _ in
      let db = Dictation.loudness(buffer)
      let out = Dictation.convert(buffer, with: converter, to: format)
      let pcm = out.flatMap { b in b.int16ChannelData.map { Data(bytes: $0[0], count: Int(b.frameLength) * 2) } }
      DispatchQueue.main.async {
        MainActor.assumeIsolated {
          guard let self, self.hold == mine else { return }
          if let pcm, !pcm.isEmpty { self.send(["ev": "audio", "pcm": pcm.base64EncodedString()]) }
          if Date().timeIntervalSince(self.lastLevel) >= 0.05 {
            self.lastLevel = Date()
            self.send(["ev": "level", "db": Double(db)])
          }
        }
      }
    }
    self.engine = engine
    engine.prepare()
    try engine.start()
  }

  private func close() {
    guard let engine else { return }
    self.engine = nil
    engine.stop()
    engine.inputNode.removeTap(onBus: 0)
  }
}

struct RecorderError: LocalizedError {
  let errorDescription: String?
  init(_ message: String) { errorDescription = message }
}
