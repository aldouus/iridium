import SwiftUI

struct InboxBar: View {
    @EnvironmentObject private var model: MailModel
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    let splits: [Mailbox.Split]

    var body: some View {
        let selected = splits.first(where: \.active)?.id
        ScrollViewReader { scroll in
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 0) {
                    ForEach(splits) { split in
                        Button {
                            if !split.active { model.send("inbox", split.name, id: split.id) }
                        } label: {
                            HStack(alignment: .firstTextBaseline, spacing: 4) {
                                Text(split.name)
                                    .font(.callout.weight(split.active ? .semibold : .medium))
                                    .foregroundStyle(split.active ? Color.iridiumInk : Color.secondary)
                                Text(split.count, format: .number)
                                    .font(.subheadline).foregroundStyle(.secondary)
                            }
                            .lineLimit(1)
                            .padding(.horizontal, 12)
                            .frame(minWidth: 44, minHeight: 44)
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel("\(split.name) inbox")
                        .accessibilityValue("^[\(split.count) conversation](inflect: true)")
                        .accessibilityAddTraits(split.active ? .isSelected : [])
                        .id(split.id)
                    }
                }
                .padding(.horizontal, 12)
                .dynamicTypeSize(...DynamicTypeSize.accessibility3)
            }
            .onAppear { if let selected { scroll.scrollTo(selected) } }
            .onChange(of: selected) { id in
                if let id {
                    withAnimation(reduceMotion ? nil : .easeInOut(duration: 0.2)) { scroll.scrollTo(id) }
                }
            }
        }
    }
}

struct MailView: View {
    @EnvironmentObject private var model: MailModel
    @State private var folders = false
    @State private var afterFolders: (() -> Void)?
    private var mailbox: Mailbox? { model.state?.page == "mail" ? model.state?.mail : nil }
    private var splits: [Mailbox.Split] { mailbox?.splits ?? [] }
    private var selection: Int { mailbox?.rows.filter(\.selected).count ?? 0 }
    private var title: String {
        if selection > 0 { return "\(selection) Selected" }
        return splits.isEmpty ? mailbox?.title ?? "Mail" : "Inbox"
    }

    var body: some View {
        NavigationPage {
            List {
                if let box = mailbox {
                    if let error = model.state?.error?.nonempty {
                        Button { model.send("refresh") } label: {
                            Label(error, systemImage: "exclamationmark.arrow.triangle.2.circlepath")
                                .font(.footnote)
                        }
                    }
                    if box.localDrafts > 0 {
                        Button("On this device (\(box.localDrafts))") { model.send("drafts") }
                    }
                    if box.failed { Button("Review failed delivery") { model.send("recover") } }
                    ConversationRows(box: box)
                } else { ProgressView() }
            }
            .listStyle(.plain)
            .safeAreaInset(edge: .bottom, spacing: 0) {
                // The system accessory can only be disabled per tab from iOS 26.1.
                if #unavailable(iOS 26.1), splits.count > 1 {
                    InboxBar(splits: splits)
                        .frame(height: 48)
                        .background(.regularMaterial, in: Capsule())
                        .clipShape(Capsule())
                        .padding(.horizontal, 20).padding(.bottom, 8)
                }
            }
            .refreshable { await model.refresh() }
            .navigationTitle(title)
            .navigationBarTitleDisplayMode(selection > 0 ? .inline : .large)
            .toolbar {
                ToolbarItem(placement: .navigationBarLeading) {
                    if selection > 0 {
                        Button("Cancel") { model.send("clear") }
                    } else {
                        Button {
                            model.send("photo")
                            folders = true
                        } label: { Label("Mailboxes", systemImage: "sidebar.left") }
                    }
                }
                ToolbarItemGroup(placement: .navigationBarTrailing) {
                    if selection > 0 {
                        Button { model.send("act", "archive") } label: { Label("Archive", systemImage: "archivebox") }
                        SelectionMenu()
                    } else {
                        MailMenu()
                        Button { model.send("compose") } label: { Label("Compose", systemImage: "square.and.pencil") }
                    }
                }
            }
            .sheet(isPresented: $folders, onDismiss: {
                // Some destinations present another sheet. Let UIKit finish
                // the interactive dismissal before dispatching the selection.
                let action = afterFolders
                afterFolders = nil
                action?()
            }) { FolderSheet(selection: $afterFolders) }
        }
    }
}

