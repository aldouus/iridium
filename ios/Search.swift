import SwiftUI

struct SearchView: View {
    @EnvironmentObject private var model: MailModel
    @State private var text = ""
    private var query: String { text.trimmingCharacters(in: .whitespacesAndNewlines) }
    private var results: Mailbox? {
        guard model.state?.page == "search", query == model.state?.query else { return nil }
        return model.state?.mail
    }

    private func submit(_ value: String) {
        guard !value.isEmpty else { return }
        text = value
        model.send("search", value)
        UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder),
                                         to: nil, from: nil, for: nil)
    }

    var body: some View {
        NavigationPage {
            List {
                if let results {
                    ConversationRows(box: results)
                } else {
                    suggestions
                }
            }
            .listStyle(.plain)
            .navigationTitle("Search")
            .toolbar {
                ToolbarItem(placement: .navigationBarLeading) {
                    if results?.rows.contains(where: \.selected) == true {
                        Button("Cancel") { model.send("clear") }
                    }
                }
                ToolbarItemGroup(placement: .navigationBarTrailing) {
                    if results?.rows.contains(where: \.selected) == true {
                        Button { model.send("act", "archive") } label: { Label("Archive", systemImage: "archivebox") }
                        SelectionMenu()
                    }
                }
            }
            .searchable(text: $text, prompt: "Search mail")
            .autocorrectionDisabled()
            .textInputAutocapitalization(.never)
            .onSubmit(of: .search) { submit(query) }
            .onChange(of: text) { value in
                if value.isEmpty && model.state?.query?.nonempty != nil { model.send("search") }
            }
            .onChange(of: model.state?.page) { page in
                if page == "search" { text = model.state?.query ?? "" }
            }
        }
    }

    @ViewBuilder private var suggestions: some View {
        let recent = (model.state?.recent ?? []).filter { query.isEmpty || $0.localizedCaseInsensitiveContains(query) }
        let contacts = (model.state?.contacts ?? []).filter {
            $0.count == 2 && (query.isEmpty || $0.joined(separator: " ").localizedCaseInsensitiveContains(query))
        }
        if !query.isEmpty {
            Button { submit(query) } label: { Label("Search for “\(query)”", systemImage: "magnifyingglass") }
        }
        if !recent.isEmpty {
            Section("Recent Searches") {
                ForEach(recent, id: \.self) { item in
                    Button { submit(item) } label: { Label(item, systemImage: "clock.arrow.circlepath") }
                }
            }
        }
        if !contacts.isEmpty {
            Section("People") {
                ForEach(contacts.prefix(12), id: \.self) { contact in
                    Button { submit("from:\(contact[1]) OR to:\(contact[1]) OR cc:\(contact[1])") } label: {
                        HStack(spacing: 12) {
                            Image(systemName: "person.crop.circle").font(.title).foregroundStyle(.secondary)
                            VStack(alignment: .leading) {
                                Text(contact[0].nonempty ?? contact[1]).foregroundStyle(.primary)
                                Text(contact[1]).font(.subheadline).foregroundStyle(.secondary)
                            }.lineLimit(1)
                        }
                    }.buttonStyle(.plain)
                }
            }
        }
    }
}
