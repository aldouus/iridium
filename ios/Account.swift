import SwiftUI

struct AccountView: View {
    let state: Snapshot
    let model: MailModel
    private var disconnect: Bool { state.page == "disconnect" }
    private var title: String {
        switch state.page {
        case "accounts": return "Accounts"
        case "disconnect": return "Disconnect Account"
        default: return "Sign Out"
        }
    }

    var body: some View {
        NavigationPage {
            Form {
                switch state.page {
                case "accounts": accounts
                default: confirm
                }
                if state.busy {
                    HStack { Spacer(); ProgressView(); Spacer() }
                } else if let message = state.notice?.nonempty {
                    Text(message).font(.subheadline).foregroundStyle(.secondary)
                }
            }
            .navigationTitle(title)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button { model.send("back") } label: { Label("Close", systemImage: "xmark") }
                }
            }
            .disabled(state.busy)
        }
    }

    @ViewBuilder private var accounts: some View {
        Section {
            if state.sample {
                Label("Sample Mailbox", systemImage: "tray")
            }
            ForEach(state.accounts ?? []) { account in
                Button { model.send("switch", account.email) } label: {
                    HStack {
                        VStack(alignment: .leading, spacing: 3) {
                            if !account.name.isEmpty { Text(account.name).font(.headline) }
                            Text(account.email).font(.subheadline).foregroundStyle(.secondary)
                        }
                        Spacer()
                        if account.email == state.email {
                            Image(systemName: "checkmark").foregroundStyle(.tint)
                        }
                    }.contentShape(Rectangle())
                }.buttonStyle(.plain)
                .swipeActions {
                    if account.id != state.accounts?.first?.id {
                        Button("Make First") { model.send("first", account.email) }.tint(.indigo)
                    }
                }
            }
            Button(state.sample ? "Sign in with Google" : "Add Google Account") { model.send("connect") }
        }
        if !state.sample {
            Section {
                if !state.email.isEmpty {
                    Button("Disconnect This Account", role: .destructive) { model.send("disconnect") }
                }
                Button("Sign Out", role: .destructive) { model.send("signout") }
            }
        }
    }

    private var confirm: some View {
        Section {
            Text(disconnect
                ? "Iridium will remove \(state.email) and its schedules, preferences and snippets."
                : "Iridium will end this session on this device.")
            Button(disconnect ? "Disconnect" : "Sign Out", role: .destructive) {
                model.send("confirm", state.email)
            }
            Button("Cancel") { model.send("back") }
        }
    }
}
