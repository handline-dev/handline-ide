// Push-to-talk speech to text on the device, shared by the iPhone app (HandlineVoiceModule) and the Mac app's voice helper
// (tools/voice). SpeechTranscriber where the system has it: on the device, no speech permission, no time cap. SFSpeechRecognizer
// before that: it needs the speech permission, runs on the device when the language allows, and ends a session near a minute,
// which is told as "limit" with the words kept.
import AVFoundation
import Speech

enum DictationEvent {
  case started
  /// The words not settled yet; the next partial replaces them.
  case partial(String)
  /// Settled words, appended to what came before.
  case final(String)
  /// The microphone's loudness in dB.
  case level(Float)
  /// "stopped", "cancelled" or "limit".
  case ended(String)
  /// "microphone" or "speech": the person refused it, and only Settings gives it back.
  case denied(String)
  case failed(String)
}

@MainActor
final class Dictation {
  private let send: (DictationEvent) -> Void
  /// The hold under way. Every callback names the session it belongs to and is dropped once that is no longer this one, so a late
  /// answer of an ended or cancelled hold never reaches or tears down the next.
  private var current: Session?
  private var lastLevel = Date.distantPast

  @MainActor
  final class Session {
    var engine: AVAudioEngine?
    var finish: (() async -> Void)?
    var abort: (() async -> Void)?
    var stopping = false
    var recognizer: SFSpeechRecognizer?
  }

  init(send: @escaping (DictationEvent) -> Void) { self.send = send }

