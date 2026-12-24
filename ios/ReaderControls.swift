import SwiftUI

private extension View {
    @ViewBuilder func readerGlass() -> some View {
        if #available(iOS 26, *) {
            glassEffect(.regular.tint(Color.iridiumBackground.opacity(0.68)), in: Capsule())
        } else {
            background(.regularMaterial, in: Capsule())
                .overlay(Capsule().strokeBorder(.secondary.opacity(0.2)))
        }
    }
}

final class ReaderContact: UIControl {
    private let initial = UILabel()
    private let name = UILabel()
    private let address = UILabel()
    private var thread = ""
    override var intrinsicContentSize: CGSize { CGSize(width: 420, height: 44) }

    init(model: MailModel) {
        super.init(frame: CGRect(x: 0, y: 0, width: 420, height: 44))
        let effect: UIVisualEffect
        if #available(iOS 26, *) {
            effect = UIGlassEffect(style: .regular)
        } else {
            effect = UIBlurEffect(style: .systemMaterial)
        }
        let glass = UIVisualEffectView(effect: effect)
        glass.frame = bounds
        glass.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        glass.layer.cornerRadius = 22
        glass.clipsToBounds = true
        glass.isUserInteractionEnabled = false
        addSubview(glass)
        initial.backgroundColor = UIColor(red: 0.41, green: 0.63, blue: 0.21, alpha: 1)
        initial.layer.cornerRadius = 16
        initial.clipsToBounds = true
        initial.textColor = .iridiumLight
        initial.textAlignment = .center
        initial.font = .systemFont(ofSize: 12, weight: .medium)
        name.font = .systemFont(ofSize: 12, weight: .semibold)
        name.textColor = .iridiumInk
        address.font = .systemFont(ofSize: 12)
        address.textColor = .iridiumInk.withAlphaComponent(0.83)
        address.lineBreakMode = .byTruncatingMiddle
        let text = UIStackView(arrangedSubviews: [name, address])
        text.axis = .vertical
        text.spacing = 1
        let stack = UIStackView(arrangedSubviews: [initial, text])
        stack.spacing = 9
        stack.alignment = .center
        stack.translatesAutoresizingMaskIntoConstraints = false
        // Keep the avatar and sender outside the glass vibrancy treatment.
        stack.isUserInteractionEnabled = false
        addSubview(stack)
        NSLayoutConstraint.activate([
            initial.widthAnchor.constraint(equalToConstant: 32),
            initial.heightAnchor.constraint(equalToConstant: 32),
            stack.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 6),
            stack.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -12),
            stack.centerYAnchor.constraint(equalTo: centerYAnchor),
        ])
        isAccessibilityElement = true
        accessibilityTraits = .button
        accessibilityHint = "Show or hide message details"
        addAction(UIAction { [weak self] _ in
            guard let self else { return }
            model.send("details", reader: self.thread)
        }, for: .touchUpInside)
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) { fatalError() }

    func show(_ reader: Snapshot.Reader) {
        thread = reader.id
        let title = reader.name.nonempty ?? reader.address.nonempty ?? "Unknown sender"
        initial.text = title.prefix(1).uppercased()
        name.text = title
        address.text = reader.address
        address.isHidden = reader.address.isEmpty || reader.address == title
        accessibilityLabel = address.isHidden ? title : "\(title), \(reader.address)"
    }
}

struct ReaderControls: View {
    static let rowHeight: CGFloat = 48
    static let height = rowHeight * 2 + 12
    let reader: Snapshot.Reader
    let model: MailModel
    @State private var addingComment = false
    @State private var comment = ""

    private func send(_ action: String, _ value: String = "") {
        model.send(action, value, reader: reader.id)
    }

