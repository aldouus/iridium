import SwiftUI
import UIKit

// Rune takes first responder for hardware shortcuts on each message touch.
// Release it before a menu starts or UIKit raises a keyboard over the menu.
private final class ReaderBarTouch: UIGestureRecognizer {
    weak var surface: UIView?

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent) {
        if let surface, surface.isFirstResponder { surface.resignFirstResponder() }
        // Leave the gesture to the native button, menu or back swipe.
        state = .failed
    }
}

final class MessageController: UIViewController, UIGestureRecognizerDelegate {
    private let model: MailModel
    private(set) var route = ""
    private var reader: Snapshot.Reader?
    private var controls: UIHostingController<ReaderControls>?
    private var composer: Composer?
    private var panel: UIHostingController<NativePanel>?
    private var draftID: String?
    private var still: UIView?
    private let pdfPan = UIPanGestureRecognizer()
    private var pdfBounds: CGRect?

    init(model: MailModel) {
        self.model = model
        super.init(nibName: nil, bundle: nil)
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) { fatalError() }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .iridiumBackground
        // Keep the sheet's dismissal gesture from cancelling touches in the
        // PDF. Rune still receives the touches and handles scrolling and zoom.
        pdfPan.cancelsTouchesInView = false
        pdfPan.delegate = self
        pdfPan.isEnabled = false
        view.addGestureRecognizer(pdfPan)
    }

    func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldReceive touch: UITouch) -> Bool {
        // Leave the attachment header and grabber available to dismiss the sheet.
        pdfBounds?.contains(touch.location(in: view)) == true
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        guard let overlay = controls?.view else { return }
        let safe = view.safeAreaLayoutGuide.layoutFrame
        let compact = safe.height < 400 && safe.width >= 560
        let height = compact ? ReaderControls.rowHeight : ReaderControls.height
        let bottom = min(24, max(10, view.safeAreaInsets.bottom))
        overlay.frame = CGRect(x: 0, y: view.bounds.height - bottom - height,
                               width: view.bounds.width, height: height)
    }

    private func cover(_ child: UIView) {
        child.frame = view.bounds
        child.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        view.addSubview(child)
        if let controls { view.bringSubviewToFront(controls.view) }
    }

    // A sheet may need the same Metal view as the reader underneath it.
    // Preserve the outgoing frame while UIKit animates either direction.
    func freeze(_ frame: UIView) {
        still?.removeFromSuperview()
        frame.isUserInteractionEnabled = false
        cover(frame)
        still = frame
    }

    private func action(_ title: String, _ icon: String, _ name: String, _ value: String = "",
                        destructive: Bool = false) -> UIAction {
        let id = draftID ?? ""
        let thread = reader?.id ?? ""
        return UIAction(title: title, image: UIImage(systemName: icon),
                        attributes: destructive ? .destructive : []) { [weak model] _ in
            model?.send(name, value, id: id, reader: thread)
        }
    }

    private func button(_ title: String, _ icon: String, _ name: String,
                        _ value: String = "") -> UIBarButtonItem {
        let item = UIBarButtonItem(image: UIImage(systemName: icon),
                                    primaryAction: action(title, icon, name, value))
        item.accessibilityLabel = title
        return item
    }

    private func menu(_ title: String, _ icon: String, _ actions: [UIMenuElement]) -> UIBarButtonItem {
        let item = UIBarButtonItem(image: UIImage(systemName: icon), menu: UIMenu(children: actions))
        item.accessibilityLabel = title
        return item
    }

    private func configureReader(_ reader: Snapshot.Reader?, surface: UIView) {
        guard let reader else {
            navigationItem.titleView = nil
            navigationItem.rightBarButtonItem = nil
            controls?.willMove(toParent: nil)
            controls?.view.removeFromSuperview()
            controls?.removeFromParent()
            controls = nil
            return
        }
        // Keep the system back item for interactive edge and content swipes.
        if let contact = navigationItem.titleView as? ReaderContact {
            contact.show(reader)
        } else {
            let contact = ReaderContact(model: model)
            contact.show(reader)
            navigationItem.titleView = contact
        }
        let bar = ReaderControls(reader: reader, model: model)
        if let controls {
            controls.rootView = bar
        } else {
            let controls = UIHostingController(rootView: bar)
            addChild(controls)
            controls.view.backgroundColor = .clear
            let touch = ReaderBarTouch()
            touch.surface = surface
            controls.view.addGestureRecognizer(touch)
            view.addSubview(controls.view)
            controls.didMove(toParent: self)
            self.controls = controls
            view.setNeedsLayout()
        }
        navigationItem.rightBarButtonItem = button("Auto Draft", "sparkles", "autoDraft")
        if let message = reader.menu {
            showMessageActions(reader, message: message)
        }
    }

    private func showMessageActions(_ reader: Snapshot.Reader, message: String) {
        model.send("menuShown", id: message, reader: reader.id)
        guard presentedViewController == nil else { return }
        let sheet = UIAlertController(title: nil, message: nil, preferredStyle: .actionSheet)
        func add(_ title: String, _ action: String, _ value: String = "",
                 style: UIAlertAction.Style = .default) {
            sheet.addAction(UIAlertAction(title: title, style: style) { [weak model] _ in
                model?.send(action, value, id: message, reader: reader.id)
            })
        }
        add("Reply", "reply", "reply")
        add("Reply All", "reply", "all")
        add("Forward", "reply", "forward")
        add("Message Details", "details")
        add("Labels", "labels")
        add("Move", "move")
        add("Commands", "commands")
        if reader.unsubscribe { add("Unsubscribe", "unsubscribe") }
        add("Move to Trash", "act", "trash", style: .destructive)
        sheet.addAction(UIAlertAction(title: "Cancel", style: .cancel))
        sheet.popoverPresentationController?.sourceView = navigationItem.titleView
        present(sheet, animated: true)
    }

    func configure(_ snapshot: Snapshot, surface: UIView) {
        loadViewIfNeeded()
        pdfBounds = snapshot.pdfBounds
        pdfPan.isEnabled = pdfBounds != nil
        still?.removeFromSuperview()
        still = nil
        if snapshot.usesSurface && surface.superview !== view {
            cover(surface)
        }
        if snapshot.accounts != nil || snapshot.timing != nil {
            let content = NativePanel(state: snapshot, model: model)
            if let panel {
                panel.rootView = content
            } else {
                let controller = UIHostingController(rootView: content)
                addChild(controller)
                cover(controller.view)
                controller.didMove(toParent: self)
                panel = controller
            }
        } else if let panel {
            panel.willMove(toParent: nil)
            panel.view.removeFromSuperview()
            panel.removeFromParent()
            self.panel = nil
        }
        if let draft = snapshot.draft {
            if composer?.draftID != draft.id {
                composer?.removeFromSuperview()
                let editor = Composer(model: model, draft: draft)
                cover(editor)
                composer = editor
            }
            composer?.isHidden = false
            composer?.show(draft, message: snapshot.notice)
        } else if let composer {
            composer.removeFromSuperview()
            self.composer = nil
        }
        guard route != snapshot.route || reader != snapshot.reader || draftID != snapshot.editorID else { return }
        draftID = snapshot.editorID
        route = snapshot.route
        reader = snapshot.reader
        if snapshot.page == "reader" {
            configureReader(reader, surface: surface)
        } else if snapshot.page == "compose" {
            title = snapshot.reply == true ? "Reply" : "New Message"
            navigationItem.leftBarButtonItem = menu("Close", "xmark", [
                action("Save Draft", "tray.and.arrow.down", "save"),
                action("Delete Draft", "trash", "discard", destructive: true)
            ])
            let send = button("Send", "arrow.up", "send")
            if #available(iOS 26, *) { send.style = .prominent }
            let attach = button("Attach File", "paperclip", "attach")
            let later = button("Send Later", "clock", "schedule")
            let snippets = button("Snippets", "text.quote", "snippets")
            let more = menu("More", "ellipsis", [
                action("Attach File", "paperclip", "attach"),
                action("Snippets", "text.quote", "snippets"),
                action("Send Later", "clock", "schedule"),
                action("Remind Me", "bell", "remind"),
                action("Commands", "command", "commands")
            ])
            navigationItem.rightBarButtonItems = [send, more]
            toolbarItems = [attach, .flexibleSpace(), snippets, .flexibleSpace(), later,
                            .flexibleSpace(), button("Remind Me", "bell", "remind")]
        }
    }
}
