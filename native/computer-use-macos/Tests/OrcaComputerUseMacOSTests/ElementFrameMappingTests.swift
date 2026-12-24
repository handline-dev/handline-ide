import CoreGraphics
@testable import OrcaComputerUseMacOSCore
import XCTest

final class ElementFrameMappingTests: XCTestCase {
    func testPointsStayPointsWithoutAPicture() {
        let frame = ElementFrameMapping.pictureFrame(local: CGRect(x: 10, y: 20, width: 100, height: 30), scale: CGSize(width: 1, height: 1))
        XCTAssertEqual(frame, PictureFrame(x: 10, y: 20, width: 100, height: 30))
    }

    func testRetinaPictureDoublesTheFrame() {
        let frame = ElementFrameMapping.pictureFrame(local: CGRect(x: 10.5, y: 20, width: 100, height: 30), scale: CGSize(width: 2, height: 2))
        XCTAssertEqual(frame, PictureFrame(x: 21, y: 40, width: 200, height: 60))
    }

    func testFrameLeftOfOrAboveTheWindowKeepsItsNegativeOrigin() {
        let frame = ElementFrameMapping.pictureFrame(local: CGRect(x: -5, y: -10, width: 20, height: 20), scale: CGSize(width: 2, height: 2))
        XCTAssertEqual(frame, PictureFrame(x: -10, y: -20, width: 40, height: 40))
    }

    func testPictureScaledByDifferentFactorsPerAxis() {
        let frame = ElementFrameMapping.pictureFrame(local: CGRect(x: 100, y: 100, width: 50, height: 50), scale: CGSize(width: 0.5, height: 1.5))
        XCTAssertEqual(frame, PictureFrame(x: 50, y: 150, width: 25, height: 75))
    }

    func testEmptyOrNonFiniteFramesGiveNothing() {
        let one = CGSize(width: 1, height: 1)
        XCTAssertNil(ElementFrameMapping.pictureFrame(local: CGRect(x: 0, y: 0, width: 0, height: 10), scale: one))
        XCTAssertNil(ElementFrameMapping.pictureFrame(local: CGRect(x: CGFloat.infinity, y: 0, width: 5, height: 5), scale: one))
        XCTAssertNil(ElementFrameMapping.pictureFrame(local: CGRect(x: 0, y: 0, width: 5, height: 5), scale: CGSize(width: 0, height: 1)))
        XCTAssertNil(ElementFrameMapping.pictureFrame(local: CGRect(x: 1e12, y: 0, width: 5, height: 5), scale: one))
    }
}
