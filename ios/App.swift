import UIKit
import SwiftUI

// Match the Rune workspace across system appearance changes and manual overrides.
extension UIColor {
    private static let iridiumDark = UIColor(white: 16.0 / 255, alpha: 1)
    static let iridiumLight = UIColor(white: 245.0 / 255, alpha: 1)
    static let iridiumBackground = UIColor { traits in
        traits.userInterfaceStyle == .dark ? .iridiumDark : .iridiumLight
    }
    static let iridiumInk = UIColor { traits in
        traits.userInterfaceStyle == .dark ? .iridiumLight : .iridiumDark
    }
}

extension Color {
    static let iridiumBackground = Color(uiColor: .iridiumBackground)
    static let iridiumInk = Color(uiColor: .iridiumInk)
}

@MainActor
@_cdecl("iridium_main")
func iridiumMain() {
    UIApplicationMain(CommandLine.argc, CommandLine.unsafeArgv, nil,
                      NSStringFromClass(IridiumDelegate.self))
}

// Rust invokes this on the main thread while it builds a frame. Copy the bytes
// before returning and let UIKit change its hierarchy after the frame finishes.
@MainActor
@_cdecl("iridium_update")
func iridiumUpdate(_ bytes: UnsafePointer<UInt8>, _ count: Int) {
    let data = Data(bytes: bytes, count: count)
    do {
        RootController.active?.receive(try JSONDecoder().decode(Snapshot.self, from: data))
    } catch {
        assertionFailure("Iridium could not read the native view update. \(error)")
    }
}

@objc(IridiumDelegate)
final class IridiumDelegate: UIResponder, UIApplicationDelegate {}

@objc(IridiumSceneDelegate)
final class IridiumSceneDelegate: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?
    private var root: RootController? { window?.rootViewController as? RootController }

    func scene(_ scene: UIScene, willConnectTo session: UISceneSession,
               options connectionOptions: UIScene.ConnectionOptions) {
        guard let scene = scene as? UIWindowScene else { return }
        let window = UIWindow(windowScene: scene)
        window.rootViewController = RootController()
        self.window = window
        window.makeKeyAndVisible()
    }

    func sceneDidEnterBackground(_ scene: UIScene) { root?.pause() }
    func sceneWillEnterForeground(_ scene: UIScene) { root?.resume() }
}

// The Rust session lives on a single render surface. Park it behind the tab
// bar controller whenever a native screen occupies the entire window.
final class RootController: UIViewController, UINavigationControllerDelegate, UIAdaptivePresentationControllerDelegate {
    static weak var active: RootController?
    private let model = MailModel()
    private lazy var surface = Unmanaged<UIView>.fromOpaque(iridium_create_view()).takeRetainedValue()
    private lazy var tabs = UIHostingController(rootView: NativeTabs(model: model))
    private lazy var navigation = UINavigationController(rootViewController: tabs)
    private var reader: MessageController?
    private var editor: UINavigationController?
    private var panel: MessageController?
    private var accessSheet: UINavigationController?
    private var needsAccess = false
    private weak var rendering: MessageController?
    private var latest: Snapshot?
    private var transitioning = false
    private var pointer: UnsafeMutableRawPointer {
        Unmanaged.passUnretained(surface).toOpaque()
    }

    override func viewDidLoad() {
        super.viewDidLoad()
        Self.active = self
        view.backgroundColor = .iridiumBackground
        tabs.view.backgroundColor = .iridiumBackground
        model.dispatch = { [weak self] data in
            guard let self else { return }
            data.withUnsafeBytes { raw in
                guard let bytes = raw.bindMemory(to: UInt8.self).baseAddress else { return }
                iridium_dispatch(bytes, raw.count)
            }
            rune_ios_view_wake(self.pointer)
        }
        parkSurface()
        tabs.navigationItem.backButtonDisplayMode = .minimal
        navigation.delegate = self
        navigation.setNavigationBarHidden(true, animated: false)
        addChild(navigation)
        navigation.view.frame = view.bounds
        navigation.view.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        view.addSubview(navigation.view)
        navigation.didMove(toParent: self)
    }

    override var childForStatusBarStyle: UIViewController? { navigation }

    override func viewDidAppear(_ animated: Bool) {
        super.viewDidAppear(animated)
        reconcile()
    }

    private func parkSurface() {
        rendering = nil
        surface.accessibilityElementsHidden = true
        surface.frame = view.bounds
        surface.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        view.insertSubview(surface, at: 0)
    }

    func receive(_ snapshot: Snapshot) {
        // Read the last rendered frame before Rune draws a different screen.
        // Defer all changes to the view hierarchy until that draw has finished.
        let owner = rendering
        let leaving = owner != nil && (!snapshot.usesSurface || latest?.page != snapshot.page)
        let frame = leaving ? surface.snapshotView(afterScreenUpdates: false) : nil
        DispatchQueue.main.async { [weak self, weak owner] in
            guard let self else { return }
            if leaving, let owner, owner === self.rendering {
                if let frame { owner.freeze(frame) }
                self.parkSurface()
            }
            self.apply(snapshot)
        }
    }

    private func apply(_ snapshot: Snapshot) {
        let style: UIUserInterfaceStyle = snapshot.theme == "Dark" ? .dark
            : snapshot.theme == "Light" ? .light : .unspecified
        if view.window?.overrideUserInterfaceStyle != style {
            view.window?.overrideUserInterfaceStyle = style
        }
        latest = snapshot
        if let destination = Destination(rawValue: snapshot.page) {
            model.receive(snapshot, destination: destination)
        }
        reconcile()
    }