    private var reply: some View {
        HStack(spacing: 7) {
            Button {
                comment = ""
                addingComment = true
            } label: {
                Image(systemName: "plus.bubble").frame(width: 48, height: 48)
                    .contentShape(Circle())
            }
            .readerGlass()
            .accessibilityLabel("Add private comment")
            .alert("Private comment", isPresented: $addingComment) {
                TextField("Write a comment", text: $comment)
                Button("Cancel", role: .cancel) {}
                Button("Add comment") { send("comment", comment) }
                    .disabled(comment.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            } message: {
                Text("Only you can see this comment on this device.")
            }
            HStack(spacing: 0) {
                Menu {
                    Button { send("reply", "reply") } label: { Label("Reply", systemImage: "arrowshape.turn.up.left") }
                    Button { send("reply", "all") } label: { Label("Reply All", systemImage: "arrowshape.turn.up.left.2") }
                    Button { send("reply", "forward") } label: { Label("Forward", systemImage: "arrowshape.turn.up.right") }
                } label: {
                    HStack(spacing: 7) {
                        Image(systemName: "arrowshape.turn.up.left.2")
                        Image(systemName: "chevron.down").font(.system(size: 11, weight: .bold))
                    }
                    .frame(width: 70, height: 48)
                    .contentShape(Rectangle())
                }
                .accessibilityLabel("Reply")
                .accessibilityHint("Choose reply, reply all or forward")
                Button { send("reply", "all") } label: {
                    Text("Reply all").font(.subheadline)
                        .lineLimit(1).minimumScaleFactor(0.78)
                        .frame(maxWidth: .infinity, minHeight: 48, alignment: .leading)
                        .contentShape(Rectangle())
                }
                .accessibilityLabel("Compose reply all")
                Button { send("reply", "dictate") } label: {
                    Image(systemName: "waveform")
                        .font(.system(size: 18, weight: .semibold))
                        .foregroundStyle(Color(uiColor: .iridiumLight))
                        .frame(width: 34, height: 34)
                        .background(Color(red: 0.74, green: 0.62, blue: 0.96), in: Circle())
                        .frame(width: 48, height: 48)
                        .contentShape(Circle())
                }
                .accessibilityLabel("Dictate reply all")
                .accessibilityHint("Opens a reply for keyboard dictation")
            }
            .readerGlass()
        }
    }

    private func icon(_ symbol: String) -> some View {
        Image(systemName: symbol)
            .frame(maxWidth: .infinity, minHeight: 48)
            .contentShape(Rectangle())
    }

    private var actions: some View {
        HStack(spacing: 0) {
            Button { send("act", "read") } label: {
                icon(reader.unread ? "envelope.open" : "envelope.badge")
            }
            .accessibilityLabel(reader.unread ? "Mark as Read" : "Mark as Unread")
            Button { send("remind") } label: { icon("clock") }
                .accessibilityLabel("Remind Me")
            Button { send("act", reader.restore ? "restore" : "archive") } label: {
                icon(reader.restore ? "tray" : "checkmark")
            }
            .accessibilityLabel(reader.restore ? "Move to Inbox" : "Archive")
            Button { send("act", "star") } label: { icon(reader.starred ? "star.fill" : "star") }
                .accessibilityLabel(reader.starred ? "Unstar" : "Star")
            Menu {
                Button { send("step", "previous") } label: {
                    Label("Previous conversation", systemImage: "chevron.up")
                }.disabled(!reader.previous)
                Button { send("step", "next") } label: {
                    Label("Next conversation", systemImage: "chevron.down")
                }.disabled(!reader.next)
            } label: {
                icon("chevron.up.chevron.down")
            }
            .accessibilityLabel("Navigate conversations")
            .disabled(!reader.previous && !reader.next)
        }
        .padding(.horizontal, 6)
        .readerGlass()
    }

    var body: some View {
        GeometryReader { area in
            Group {
                if area.size.height <= Self.rowHeight {
                    HStack(spacing: 12) {
                        reply
                        actions
                    }
                    .frame(maxWidth: 685)
                } else {
                    VStack(spacing: 12) {
                        reply
                        actions
                    }
                    .frame(maxWidth: 500)
                }
            }
            .padding(.horizontal, 23)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .buttonStyle(.plain)
        .font(.system(size: 20, weight: .medium))
        .foregroundStyle(Color.iridiumInk)
        .background {
            // The message can have light paper in dark mode, or vice versa.
            Rectangle().fill(.thinMaterial)
                .overlay(Color.iridiumBackground.opacity(0.48))
                .mask(LinearGradient(colors: [.clear, .black, .black, .black],
                                     startPoint: .top, endPoint: .bottom))
                .padding(.top, -20).padding(.bottom, -40)
                .ignoresSafeArea(.container, edges: .horizontal)
                .allowsHitTesting(false)
        }
        // UIKit positions this bar. Keyboard insets must not switch layouts
        // and remove the button that owns the comment alert or a menu.
        .ignoresSafeArea(.all, edges: .bottom)
    }
}