private struct MailMenu: View {
    @EnvironmentObject private var model: MailModel
    var body: some View {
        let filter = model.state?.mail?.filter ?? "All"
        Menu {
            Button { model.send("commands") } label: { Label("Commands", systemImage: "command") }
            Button { model.send("all") } label: { Label("Select All", systemImage: "checkmark.circle") }
            Section("Filter") {
                ForEach(["All", "Unread", "Starred", "Important"], id: \.self) { option in
                    Button { model.send("filter", option) } label: {
                        if option == filter { Label(option, systemImage: "checkmark") } else { Text(option) }
                    }
                }
            }
        } label: {
            Label("Mail Options", systemImage: filter == "All" ? "ellipsis" : "line.3.horizontal.decrease.circle.fill")
        }
    }
}

struct SelectionMenu: View {
    @EnvironmentObject private var model: MailModel
    var body: some View {
        Menu {
            Button { model.send("all") } label: { Label("Select All", systemImage: "checkmark.circle") }
            Button { model.send("act", "star") } label: { Label("Toggle Star", systemImage: "star") }
            Button { model.send("act", "read") } label: { Label("Toggle Read", systemImage: "envelope") }
            Button { model.send("act", "restore") } label: { Label("Move to Inbox", systemImage: "tray") }
            Button { model.send("labels") } label: { Label("Labels", systemImage: "tag") }
            Button { model.send("move") } label: { Label("Move", systemImage: "folder") }
            Button(role: .destructive) { model.send("act", "trash") } label: {
                Label("Move to Trash", systemImage: "trash")
            }
        } label: { Label("Selection Actions", systemImage: "ellipsis") }
    }
}

private struct FolderSheet: View {
    @EnvironmentObject private var model: MailModel
    @Environment(\.dismiss) private var dismiss
    @Binding var selection: (() -> Void)?

    private func choose(_ action: String, _ value: String = "", id: String = "") {
        selection = { [model] in model.send(action, value, id: id) }
        dismiss()
    }

    private let symbols = [
        "Inbox": "tray", "Starred": "star", "Drafts": "doc", "Sent": "paperplane",
        "Done": "archivebox", "Auto Archived": "tray.full", "Scheduled": "clock",
        "Reminders": "bell", "Snippets": "text.quote", "Spam": "exclamationmark.octagon",
        "Trash": "trash", "Commands": "command", "All Mail": "tray.2", "Muted": "bell.slash",
        "Recent Opens": "envelope.open", "Chat": "bubble.left", "Auto Labels": "sparkles",
        "Split Inbox Settings": "rectangle.split.3x1"
    ]

    var body: some View {
        NavigationPage {
            List {
                Section {
                    Button { choose("accounts") } label: { AccountRow() }.buttonStyle(.plain)
                    if model.state?.sample == true {
                        Button("Sign in with Google") {
                            choose("connect")
                        }
                    }
                }
                if let entries = model.state?.mail?.folders {
                    let sections = entries.reduce(into: [[Mailbox.Folder]]()) { groups, entry in
                        if ["Settings", "Calendar"].contains(entry.name) && entry.index < 14 { return }
                        if groups.isEmpty || entry.divider { groups.append([]) }
                        groups[groups.count-1].append(entry)
                    }
                    ForEach(sections.indices, id: \.self) { index in
                        Section {
                            ForEach(sections[index]) { row in
                                Button {
                                    choose("folder", row.name, id: String(row.index))
                                } label: {
                                    HStack {
                                        Label(row.name, systemImage: symbols[row.name] ?? "tag")
                                            .padding(.leading, CGFloat(min(3, row.depth)) * 16)
                                        Spacer()
                                        if row.active { Image(systemName: "checkmark").foregroundStyle(.tint) }
                                    }.contentShape(Rectangle())
                                }.buttonStyle(.plain)
                            }
                        }
                    }
                }
            }
            .navigationTitle("Mailboxes").navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button { dismiss() } label: { Label("Close", systemImage: "xmark") }
                }
            }
        }
    }
}

