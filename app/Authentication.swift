import AuthenticationServices
#if os(iOS)
import UIKit
#else
import AppKit
#endif

@_cdecl("iridium_start_oauth")
func startOAuth(_ bytes: UnsafePointer<UInt8>, _ count: Int) {
    let string = String(decoding: UnsafeBufferPointer(start: bytes, count: count), as: UTF8.self)
    DispatchQueue.main.async {
        #if os(iOS)
        let window = RootController.active?.view.window
        #else
        let window = NSApp.keyWindow ?? NSApp.mainWindow
        #endif
        guard let window, let url = URL(string: string), url.scheme == "https", url.host == "accounts.google.com" else {
            iridium_finish_oauth(nil, 0)
            return
        }
        GoogleSignIn(window).start(url)
    }
}

// Use the system browser so the user can select an existing Google account.
// The app receives only the callback for this authentication session.
@MainActor
private final class GoogleSignIn: NSObject, ASWebAuthenticationPresentationContextProviding {
    private let window: ASPresentationAnchor
    private var active = true

    init(_ window: ASPresentationAnchor) {
        self.window = window
    }

    func presentationAnchor(for session: ASWebAuthenticationSession) -> ASPresentationAnchor {
        window
    }

    func start(_ url: URL) {
        let session = ASWebAuthenticationSession(url: url, callbackURLScheme: "email.iridium.mail") { [self] callback, error in
            let address = error == nil ? callback?.absoluteString : nil
            DispatchQueue.main.async { self.finish(address) }
        }
        session.presentationContextProvider = self
        if !session.start() { finish(nil) }
    }

    private func finish(_ address: String?) {
        guard active else { return }
        active = false
        guard let address else {
            iridium_finish_oauth(nil, 0)
            return
        }
        Data(address.utf8).withUnsafeBytes {
            iridium_finish_oauth($0.bindMemory(to: UInt8.self).baseAddress, $0.count)
        }
    }
}