    private func display(_ state: Snapshot, on page: MessageController) {
        if state.usesSurface {
            rendering = page
            surface.accessibilityElementsHidden = false
        }
        page.configure(state, surface: surface)
    }

    func requestAccessLogin() {
        needsAccess = true
        reconcile()
    }

    private func showAccessLogin() {
        let controller = AccessController { [weak self] value in
            guard let self, let sheet = self.accessSheet else {
                iridium_finish_access(nil, 0)
                return
            }
            self.transitioning = true
            sheet.dismiss(animated: true) {
                self.accessSheet = nil
                if let value {
                    Data(value.utf8).withUnsafeBytes { bytes in
                        iridium_finish_access(bytes.bindMemory(to: UInt8.self).baseAddress, bytes.count)
                    }
                } else {
                    iridium_finish_access(nil, 0)
                }
                self.settled()
            }
        }
        let sheet = UINavigationController(rootViewController: controller)
        sheet.isModalInPresentation = true
        var presenter: UIViewController = self
        while let presented = presenter.presentedViewController { presenter = presented }
        needsAccess = false
        accessSheet = sheet
        presenter.present(sheet, animated: true)
    }

    // Run one push, pop or sheet transition at a time. A sync may publish a
    // newer snapshot mid-gesture, so always resume with the latest route.
    private func reconcile() {
        guard !transitioning, accessSheet == nil, view.window != nil else { return }
        if needsAccess {
            showAccessLogin()
            return
        }
        guard let state = latest else { return }
        if let panel {
            if state.hasPanel {
                panel.isModalInPresentation = state.busy && state.page != "panel"
                display(state, on: panel)
            } else {
                self.panel = nil
                close(panel)
            }
            return
        }
        if let editor, state.editorID == nil {
            self.editor = nil
            close(editor)
            return
        }
        if reader != nil && !state.hasReader {
            navigation.popToRootViewController(animated: true)
            return
        }
        if state.hasPanel {
            let sheet = MessageController(model: model)
            panel = sheet
            sheet.isModalInPresentation = state.busy && state.page != "panel"
            display(state, on: sheet)
            show(sheet, from: editor ?? self)
        } else if state.page == "compose" {
            if let editor, let page = editor.topViewController as? MessageController {
                editor.isModalInPresentation = state.attaching == true
                display(state, on: page)
            } else {
                let page = MessageController(model: model)
                let sheet = UINavigationController(rootViewController: page)
                editor = sheet
                sheet.isModalInPresentation = state.attaching == true
                display(state, on: page)
                sheet.setToolbarHidden(false, animated: false)
                show(sheet, from: self)
            }
        } else if state.page == "reader" {
            if let reader {
                display(state, on: reader)
            } else {
                let page = MessageController(model: model)
                reader = page
                tabs.view.endEditing(true)
                display(state, on: page)
                navigation.pushViewController(page, animated: true)
            }
        }
    }

    private func show(_ sheet: UIViewController, from host: UIViewController) {
        transitioning = true
        sheet.modalPresentationStyle = .pageSheet
        sheet.sheetPresentationController?.prefersGrabberVisible = true
        sheet.presentationController?.delegate = self
        host.present(sheet, animated: true) { [weak self] in self?.settled() }
    }

    private func close(_ sheet: UIViewController) {
        transitioning = true
        sheet.dismiss(animated: true) { [weak self] in self?.settled() }
    }

    private func settled() {
        transitioning = false
        reconcile()
    }

    private func finishedDismissal(_ page: MessageController) {
        if rendering === page { parkSurface() }
        transitioning = false
        if latest?.route == page.route {
            latest = nil
            model.send("dismiss", id: page.route)
        } else {
            reconcile()
        }
    }

    func navigationController(_ nav: UINavigationController, willShow vc: UIViewController, animated: Bool) {
        transitioning = true
        nav.setNavigationBarHidden(vc === tabs, animated: animated)
    }

    func navigationController(_ nav: UINavigationController, didShow vc: UIViewController, animated: Bool) {
        // UIKit calls didShow with the reader again when the swipe cancels.
        if vc === tabs, let reader {
            self.reader = nil
            finishedDismissal(reader)
        } else {
            settled()
        }
    }

    func presentationControllerWillDismiss(_ presentationController: UIPresentationController) {
        guard let transition = presentationController.presentedViewController.transitionCoordinator else { return }
        transitioning = true
        transition.animate(alongsideTransition: nil) { [weak self] context in
            if context.isCancelled { self?.settled() }
        }
    }

    func presentationControllerDidDismiss(_ presentationController: UIPresentationController) {
        let dismissed = presentationController.presentedViewController
        if dismissed === panel, let panel {
            self.panel = nil
            finishedDismissal(panel)
        } else if dismissed === editor, let page = editor?.topViewController as? MessageController {
            editor = nil
            finishedDismissal(page)
        }
    }

    func pause() { rune_ios_view_pause(pointer) }
    func resume() { rune_ios_view_resume(pointer) }
    override func didReceiveMemoryWarning() {
        super.didReceiveMemoryWarning()
        if isViewLoaded { rune_ios_view_memory_warning(pointer) }
    }
}