struct ConversationRows: View {
    @EnvironmentObject private var model: MailModel
    let box: Mailbox
    private var selecting: Bool { box.rows.contains(where: \.selected) }

    var body: some View {
        ForEach(box.extra) { item in
            HStack {
                VStack(alignment: .leading, spacing: 4) {
                    Text(item.title).font(.headline).lineLimit(2)
                    Text(item.detail).font(.subheadline).foregroundStyle(.secondary).lineLimit(2)
                }
                Spacer()
                if item.date > 0 {
                    Text(Date(timeIntervalSince1970: item.date), format: .dateTime.month().day().hour().minute())
                        .font(.caption).foregroundStyle(.secondary)
                }
            }
            .padding(.vertical, 5).contentShape(Rectangle())
            .onTapGesture {
                if ["preview", "hit"].contains(item.action) { model.send(item.action, id: item.id) }
            }
            .swipeActions {
                if item.action == "cancel" {
                    Button("Remove", role: .destructive) { model.send("cancel", id: item.id) }
                }
            }
        }
        let multi = selecting
        ForEach(box.rows) { row in
            Button { model.send(multi ? "select" : "open", id: row.id) } label: {
                ConversationRow(row: row, icon: box.icons[row.domain], selecting: multi)
            }
            .buttonStyle(.plain)
            .listRowInsets(EdgeInsets(top: 11, leading: 10, bottom: 11, trailing: 18))
            .listRowBackground(row.selected ? Color.accentColor.opacity(0.11) : Color.clear)
            .onAppear { model.send("visible", "yes", id: row.id) }
            .onDisappear { model.send("visible", "no", id: row.id) }
            .contextMenu {
                Button { model.send("select", id: row.id) } label: {
                    Label(row.selected ? "Deselect" : "Select", systemImage: "checkmark.circle")
                }
                if multi {
                    Button { model.send("range", id: row.id) } label: {
                        Label("Select Through Here", systemImage: "checklist")
                    }
                } else {
                    read(row)
                    star(row)
                    archive(row)
                    trash(row)
                }
            }
            .swipeActions(edge: .leading) { if !multi { read(row); star(row) } }
            .swipeActions(edge: .trailing) { if !multi { archive(row); trash(row) } }
        }
        if box.more {
            Button("Load More") { model.send("more") }
                .frame(maxWidth: .infinity).disabled(model.state?.busy == true)
        }
        if box.rows.isEmpty && box.extra.isEmpty {
            let searching = box.folder == "Search" && box.splits.isEmpty
            VStack(spacing: 12) {
                if model.state?.busy == true { ProgressView() } else {
                    Image(systemName: searching ? "magnifyingglass" : "tray")
                        .font(.system(size: 36)).foregroundStyle(.tertiary)
                    Text(searching ? "No results" : "No messages")
                        .font(.headline).foregroundStyle(.secondary)
                }
            }.frame(maxWidth: .infinity).padding(.top, 100).listRowSeparator(.hidden)
        }
    }

    private func archive(_ row: Mailbox.Conversation) -> some View {
        let restore = ["Done", "Spam", "Trash", "Auto Archived"].contains(box.folder)
        return Button { model.send("act", restore ? "restore" : "archive", id: row.id) } label: {
            Label(restore ? "Move to Inbox" : "Archive", systemImage: restore ? "tray" : "archivebox")
        }.tint(.indigo)
    }