  func start(language: String) async {
    if let old = current {
      current = nil
      await old.abort?()
      close(old)
    }
    let session = Session()
    current = session
    let allowed = await Self.microphoneAllowed()
    guard current === session else { return }
    guard allowed else { return end(session, .denied("microphone")) }
    let locale = Locale(identifier: language)
    do {
      if #available(macOS 26.0, iOS 26.0, *), let module = await Self.analyzerModule(locale) {
        guard current === session else { return }
        try await startAnalyzer(module, session)
      } else {
        let speech = await Self.speechAllowed()
        guard current === session else { return }
        guard speech else { return end(session, .denied("speech")) }
        try startRecognizer(locale: locale, session)
      }
      guard current === session else {
        await session.abort?()
        return close(session)
      }
      send(.started)
    } catch {
      await session.abort?()
      end(session, .failed(error.localizedDescription))
    }
  }

  /// Ends the hold and keeps its words: the last finals come, then ended("stopped").
  func stop() async {
    guard let session = current, session.engine != nil, !session.stopping else { return }
    session.stopping = true
    await session.finish?()
  }

  /// Ends the hold and drops its words. It always answers ended("cancelled"), so the caller can count its cancels.
  func cancel() async {
    if let session = current {
      current = nil
      session.stopping = true
      await session.abort?()
      close(session)
      deactivate()
    }
    send(.ended("cancelled"))
  }

  private func tell(_ session: Session, _ e: DictationEvent) {
    if current === session { send(e) }
  }

  /// The session's last word: told only while it is the current one.
  private func end(_ session: Session, _ e: DictationEvent) {
    close(session)
    guard current === session else { return }
    current = nil
    deactivate()
    send(e)
  }

  /// A speech module that can run here, its model installed, and the way to read its results: SpeechTranscriber where the device
  /// runs it, else DictationTranscriber, both on the device with no speech permission. Nil sends the caller to SFSpeechRecognizer
  /// (the simulator has neither model).
  @available(macOS 26.0, iOS 26.0, *)
  private static func analyzerModule(_ locale: Locale) async -> AnalyzerModule? {
    if SpeechTranscriber.isAvailable, let found = await SpeechTranscriber.supportedLocale(equivalentTo: locale) {
      let t = SpeechTranscriber(locale: found, transcriptionOptions: [], reportingOptions: [.volatileResults], attributeOptions: [])
      let m = await ready(t) { heard in
        for try await r in t.results { heard(String(r.text.characters), r.isFinal) }
      }
      if let m { return m }
    }
    if let found = await DictationTranscriber.supportedLocale(equivalentTo: locale) {
      let t = DictationTranscriber(
        locale: found, contentHints: [], transcriptionOptions: [.punctuation], reportingOptions: [.volatileResults],
        attributeOptions: [])
      return await ready(t) { heard in
        for try await r in t.results { heard(String(r.text.characters), r.isFinal) }
      }
    }
    return nil
  }

  /// The module once its model is installed and it names an audio format; nil when either fails.
  @available(macOS 26.0, iOS 26.0, *)
  private static func ready(
    _ module: any SpeechModule, read: @escaping @MainActor (@escaping @MainActor (String, Bool) -> Void) async throws -> Void
  ) async -> AnalyzerModule? {
    do {
      if let install = try await AssetInventory.assetInstallationRequest(supporting: [module]) {
        try await install.downloadAndInstall()
      }
    } catch {
      return nil
    }
    guard let format = await SpeechAnalyzer.bestAvailableAudioFormat(compatibleWith: [module]) else { return nil }
    return AnalyzerModule(module: module, format: format, read: read)
  }

  @available(macOS 26.0, iOS 26.0, *)
  private func startAnalyzer(_ m: AnalyzerModule, _ session: Session) async throws {
    let analyzer = SpeechAnalyzer(modules: [m.module])
    let (input, feed) = AsyncStream<AnalyzerInput>.makeStream()
    let results = Task { @MainActor [weak self] in
      do {
        try await m.read { text, final in self?.tell(session, final ? .final(text) : .partial(text)) }
      } catch {
        if !session.stopping { self?.end(session, .failed(error.localizedDescription)) }
      }
    }
    try openMicrophone(session, format: m.format) { buffer in feed.yield(AnalyzerInput(buffer: buffer)) }
    try await analyzer.start(inputSequence: input)
    session.finish = { [weak self] in
      session.engine.map(Self.closeMicrophone)
      feed.finish()
      try? await analyzer.finalizeAndFinishThroughEndOfInput()
      await results.value
      self?.end(session, .ended("stopped"))
    }
    session.abort = {
      session.engine.map(Self.closeMicrophone)
      feed.finish()
      await analyzer.cancelAndFinishNow()
      results.cancel()
    }
  }

  private func startRecognizer(locale: Locale, _ session: Session) throws {
    guard let recognizer = Self.recognizer(for: locale), recognizer.isAvailable else {
      throw DictationError("speech recognition is not available for \(locale.identifier)")
    }
    session.recognizer = recognizer
    let request = SFSpeechAudioBufferRecognitionRequest()
    request.shouldReportPartialResults = true
    request.requiresOnDeviceRecognition = recognizer.supportsOnDeviceRecognition
    if #available(macOS 13.0, iOS 16.0, *) { request.addsPunctuation = true }
    let task = recognizer.recognitionTask(with: request) { [weak self] result, error in
      let text = result?.bestTranscription.formattedString
      let done = result?.isFinal == true || error != nil
      let message = error?.localizedDescription
      Task { @MainActor in
        guard let self, self.current === session else { return }
        guard done else {
          if let text { self.tell(session, .partial(text)) }
          return
        }
        if let text, !text.isEmpty { self.tell(session, .final(text)) }
        if let message, text == nil, !session.stopping {
          self.end(session, .failed(message))
        } else {
          self.end(session, .ended(session.stopping ? "stopped" : "limit"))
        }
      }
    }
    try openMicrophone(session, format: nil) { buffer in request.append(buffer) }
    session.finish = {
      session.engine.map(Self.closeMicrophone)
      request.endAudio()
    }
    session.abort = { task.cancel() }
  }

  /// The recognizer of the locale, or of another region of its language when the system has none for it (en-KR reads as en-US).
  private static func recognizer(for locale: Locale) -> SFSpeechRecognizer? {
    let supported = SFSpeechRecognizer.supportedLocales()
    let id = locale.identifier.replacingOccurrences(of: "_", with: "-")
    if supported.contains(where: { $0.identifier.replacingOccurrences(of: "_", with: "-") == id }) {
      return SFSpeechRecognizer(locale: locale)
    }
    let language = id.split(separator: "-").first.map(String.init) ?? id
    let same = supported.map { $0.identifier.replacingOccurrences(of: "_", with: "-") }.filter { $0.hasPrefix(language + "-") }.sorted()
    let home = ["en": "en-US", "ko": "ko-KR", "ja": "ja-JP", "zh": "zh-CN"][language]
    guard let pick = same.first(where: { $0 == home }) ?? same.first else { return nil }
    return SFSpeechRecognizer(locale: Locale(identifier: pick))
  }

  /// Taps the microphone and hands each buffer on, converted to `format` when one is named.
  private func openMicrophone(
    _ session: Session, format: AVAudioFormat?, _ take: @escaping @Sendable (AVAudioPCMBuffer) -> Void
  ) throws {
    #if os(iOS)
      let audio = AVAudioSession.sharedInstance()
      try audio.setCategory(.record, mode: .measurement, options: .duckOthers)
      try audio.setActive(true, options: .notifyOthersOnDeactivation)
    #endif
    let engine = AVAudioEngine()
    let node = engine.inputNode
    let source = node.outputFormat(forBus: 0)
    guard source.sampleRate > 0, source.channelCount > 0 else { throw DictationError("no microphone") }
    let converter = format.flatMap { $0 == source ? nil : AVAudioConverter(from: source, to: $0) }
    node.installTap(onBus: 0, bufferSize: 1024, format: source) { [weak self] buffer, _ in
      let db = Self.loudness(buffer)
      Task { @MainActor in self?.level(db, session) }
      if let converter, let format, let out = Self.convert(buffer, with: converter, to: format) {
        take(out)
      } else if converter == nil {
        take(buffer)
      }
    }
    session.engine = engine
    engine.prepare()
    try engine.start()
  }

  private func level(_ db: Float, _ session: Session) {
    guard current === session, Date().timeIntervalSince(lastLevel) >= 0.05 else { return }
    lastLevel = Date()
    send(.level(db))
  }

  private static func closeMicrophone(_ engine: AVAudioEngine) {
    guard engine.isRunning else { return }
    engine.inputNode.removeTap(onBus: 0)
    engine.stop()
  }

  private func close(_ session: Session) {
    session.engine.map(Self.closeMicrophone)
    session.engine = nil
    session.finish = nil
    session.abort = nil
    session.recognizer = nil
  }

  /// Gives the audio back once no hold is under way, ready for reading aloud.
  private func deactivate() {
    #if os(iOS)
      guard current == nil else { return }
      let audio = AVAudioSession.sharedInstance()
      try? audio.setActive(false, options: .notifyOthersOnDeactivation)
      try? audio.setCategory(.playback, mode: .spokenAudio)
    #endif
  }

  nonisolated static func loudness(_ buffer: AVAudioPCMBuffer) -> Float {
    guard let data = buffer.floatChannelData?[0], buffer.frameLength > 0 else { return -160 }
    var sum: Float = 0
    for i in 0..<Int(buffer.frameLength) { sum += data[i] * data[i] }
    let rms = (sum / Float(buffer.frameLength)).squareRoot()
    return rms > 0 ? 20 * log10(rms) : -160
  }

  nonisolated static func convert(
    _ buffer: AVAudioPCMBuffer, with converter: AVAudioConverter, to format: AVAudioFormat
  ) -> AVAudioPCMBuffer? {
    let ratio = format.sampleRate / buffer.format.sampleRate
    let capacity = AVAudioFrameCount((Double(buffer.frameLength) * ratio).rounded(.up)) + 1
    guard let out = AVAudioPCMBuffer(pcmFormat: format, frameCapacity: capacity) else { return nil }
    var given = false
    var error: NSError?
    converter.convert(to: out, error: &error) { _, status in
      if given {
        status.pointee = .noDataNow
        return nil
      }
      given = true
      status.pointee = .haveData
      return buffer
    }
    return error == nil ? out : nil
  }

  static func microphoneAllowed() async -> Bool {
    #if os(iOS)
      if #available(iOS 17.0, *) {
        switch AVAudioApplication.shared.recordPermission {
        case .granted: return true
        case .denied: return false
        default: return await AVAudioApplication.requestRecordPermission()
        }
      }
      return await withCheckedContinuation { c in AVAudioSession.sharedInstance().requestRecordPermission { c.resume(returning: $0) } }
    #else
      switch AVCaptureDevice.authorizationStatus(for: .audio) {
      case .authorized: return true
      case .notDetermined: return await AVCaptureDevice.requestAccess(for: .audio)
      default: return false
      }
    #endif
  }

  static func speechAllowed() async -> Bool {
    switch SFSpeechRecognizer.authorizationStatus() {
    case .authorized: return true
    case .notDetermined:
      return await withCheckedContinuation { c in SFSpeechRecognizer.requestAuthorization { c.resume(returning: $0 == .authorized) } }
    default: return false
    }
  }
}

@available(macOS 26.0, iOS 26.0, *)
struct AnalyzerModule {
  let module: any SpeechModule
  let format: AVAudioFormat
  /// Calls `heard` with each result, in order, on the main actor, and returns when the results end.
  let read: @MainActor (@escaping @MainActor (String, Bool) -> Void) async throws -> Void
}

struct DictationError: LocalizedError {
  let errorDescription: String?
  init(_ message: String) { errorDescription = message }
}
