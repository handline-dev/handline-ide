import UIKit

// The app the driver's tests are hosted by: it shows nothing, the tests drive other apps.
final class Delegate: UIResponder, UIApplicationDelegate {
    // An app built with the iOS 27 SDK is stopped at launch without a scene, named here or in its Info.plist.
    func application(_ application: UIApplication, configurationForConnecting session: UISceneSession,
                     options: UIScene.ConnectionOptions) -> UISceneConfiguration {
        let scene = UISceneConfiguration(name: nil, sessionRole: session.role)
        scene.delegateClass = SceneDelegate.self
        return scene
    }
}

final class SceneDelegate: UIResponder, UIWindowSceneDelegate {}

UIApplicationMain(CommandLine.argc, CommandLine.unsafeArgv, nil, NSStringFromClass(Delegate.self))