    private func read(_ row: Mailbox.Conversation) -> some View {
        Button { model.send("act", "read", id: row.id) } label: {
            Label(row.unread ? "Mark as Read" : "Mark as Unread", systemImage: row.unread ? "envelope.open" : "envelope")
        }.tint(.blue)
    }

    private func star(_ row: Mailbox.Conversation) -> some View {
        Button { model.send("act", "star", id: row.id) } label: {
            Label(row.starred ? "Unstar" : "Star", systemImage: row.starred ? "star.slash" : "star")
        }.tint(.orange)
    }

    private func trash(_ row: Mailbox.Conversation) -> some View {
        Button(role: .destructive) { model.send("act", "trash", id: row.id) } label: {
            Label("Trash", systemImage: "trash")
        }
    }
}

private struct ConversationRow: View {
    @Environment(\.colorScheme) private var scheme
    let row: Mailbox.Conversation
    let icon: Mailbox.Icon?
    let selecting: Bool

    @ViewBuilder private var avatar: some View {
        if selecting {
            Image(systemName: row.selected ? "checkmark.circle.fill" : "circle")
                .font(.title2).foregroundColor(row.selected ? .accentColor : .secondary)
        } else if let icon, let image = icon.image {
            let backing = icon.tone == "dark" && scheme == .dark ? Color(white: 0.9)
                : icon.tone == "light" && scheme == .light ? Color(white: 0.5) : Color.clear
            Image(uiImage: image).resizable().scaledToFit().padding(backing == .clear ? 0 : 3)
                .background(backing).clipShape(RoundedRectangle(cornerRadius: 7))
        } else {
            Text((row.sender.first(where: { $0.isLetter || $0.isNumber }).map(String.init) ?? "?").uppercased())
                .font(.subheadline.weight(.medium)).foregroundStyle(.secondary)
                .frame(width: 32, height: 32)
                .background(Color.secondary.opacity(0.12), in: RoundedRectangle(cornerRadius: 8))
        }
    }

    private var timestamp: String {
        let date = Date(timeIntervalSince1970: row.date)
        let calendar = Calendar.current
        if calendar.isDateInToday(date) { return date.formatted(date: .omitted, time: .shortened) }
        if calendar.isDateInYesterday(date) { return "Yesterday" }
        if calendar.isDate(date, equalTo: .now, toGranularity: .year) {
            return date.formatted(.dateTime.month(.abbreviated).day())
        }
        return date.formatted(date: .numeric, time: .omitted)
    }

    var body: some View {
        HStack(alignment: .top, spacing: 10) {
            HStack(spacing: 5) {
                Circle().fill(row.unread ? Color.accentColor : Color.clear).frame(width: 8, height: 8)
                avatar.frame(width: 32, height: 32)
            }.padding(.top, 2).accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 5) {
                    Text(row.displayName)
                        .font(.body.weight(row.unread ? .bold : .medium)).lineLimit(1)
                    if row.count > 1 {
                        Text("\(row.count)").font(.caption).foregroundStyle(.secondary)
                    }
                    Spacer(minLength: 2)
                    if row.starred { Image(systemName: "star.fill").foregroundStyle(.orange).font(.caption) }
                    if row.files { Image(systemName: "paperclip").font(.caption).foregroundStyle(.secondary) }
                    Text(timestamp).font(.subheadline).foregroundStyle(.secondary).lineLimit(1).layoutPriority(1)
                }
                Text(row.subject.nonempty ?? "(No subject)")
                    .font(.subheadline.weight(row.unread ? .semibold : .regular)).lineLimit(1)
                if !row.preview.isEmpty {
                    Text(row.preview).font(.subheadline).foregroundStyle(.secondary)
                        .lineLimit(2).multilineTextAlignment(.leading)
                }
            }
        }.contentShape(Rectangle()).accessibilityElement(children: .combine)
            .accessibilityValue(row.unread ? "Unread" : "")
            .accessibilityAddTraits(row.selected ? .isSelected : [])
    }
}
