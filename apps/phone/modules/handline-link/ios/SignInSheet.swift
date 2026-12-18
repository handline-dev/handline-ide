import AuthenticationServices
import Phone
import UIKit

// A sign-in with a provider in the system's sign-in sheet. The account server sends the browser back to Go's own listener on this phone
// (PhoneSignInPage), not to a link of the app's, so the sheet is closed here once Go has the code.
final class SignInSheet: NSObject, ASWebAuthenticationPresentationContextProviding {
  private var session: ASWebAuthenticationSession?

  /// The one-time code of a sign-in on `page`; an error when the person closed the sheet or did not sign in.
  static func code(_ page: PhoneSignInPage, done: @escaping (Result<String, Error>) -> Void) {
    let sheet = SignInSheet()
    DispatchQueue.main.async { sheet.open(page) }
    DispatchQueue.global().async {
      var err: NSError?
      let code = page.code(&err)
      DispatchQueue.main.async {
        sheet.session?.cancel()
        sheet.session = nil
        done(err.map { .failure(Refused($0)) } ?? .success(code))
      }
    }
  }

  private func open(_ page: PhoneSignInPage) {
    guard let url = URL(string: page.url()) else { return page.stop() }
    // The scheme is never reached: it only names the app to iOS. Closing the sheet stops Go's wait.
    let s = ASWebAuthenticationSession(url: url, callbackURLScheme: "handline") { _, _ in page.stop() }
    s.presentationContextProvider = self
    session = s
    if !s.start() { page.stop() }
  }

  func presentationAnchor(for session: ASWebAuthenticationSession) -> ASPresentationAnchor {
    let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
    return scenes.flatMap(\.windows).first(where: \.isKeyWindow) ?? ASPresentationAnchor()
  }
}
