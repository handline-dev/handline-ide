import CoreGraphics

/// An element's box in the pixels of the window picture the helper returns, origin at the window's top-left corner.
public struct PictureFrame: Equatable, Sendable {
    public let x: Int
    public let y: Int
    public let width: Int
    public let height: Int

    public var json: [String: Int] {
        ["x": x, "y": y, "width": width, "height": height]
    }
}

public enum ElementFrameMapping {
    /// A window-local frame in points (the accessibility frame minus the window origin) as picture pixels: scaled by the picture's pixels per point,
    /// which is 1 when no picture was taken. Nil for a frame with no area or a non-finite number.
    public static func pictureFrame(local: CGRect, scale: CGSize) -> PictureFrame? {
        let values = [local.minX, local.minY, local.width, local.height, scale.width, scale.height]
        guard values.allSatisfy(\.isFinite), local.width > 0, local.height > 0, scale.width > 0, scale.height > 0 else { return nil }
        let left = (local.minX * scale.width).rounded()
        let top = (local.minY * scale.height).rounded()
        let right = (local.maxX * scale.width).rounded()
        let bottom = (local.maxY * scale.height).rounded()
        guard abs(left) < 1e9, abs(top) < 1e9, abs(right) < 1e9, abs(bottom) < 1e9 else { return nil }
        return PictureFrame(x: Int(left), y: Int(top), width: max(1, Int(right - left)), height: max(1, Int(bottom - top)))
    }
}
