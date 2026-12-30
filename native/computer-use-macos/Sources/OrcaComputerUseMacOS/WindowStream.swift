import CoreImage
import Darwin
import Foundation
import ScreenCaptureKit

/// One window's picture as it changes, written to a connection of its own: a JSON line with a JPEG at one pixel per point, up to thirty
/// a second, and nothing while the window is still. It needs the same Screen Recording grant as a single capture.
final class WindowStream: NSObject, SCStreamOutput, SCStreamDelegate, @unchecked Sendable {
    private static let framesPerSecond: CMTimeScale = 30
    private static let jpegQuality = 0.7

    private let fd: Int32
    private let queue = DispatchQueue(label: "window-stream")
    private let images = CIContext()
    private var stream: SCStream?
    /// The last picture written, read on queue only: a still window is delivered again about once a second.
    private var sent = Data()
    /// The window's size in points the stream is configured for; a resized window reconfigures it.
    private var size = CGSize.zero
    /// Guards answered, closed and stream. A start that outlives its wait sees closed and writes nothing to the descriptor.
    private let lock = NSLock()
    private var answered = false
    private var closed = false

    init(fd: Int32) {
        self.fd = fd
    }

    /// Starts streaming window `windowId`, after `accept` has written the answer to the request.
    func start(windowId: CGWindowID, accept: () -> Void) async throws {
        let content = try await SCShareableContent.excludingDesktopWindows(true, onScreenWindowsOnly: false)
        guard let window = content.windows.first(where: { $0.windowID == windowId }) else {
            throw WindowStreamError.noWindow
        }
        try await start(window: window, accept: accept)
    }

    func start(window: SCWindow, accept: () -> Void) async throws {
        size = window.frame.size
        var on: Int32 = 1
        setsockopt(fd, SOL_SOCKET, SO_NOSIGPIPE, &on, socklen_t(MemoryLayout<Int32>.size))
        let stream = SCStream(
            filter: SCContentFilter(desktopIndependentWindow: window),
            configuration: Self.configuration(size),
            delegate: self
        )
        try stream.addStreamOutput(self, type: .screen, sampleHandlerQueue: queue)
        let wanted = lock.withLock {
            if closed { return false }
            self.stream = stream
            answered = true
            accept()
            return true
        }
        guard wanted else { return }
        try await stream.startCapture()
        if lock.withLock({ closed }) { // stopped while it started
            try? await stream.stopCapture()
        }
    }

    private static func configuration(_ size: CGSize) -> SCStreamConfiguration {
        let configuration = SCStreamConfiguration()
        configuration.width = max(1, Int(size.width.rounded()))
        configuration.height = max(1, Int(size.height.rounded()))
        configuration.minimumFrameInterval = CMTime(value: 1, timescale: framesPerSecond)
        configuration.queueDepth = 3
        configuration.showsCursor = false
        if #available(macOS 14, *) {
            configuration.ignoreShadowsSingleWindow = true
            configuration.ignoreGlobalClipSingleWindow = true
        }
        return configuration
    }

    /// Ends the stream; no picture is written to the connection once this returns. An answered connection is shut down; the result says
    /// whether it was, and one that was not still takes a refusal.
    @discardableResult
    func stop() -> Bool {
        let (wasAnswered, stream) = lock.withLock {
            closed = true
            if answered { shutdown(fd, SHUT_RDWR) } // frees a write that waits on a reader
            defer { self.stream = nil }
            return (answered, self.stream)
        }
        queue.sync {} // a picture being written is done
        if let stream {
            try? stream.removeStreamOutput(self, type: .screen)
            stream.stopCapture { _ in }
        }
        return wasAnswered
    }

    func stream(_ stream: SCStream, didStopWithError error: Error) {
        lock.withLock {
            if !closed { shutdown(fd, SHUT_RDWR) } // the reader sees the end and asks again
        }
    }

    func stream(_ stream: SCStream, didOutputSampleBuffer buffer: CMSampleBuffer, of type: SCStreamOutputType) {
        guard !lock.withLock({ closed }),
              let attachments = (CMSampleBufferGetSampleAttachmentsArray(buffer, createIfNecessary: false) as? [[SCStreamFrameInfo: Any]])?.first,
              let status = attachments[.status] as? Int, SCFrameStatus(rawValue: status) == .complete,
              let pixels = CMSampleBufferGetImageBuffer(buffer),
              let space = CGColorSpace(name: CGColorSpace.sRGB),
              let jpeg = images.jpegRepresentation(
                  of: CIImage(cvPixelBuffer: pixels),
                  colorSpace: space,
                  options: [kCGImageDestinationLossyCompressionQuality as CIImageRepresentationOption: Self.jpegQuality]
              )
        else {
            return
        }
        follow(stream, attachments)
        if jpeg == sent { return }
        sent = jpeg
        write(jpeg, width: CVPixelBufferGetWidth(pixels), height: CVPixelBufferGetHeight(pixels))
    }

    private func write(_ jpeg: Data, width: Int, height: Int) {
        var line = Data("{\"width\":\(width),\"height\":\(height),\"data\":\"".utf8)
        line.append(jpeg.base64EncodedData())
        line.append(Data("\"}\n".utf8))
        line.withUnsafeBytes { bytes in
            var offset = 0
            while offset < bytes.count, let base = bytes.baseAddress {
                let written = Darwin.write(fd, base + offset, bytes.count - offset)
                if written < 0 && errno == EINTR { continue }
                if written <= 0 { return }
                offset += written
            }
        }
    }

    /// Reconfigures the stream when the window's size changed, which otherwise shows it shrunk or with a margin.
    private func follow(_ stream: SCStream, _ attachments: [SCStreamFrameInfo: Any]) {
        guard let rect = attachments[.contentRect],
              let content = CGRect(dictionaryRepresentation: rect as! CFDictionary),
              let scale = attachments[.contentScale] as? CGFloat, scale > 0,
              let factor = attachments[.scaleFactor] as? CGFloat, factor > 0
        else {
            return
        }
        let window = CGSize(width: content.width / scale, height: content.height / scale)
        if abs(window.width - size.width) > 2 || abs(window.height - size.height) > 2 {
            size = window
            stream.updateConfiguration(Self.configuration(window)) { _ in }
        }
    }
}

enum WindowStreamError: Error {
    case noWindow
}
