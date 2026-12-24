import SwiftUI

struct NativePanel: View {
    let state: Snapshot
    let model: MailModel

    var body: some View {
        if let timing = state.timing {
            TimingView(state: state, options: timing, model: model).id(timing.id)
        } else {
            AccountView(state: state, model: model)
        }
    }
}

private struct TimingView: View {
    let state: Snapshot
    let options: Snapshot.Timing
    let model: MailModel
    @State private var date: Date
    @State private var phrase = ""
    @FocusState private var enteringTime: Bool
    @State private var ifNoReply: Bool

    init(state: Snapshot, options: Snapshot.Timing, model: MailModel) {
        self.state = state
        self.options = options
        self.model = model
        let initial = options.due ?? options.presets.first?.due ?? Date.now.timeIntervalSince1970 + 1800
        _date = State(initialValue: Date(timeIntervalSince1970: initial))
        _ifNoReply = State(initialValue: options.ifNoReply)
    }

    private var title: String {
        options.reminder ? "Remind Me" : options.due == nil ? "Send Later" : "Reschedule"
    }

    private var resolved: Date? {
        if phrase.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty { return date }
        guard options.phrase == phrase, let parsed = options.parsed else { return nil }
        return Date(timeIntervalSince1970: parsed)
    }

    private func select(_ value: Date) {
        date = value
        phrase = ""
        enteringTime = false
    }

    var body: some View {
        NavigationPage {
            Form {
                Section {
                    TextField("Try tomorrow at 3pm or 30m", text: $phrase)
                        .accessibilityLabel("Enter a time")
                        .textInputAutocapitalization(.never)
                        .disableAutocorrection(true)
                        .focused($enteringTime)
                        .submitLabel(.done)
                        .onSubmit { enteringTime = false }
                        .onChange(of: phrase) { value in
                            model.send("timeInput", value, id: options.id)
                        }
                    if phrase.isEmpty {
                        ForEach(options.presets.indices, id: \.self) { index in
                            preset(options.presets[index])
                        }
                    }
                }
                Section {
                    DatePicker("When", selection: Binding(get: { resolved ?? date }, set: select),
                               in: Date.now..., displayedComponents: [.date, .hourAndMinute])
                    if options.canChoose {
                        Picker("Condition", selection: $ifNoReply) {
                            Text("If no reply").tag(true)
                            Text("Regardless").tag(false)
                        }.pickerStyle(.segmented)
                    }
                } footer: {
                    if let resolved {
                        let zone = TimeZone.current.abbreviation(for: resolved) ?? TimeZone.current.identifier
                        Text("\(resolved.formatted(date: .long, time: .shortened)) \(zone)")
                    } else if options.phrase == phrase {
                        Text("Enter a future date and time.")
                    }
                }
                Section {
                    Button(options.reminder ? "Set Reminder" : title) {
                        guard let resolved else { return }
                        model.send(ifNoReply ? "ifNoReply" : "regardless",
                                   String(Int(resolved.timeIntervalSince1970)), id: options.id)
                    }.disabled(resolved == nil)
                    if options.reminder && options.due != nil {
                        Button("Remove Reminder", role: .destructive) {
                            model.send("removeReminder", id: options.id)
                        }
                    }
                }
                if state.busy {
                    ProgressView()
                } else if let notice = state.notice?.nonempty {
                    Text(notice).font(.subheadline).foregroundStyle(.secondary)
                }
            }
            .navigationTitle(title).navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { model.send("back") }
                }
            }.disabled(state.busy)
        }
    }

    private func preset(_ option: Snapshot.Timing.Preset) -> some View {
        let target = Date(timeIntervalSince1970: option.due)
        let selected = Calendar.current.isDate(date, equalTo: target, toGranularity: .minute)
        let labels = ["30m": "In 30 minutes", "2h": "In 2 hours", "tomorrow": "Tomorrow", "next week": "Next week"]
        return Button { select(target) } label: {
            HStack(spacing: 8) {
                if let parts = option.title.range(of: " · ") {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(option.title[..<parts.lowerBound])
                        Text(option.title[parts.upperBound...]).lineLimit(1).truncationMode(.middle)
                            .font(.caption).foregroundStyle(.secondary)
                    }
                } else {
                    Text(labels[option.title] ?? option.title)
                }
                Spacer()
                Text(target, format: .dateTime.weekday().hour().minute())
                    .font(.subheadline).foregroundStyle(.secondary).layoutPriority(1)
                Image(systemName: "checkmark").foregroundStyle(.tint).opacity(selected ? 1 : 0)
            }.contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(selected ? .isSelected : [])
    }
}
