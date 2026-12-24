import SwiftUI

struct NativeTabs: View {
    @ObservedObject var model: MailModel

    private var selection: Binding<Destination> {
        Binding(get: { model.tab }, set: { model.select($0) })
    }

    // Use the system bar without a custom background. iOS 26 supplies the
    // glass material, scroll edges and separate search control automatically.
    @ViewBuilder private var tabs: some View {
        if #available(iOS 18, *) {
            TabView(selection: selection) {
                Tab("Mail", systemImage: "tray", value: Destination.mail) { MailView() }
                Tab("Calendar", systemImage: "calendar", value: Destination.calendar) { CalendarView() }
                Tab("Settings", systemImage: "gearshape", value: Destination.settings) { SettingsView() }
                Tab(value: Destination.search, role: .search) { SearchView() }
            }
        } else {
            TabView(selection: selection) {
                MailView().tabItem { Label("Mail", systemImage: "tray") }.tag(Destination.mail)
                CalendarView().tabItem { Label("Calendar", systemImage: "calendar") }.tag(Destination.calendar)
                SettingsView().tabItem { Label("Settings", systemImage: "gearshape") }.tag(Destination.settings)
                SearchView().tabItem { Label("Search", systemImage: "magnifyingglass") }.tag(Destination.search)
            }
        }
    }

    @ViewBuilder private var navigation: some View {
        if #available(iOS 26.1, *) {
            let splits = model.tab == .mail ? model.state?.mail?.splits ?? [] : []
            tabs.tabViewBottomAccessory(isEnabled: splits.count > 1) {
                InboxBar(splits: splits)
            }
        } else {
            tabs
        }
    }

    var body: some View {
        navigation.environmentObject(model)
            .overlay(alignment: .top) {
                if let state = model.state, let notice = state.notice, !notice.isEmpty {
                    HStack(spacing: 16) {
                        Text(notice).font(.subheadline)
                        if state.undo == true {
                            Button("Undo") { model.send("undo") }.font(.subheadline.bold())
                        }
                    }
                    .padding(.horizontal, 20).padding(.vertical, 12)
                    .background(.regularMaterial, in: Capsule())
                    .padding(.horizontal)
                    .padding(.top, 54)
                    .transition(.move(edge: .top).combined(with: .opacity))
                }
            }
            .animation(.easeInOut(duration: 0.2), value: model.state?.notice)
    }
}

struct NavigationPage<Content: View>: View {
    @ViewBuilder var content: () -> Content

    @ViewBuilder var body: some View {
        if #available(iOS 16, *) {
            NavigationStack {
                content()
                    .scrollContentBackground(.hidden)
                    .background(Color.iridiumBackground)
                    .foregroundStyle(Color.iridiumInk)
            }
        } else {
            NavigationView {
                content().background(Color.iridiumBackground).foregroundStyle(Color.iridiumInk)
            }.navigationViewStyle(.stack)
        }
    }
}

struct AccountRow: View {
    @EnvironmentObject private var model: MailModel
    var body: some View {
        if let state = model.state {
            HStack(spacing: 14) {
                if let profile = model.profile {
                    Image(uiImage: profile).resizable().scaledToFill()
                        .frame(width: 46, height: 46).clipShape(Circle())
                } else {
                    Text(state.email.prefix(1).uppercased()).font(.title3.weight(.semibold))
                        .frame(width: 46, height: 46)
                        .background(Color.secondary.opacity(0.14), in: Circle())
                }
                VStack(alignment: .leading, spacing: 3) {
                    Text(state.sample ? "Sample Mailbox" : state.name?.nonempty ?? state.email)
                        .font(.headline)
                    if state.sample || state.name?.nonempty != nil {
                        Text(state.email).font(.subheadline).foregroundStyle(.secondary)
                    }
                }
                .lineLimit(1).truncationMode(.middle)
            }
            .foregroundStyle(Color.iridiumInk)
            .padding(.vertical, 5)
        }
    }
}

extension String {
    var nonempty: String? { isEmpty ? nil : self }
}

struct SettingsView: View {
    @EnvironmentObject private var model: MailModel

    var body: some View {
        NavigationPage {
            Form {
                Section {
                    Button { model.send("accounts") } label: { AccountRow() }.buttonStyle(.plain)
                    if model.state?.sample == true {
                        Button("Sign in with Google") { model.send("connect") }
                            .disabled(model.state?.busy == true)
                    }
                }
                if let preferences = model.state?.settings {
                    let groups = preferences.map(\.group).reduce(into: [String]()) { values, name in
                        if !values.contains(name) { values.append(name) }
                    }
                    ForEach(groups, id: \.self) { group in
                        Section {
                            ForEach(preferences.filter { $0.group == group && $0.title != "Accounts" }) { pref in
                                item(pref)
                            }
                        } header: { if !group.isEmpty { Text(group) } }
                    }
                }
            }
            .navigationTitle("Settings")
        }
    }

    @ViewBuilder private func item(_ preference: Preference) -> some View {
        let name = preference.title
        let enabled = preference.hint == "On"
        switch preference.kind {
        case "theme":
            Picker("Appearance", selection: Binding(get: { preference.hint },
                set: { model.send("theme", $0) })) {
                ForEach(["System", "Light", "Dark"], id: \.self) { Text($0).tag($0) }
            }
        case "toggle":
            Toggle(name, isOn: Binding(get: { enabled }, set: { value in
                if value != enabled { model.send("setting", name) }
            }))
        default:
            Button(role: name == "Sign out" ? .destructive : nil) {
                model.send("setting", name)
            } label: {
                HStack {
                    Text(name).foregroundColor(name == "Sign out" ? .red : .iridiumInk)
                    Spacer()
                    if preference.kind == "cycle" { Text(preference.hint).foregroundStyle(.secondary) }
                    Image(systemName: preference.kind == "link" ? "arrow.up.right" : "chevron.right")
                        .font(.caption.bold()).foregroundStyle(.tertiary)
                }.contentShape(Rectangle())
            }
        }
    }
}
