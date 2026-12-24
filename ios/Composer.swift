import UIKit

/// Native input, selection, dictation and keyboard handling. Rust owns the
/// draft and suggestions. Revision numbers keep a delayed update from moving
/// the caret backwards when the user types several characters in one frame.
final class Composer: UIView, UITextFieldDelegate, UITextViewDelegate {
    private let model: MailModel
    let draftID: String
    private var revision: Int
    private var applying = false
    private var initialFocus = true
    private var expanded = false
    private let scroll = UIScrollView()
    private let stack = UIStackView()
    private let sender = UIButton(type: .system)
    private let track = UIButton(type: .system)
    private let copies = UIButton(type: .system)
    private let body = UITextView()
    private let attachments = UIStackView()
    private let suggestions = UIStackView()
    private let notice = UILabel()
    private var fields = [String: UITextField]()
    private var rows = [String: UIStackView]()
    private let names = ["To", "Cc", "Bcc", "Subject"]

    init(model: MailModel, draft: Snapshot.Draft) {
        self.model = model
        draftID = draft.id
        revision = draft.revision
        super.init(frame: .zero)
        backgroundColor = .iridiumBackground

        addSubview(scroll)
        scroll.translatesAutoresizingMaskIntoConstraints = false
        scroll.keyboardDismissMode = .interactive
        scroll.alwaysBounceVertical = true
        scroll.contentInsetAdjustmentBehavior = .never
        scroll.addSubview(stack)
        stack.translatesAutoresizingMaskIntoConstraints = false
        stack.axis = .vertical
        let guide = scroll.contentLayoutGuide
        let bottom = scroll.bottomAnchor.constraint(equalTo: safeAreaLayoutGuide.bottomAnchor)
        bottom.priority = .defaultHigh
        NSLayoutConstraint.activate([
            scroll.leadingAnchor.constraint(equalTo: safeAreaLayoutGuide.leadingAnchor),
            scroll.trailingAnchor.constraint(equalTo: safeAreaLayoutGuide.trailingAnchor),
            scroll.topAnchor.constraint(equalTo: safeAreaLayoutGuide.topAnchor),
            scroll.bottomAnchor.constraint(lessThanOrEqualTo: keyboardLayoutGuide.topAnchor),
            bottom,
            stack.leadingAnchor.constraint(equalTo: guide.leadingAnchor, constant: 20),
            stack.trailingAnchor.constraint(equalTo: guide.trailingAnchor, constant: -20),
            stack.topAnchor.constraint(equalTo: guide.topAnchor),
            stack.bottomAnchor.constraint(equalTo: guide.bottomAnchor, constant: -20),
            stack.widthAnchor.constraint(equalTo: scroll.frameLayoutGuide.widthAnchor, constant: -40)
        ])
        notice.textColor = .secondaryLabel
        notice.font = .preferredFont(forTextStyle: .subheadline)
        notice.numberOfLines = 0
        stack.addArrangedSubview(notice)
        sender.contentHorizontalAlignment = .leading
        sender.titleLabel?.lineBreakMode = .byTruncatingMiddle
        sender.titleLabel?.font = .preferredFont(forTextStyle: .body)
        sender.setTitleColor(.iridiumInk, for: .normal)
        sender.showsMenuAsPrimaryAction = true
        track.accessibilityLabel = "Read status"
        track.widthAnchor.constraint(equalToConstant: 44).isActive = true
        track.addAction(UIAction { [weak self] _ in self?.edit("track") }, for: .touchUpInside)
        row("From", sender, accessory: track)
        copies.setTitle("Cc/Bcc", for: .normal)
        copies.titleLabel?.font = .preferredFont(forTextStyle: .subheadline)
        copies.setContentHuggingPriority(.required, for: .horizontal)
        copies.setContentCompressionResistancePriority(.required, for: .horizontal)
        copies.addAction(UIAction { [weak self] _ in
            self?.expanded = true
            self?.updateCopies()
            self?.fields["Cc"]?.becomeFirstResponder()
        }, for: .touchUpInside)

        for name in names {
            let field = UITextField()
            field.textColor = .iridiumInk
            field.delegate = self
            fields[name] = field
            field.accessibilityLabel = name
            field.font = .preferredFont(forTextStyle: .body)
            field.adjustsFontForContentSizeCategory = true
            field.returnKeyType = .next
            field.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)
            if name != "Subject" {
                field.keyboardType = .emailAddress
                field.autocapitalizationType = .none
                field.autocorrectionType = .no
                field.spellCheckingType = .no
                field.smartQuotesType = .no
                field.smartDashesType = .no
            }
            field.addAction(UIAction { [weak self, weak field] _ in
                guard let field else { return }
                let cursor = field.selectedTextRange?.start ?? field.endOfDocument
                let prefix = field.textRange(from: field.beginningOfDocument, to: cursor)
                    .flatMap { field.text(in: $0) }
                self?.edit("edit", field: name, value: field.text ?? "", cursor: prefix?.utf8.count ?? 0)
            }, for: .editingChanged)
            row(name, field, accessory: name == "To" ? copies : nil)
        }
        suggestions.axis = .vertical
        attachments.axis = .vertical
        stack.addArrangedSubview(attachments)
        body.delegate = self
        body.backgroundColor = .clear
        body.textColor = .iridiumInk
        body.accessibilityLabel = "Message body"
        body.font = .preferredFont(forTextStyle: .body)
        body.adjustsFontForContentSizeCategory = true
        body.isScrollEnabled = false
        body.textContainerInset = UIEdgeInsets(top: 16, left: 0, bottom: 20, right: 0)
        body.textContainer.lineFragmentPadding = 0
        body.heightAnchor.constraint(greaterThanOrEqualToConstant: 240).isActive = true
        stack.addArrangedSubview(body)
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) { fatalError() }

    private func row(_ name: String, _ field: UIView, accessory: UIView? = nil) {
        let label = UILabel()
        label.text = name
        label.font = .preferredFont(forTextStyle: .body)
        label.adjustsFontForContentSizeCategory = true
        label.textColor = .secondaryLabel
        label.setContentCompressionResistancePriority(.required, for: .horizontal)
        label.setContentHuggingPriority(.required, for: .horizontal)
        let row = UIStackView(arrangedSubviews: [label, field])
        row.spacing = 10
        if let accessory { row.addArrangedSubview(accessory) }
        let height = row.heightAnchor.constraint(greaterThanOrEqualToConstant: 48)
        height.priority = .defaultHigh
        height.isActive = true
        rows[name] = row
        stack.addArrangedSubview(row)
        let separator = UIView()
        separator.backgroundColor = .separator
        let line = separator.heightAnchor.constraint(equalToConstant: 0.5)
        line.priority = .defaultHigh
        line.isActive = true
        stack.addArrangedSubview(separator)
    }

    private func updateCopies() {
        copies.isHidden = expanded
        for key in ["Cc", "Bcc"] {
            if let row = rows[key], let i = stack.arrangedSubviews.firstIndex(of: row) {
                row.isHidden = !expanded
                stack.arrangedSubviews[i + 1].isHidden = !expanded
            }
        }
    }

    private func edit(_ action: String, field: String = "", value: String = "", cursor: Int = 0) {
        guard !applying else { return }
        revision += 1
        model.edit(action, id: draftID, revision: revision, field: field, value: value, cursor: cursor)
    }

    func show(_ draft: Snapshot.Draft, message: String?) {
        guard draft.id == draftID, draft.revision >= revision else { return }
        applying = true
        defer { applying = false }
        revision = draft.revision
        notice.text = message
        notice.isHidden = message?.isEmpty != false
        sender.setTitle(draft.from, for: .normal)
        sender.menu = UIMenu(children: draft.aliases.map { alias in
            UIAction(title: alias, state: draft.from == alias ? .on : .off) { [weak self] _ in
                self?.edit("from", value: alias)
            }
        })
        sender.isUserInteractionEnabled = draft.aliases.count > 1
        track.setImage(UIImage(systemName: draft.tracking ? "eye.fill" : "eye.slash"), for: .normal)
        track.tintColor = draft.tracking ? .systemBlue : .secondaryLabel
        track.accessibilityValue = draft.tracking ? "On" : "Off"
        for (key, value) in zip(names, [draft.to, draft.cc, draft.bcc, draft.subject]) {
            if let field = fields[key], field.text != value, field.markedTextRange == nil {
                field.text = value
            }
        }
        expanded = expanded || !draft.cc.isEmpty || !draft.bcc.isEmpty
        updateCopies()
        body.spellCheckingType = draft.checkSpelling ? .yes : .no
        body.autocorrectionType = draft.autocorrect ? .yes : .no
        if body.text != draft.body && body.markedTextRange == nil {
            body.text = draft.body
            let prefix = String(decoding: draft.body.utf8.prefix(draft.cursor), as: UTF8.self)
            body.selectedRange = NSRange(location: prefix.utf16.count, length: 0)
        }
        showSuggestions(draft)
        attachments.arrangedSubviews.forEach { $0.removeFromSuperview() }
        for (index, file) in draft.files.enumerated() {
            let remove = UIButton(type: .system)
            remove.setImage(UIImage(systemName: "xmark.circle.fill"), for: .normal)
            remove.accessibilityLabel = "Remove \(file)"
            remove.addAction(UIAction { [weak self] _ in
                self?.edit("removeFile", field: String(index), value: file)
            }, for: .touchUpInside)
            let label = UILabel()
            label.text = file
            label.lineBreakMode = .byTruncatingMiddle
            label.font = .preferredFont(forTextStyle: .subheadline)
            let item = UIStackView(arrangedSubviews: [UIImageView(image: UIImage(systemName: "paperclip")), label, remove])
            item.alignment = .center
            item.spacing = 10
            remove.widthAnchor.constraint(equalToConstant: 44).isActive = true
            item.heightAnchor.constraint(greaterThanOrEqualToConstant: 44).isActive = true
            attachments.addArrangedSubview(item)
        }
        if draft.pending > 0 {
            let loading = UIActivityIndicatorView(style: .medium)
            loading.startAnimating()
            attachments.addArrangedSubview(loading)
        }
        if initialFocus {
            initialFocus = false
            DispatchQueue.main.async { [weak self] in
                guard let self, !self.isHidden, self.window != nil else { return }
                if draft.to.isEmpty || draft.field == "To" { self.fields["To"]?.becomeFirstResponder() }
                else { self.body.becomeFirstResponder() }
                self.showSuggestions(draft)
            }
        }
    }

    private func showSuggestions(_ draft: Snapshot.Draft) {
        suggestions.removeFromSuperview()
        suggestions.arrangedSubviews.forEach { $0.removeFromSuperview() }
        guard let field = draft.field, fields[field]?.isFirstResponder == true,
              let row = rows[field], let index = stack.arrangedSubviews.firstIndex(of: row) else { return }
        stack.insertArrangedSubview(suggestions, at: index + 2)
        for option in draft.suggestions where option.count == 2 {
            var style = UIButton.Configuration.plain()
            style.title = option[0].nonempty ?? option[1]
            style.subtitle = option[1]
            style.titleAlignment = .leading
            style.baseForegroundColor = .iridiumInk
            style.image = UIImage(systemName: "person.crop.circle")
            style.imagePadding = 12
            let button = UIButton(configuration: style, primaryAction: UIAction { [weak self] _ in
                self?.edit("recipient", value: option[1])
            })
            button.contentHorizontalAlignment = .leading
            suggestions.addArrangedSubview(button)
        }
    }

    func textFieldDidEndEditing(_ textField: UITextField) { suggestions.removeFromSuperview() }

    func textFieldShouldReturn(_ textField: UITextField) -> Bool {
        let next = names.compactMap { fields[$0] }
            .drop(while: { $0 !== textField }).dropFirst().first { $0.superview?.isHidden == false }
        if let next { next.becomeFirstResponder() } else { body.becomeFirstResponder() }
        return false
    }

    private var offset: Int {
        guard let position = body.selectedTextRange?.start,
              let range = body.textRange(from: body.beginningOfDocument, to: position) else { return 0 }
        return body.text(in: range)?.utf8.count ?? 0
    }

    func textViewDidChange(_ textView: UITextView) {
        edit("edit", field: "Body", value: textView.text, cursor: offset)
    }

    func textViewDidChangeSelection(_ textView: UITextView) {
        guard !applying, textView.isFirstResponder, let end = textView.selectedTextRange?.end else { return }
        edit("caret", cursor: offset)
        let caret = textView.caretRect(for: end)
        scroll.scrollRectToVisible(textView.convert(caret, to: scroll).insetBy(dx: 0, dy: -24), animated: false)
    }
}
