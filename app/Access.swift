import WebKit
#if os(iOS)
import UIKit
#else
import AppKit
#endif

private let probe = URL(string: "https://api.iridium.email/healthz")!

// Rust calls this from its networking runtime. The UI and the app's WebKit
// store stay on the main actor. Sign in only after a real Access challenge.
@_cdecl("iridium_request_access")
func requestAccess() {
    DispatchQueue.main.async {
        #if os(iOS)
        guard let root = RootController.active else {
            iridium_finish_access(nil, 0)
            return
        }
        root.requestAccessLogin()
        #else
        AccessController.present()
        #endif
    }
}

#if os(iOS)
@MainActor
final class AccessController: UIViewController {
    private let browser = WKWebView(frame: .zero, configuration: WKWebViewConfiguration())
    private let activity = UIActivityIndicatorView(style: .medium)
    private var completion: ((String?) -> Void)?
    private var authenticated = false

    init(completion: @escaping (String?) -> Void) {
        self.completion = completion
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { fatalError("Use init(completion:).") }

    override func viewDidLoad() {
        super.viewDidLoad()
        title = "Cloudflare Access"
        view.backgroundColor = .systemBackground
        navigationItem.leftBarButtonItem = UIBarButtonItem(
            barButtonSystemItem: .cancel, target: self, action: #selector(cancel))
        navigationItem.rightBarButtonItem = UIBarButtonItem(
            barButtonSystemItem: .refresh, target: self, action: #selector(loadProbe))
        browser.navigationDelegate = self
        browser.translatesAutoresizingMaskIntoConstraints = false
        activity.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(browser)
        view.addSubview(activity)
        NSLayoutConstraint.activate([
            browser.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor),
            browser.bottomAnchor.constraint(equalTo: view.bottomAnchor),
            browser.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            browser.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            activity.centerXAnchor.constraint(equalTo: view.centerXAnchor),
            activity.centerYAnchor.constraint(equalTo: view.centerYAnchor)
        ])
        loadProbe()
    }

    @objc private func loadProbe() {
        activity.startAnimating()
        authenticated = false
        browser.load(URLRequest(url: probe, cachePolicy: .reloadIgnoringLocalCacheData))
    }

    @objc private func cancel() { finish(nil) }

    private func finish(_ value: String?) {
        let done = completion
        completion = nil
        browser.navigationDelegate = nil
        browser.stopLoading()
        done?(value)
    }

    private func failed(_ error: Error) {
        guard (error as NSError).code != NSURLErrorCancelled else { return }
        activity.stopAnimating()
        navigationItem.prompt = "The sign-in page did not load. Tap Refresh to retry."
    }
}
#else
@MainActor
final class AccessController: NSObject, NSWindowDelegate {
    private static var active: AccessController?
    private let browser = WKWebView(frame: .zero, configuration: WKWebViewConfiguration())
    private let window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 520, height: 640),
                                  styleMask: [.titled, .closable, .resizable], backing: .buffered, defer: false)
    private var authenticated = false

    static func present() {
        let controller = AccessController()
        active = controller
        let window = controller.window
        window.title = "Cloudflare Access"
        window.isReleasedWhenClosed = false
        window.delegate = controller
        window.contentView = controller.browser
        window.center()
        controller.browser.navigationDelegate = controller
        controller.browser.load(URLRequest(url: probe, cachePolicy: .reloadIgnoringLocalCacheData))
        window.makeKeyAndOrderFront(nil)
    }

    func windowWillClose(_ notification: Notification) { finish(nil) }

    private func failed(_ error: Error) {
        if (error as NSError).code != NSURLErrorCancelled { finish(nil) }
    }

    private func finish(_ value: String?) {
        guard Self.active === self else { return }
        Self.active = nil
        browser.navigationDelegate = nil
        browser.stopLoading()
        window.delegate = nil
        window.orderOut(nil)
        if let value {
            Data(value.utf8).withUnsafeBytes {
                iridium_finish_access($0.bindMemory(to: UInt8.self).baseAddress, $0.count)
            }
        } else {
            iridium_finish_access(nil, 0)
        }
    }
}
#endif

extension AccessController: WKNavigationDelegate {
    func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction,
                 decisionHandler: @escaping @MainActor (WKNavigationActionPolicy) -> Void) {
        guard action.request.url?.scheme == "https" else {
            decisionHandler(.cancel)
            return
        }
        if action.targetFrame?.isMainFrame == true { authenticated = false }
        decisionHandler(.allow)
    }

    func webView(_ webView: WKWebView, decidePolicyFor navigationResponse: WKNavigationResponse,
                 decisionHandler: @escaping @MainActor (WKNavigationResponsePolicy) -> Void) {
        if navigationResponse.isForMainFrame, let response = navigationResponse.response as? HTTPURLResponse {
            authenticated = response.url == probe && response.statusCode == 200
        }
        decisionHandler(.allow)
    }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        #if os(iOS)
        activity.stopAnimating()
        #endif
        guard authenticated, webView.url == probe else { return }
        // Read only the application cookie for the API from this app's web
        // session. Never use the team-domain cookie or pass it to Google.
        webView.configuration.websiteDataStore.httpCookieStore.getAllCookies { [weak self] cookies in
            guard let self, self.authenticated, self.browser.url == probe else { return }
            let cookie = cookies.first {
                $0.name == "CF_Authorization" && $0.isSecure && $0.path == "/" &&
                ["api.iridium.email", ".api.iridium.email", ".iridium.email"].contains($0.domain.lowercased()) &&
                ($0.expiresDate ?? .distantFuture) > Date()
            }
            self.finish(cookie?.value)
        }
    }

    func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!,
                 withError error: Error) {
        failed(error)
    }

    func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
        failed(error)
    }

}
