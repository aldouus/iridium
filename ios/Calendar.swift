import SwiftUI

private extension Agenda.Event {
    var begins: Date { Date(timeIntervalSince1970: start) }
    var ends: Date { Date(timeIntervalSince1970: end) }
    var tint: Color {
        guard color.count == 7, color.first == "#", let rgb = Int(color.dropFirst(), radix: 16) else {
            return .accentColor
        }
        return Color(red: Double(rgb >> 16) / 255, green: Double(rgb >> 8 & 255) / 255,
                     blue: Double(rgb & 255) / 255)
    }
    var time: String {
        if all_day { return "All day" }
        return begins.formatted(date: .omitted, time: .shortened) + " – " +
            ends.formatted(date: .omitted, time: .shortened)
    }
}

struct CalendarView: View {
    @EnvironmentObject private var model: MailModel
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var selected = Calendar.current.component(.weekday, from: Date()) - 1
    @State private var boundary: Date?

    var body: some View {
        NavigationPage {
            Group {
                if let agenda = model.state?.calendar {
                    let week = Date(timeIntervalSince1970: agenda.week)
                    // Include the adjacent Saturday and Sunday so a single
                    // continuous swipe works at either edge of the week.
                    let pages = (-1...7).compactMap { Calendar.current.date(byAdding: .day, value: $0, to: week) }
                    let days = Array(pages.dropFirst().dropLast())
                    let date = boundary ?? days[selected]
                    VStack(spacing: 0) {
                        weekPicker(days)
                        TabView(selection: Binding(get: { date }, set: { target in
                            guard boundary == nil else { return }
                            selected = Calendar.current.component(.weekday, from: target) - 1
                            if !days.contains(target) {
                                boundary = target
                                model.send("week", target < week ? "prev" : "next")
                            }
                        })) {
                            ForEach(pages, id: \.self) { day in
                                dayPage(day, agenda).tag(day).accessibilityHidden(day != date)
                            }
                        }.tabViewStyle(.page(indexDisplayMode: .never)).id(week)
                    }
                    .onChange(of: week) { _ in boundary = nil }
                    .navigationTitle(date.formatted(.dateTime.month(.wide).year()))
                } else { ProgressView() }
            }
            .toolbar {
                ToolbarItem(placement: .navigationBarLeading) {
                    Button("Today") {
                        selected = Calendar.current.component(.weekday, from: Date()) - 1
                        model.send("week", "today")
                    }
                }
                ToolbarItemGroup(placement: .navigationBarTrailing) {
                    Button { model.send("week", "prev") } label: { Label("Previous Week", systemImage: "chevron.left") }
                    Button { model.send("week", "next") } label: { Label("Next Week", systemImage: "chevron.right") }
                }
            }
        }
    }

    @ViewBuilder private func dayPage(_ date: Date, _ agenda: Agenda) -> some View {
        if let interval = Calendar.current.dateInterval(of: .day, for: date) {
            let events = agenda.events.filter { $0.begins < interval.end && $0.ends > interval.start }
                .sorted { $0.begins < $1.begins }
            VStack(spacing: 0) {
                HStack {
                    Text(date, format: .dateTime.weekday(.wide).month(.wide).day())
                        .font(.subheadline.weight(.medium))
                    Spacer()
                    Text(TimeZone.current.abbreviation(for: date) ?? TimeZone.current.identifier)
                        .font(.caption).foregroundStyle(.secondary)
                }.padding(.horizontal, 20).padding(.vertical, 10)
                ForEach(events.filter(\.all_day)) { event in
                    EventButton(event: event, compact: true)
                        .padding(.horizontal, 16).padding(.bottom, 6)
                }
                Divider()
                DayTimeline(interval: interval, events: events.filter { !$0.all_day })
            }
        }
    }

    private func weekPicker(_ days: [Date]) -> some View {
        HStack(spacing: 0) {
            ForEach(days.indices, id: \.self) { index in
                let date = days[index]
                let active = index == selected
                Button {
                    withAnimation(reduceMotion ? nil : .easeInOut(duration: 0.25)) { selected = index }
                } label: {
                    VStack(spacing: 6) {
                        Text(date, format: .dateTime.weekday(.narrow))
                            .font(.caption).foregroundStyle(.secondary)
                        Text(date, format: .dateTime.day())
                            .font(.body.weight(.medium))
                            .lineLimit(1).minimumScaleFactor(0.35)
                            .padding(.horizontal, 4)
                            .foregroundColor(active ? Color.iridiumBackground
                                : Calendar.current.isDateInToday(date) ? .accentColor : .iridiumInk)
                            .frame(width: 36, height: 36)
                            .background(active ? Color.iridiumInk : .clear, in: Circle())
                    }.frame(maxWidth: .infinity).contentShape(Rectangle())
                }.buttonStyle(.plain)
                    .accessibilityLabel(date.formatted(date: .complete, time: .omitted))
                    .accessibilityAddTraits(active ? .isSelected : [])
            }
        }.padding(.horizontal, 12).padding(.top, 6)
    }
}

private struct DayTimeline: View {
    let interval: DateInterval
    let events: [Agenda.Event]
    @ScaledMetric private var hour: CGFloat = 64
    private var hours: Int { Int(ceil(interval.duration / 3600)) }
    private var gutter: CGFloat { max(66, hour * 0.85) }

    // Count real hours since local midnight, including both occurrences of a
    // repeated hour. Use the same scale for appointments and the current time.
    private func y(_ date: Date) -> CGFloat {
        max(0, min(interval.duration, date.timeIntervalSince(interval.start))) / 3600 * hour
    }

    private struct Slot: Identifiable {
        let event: Agenda.Event
        let start, end: CGFloat
        let lane: Int
        var count: Int = 1
        var id: String { event.id }
    }

    private var slots: [Slot] {
        var result = [Slot]()
        var ends = [CGFloat]()
        var first = 0
        for event in events {
            let start = y(event.begins)
            let end = max(start + 26, y(event.ends))
            if ends.allSatisfy({ $0 <= start }) {
                first = result.count
                ends.removeAll()
            }
            let lane = ends.firstIndex { $0 <= start } ?? ends.count
            if lane == ends.count { ends.append(end) } else { ends[lane] = end }
            result.append(Slot(event: event, start: start, end: end, lane: lane))
            for i in first..<result.count { result[i].count = ends.count }
        }
        return result
    }

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                ZStack(alignment: .topLeading) {
                    VStack(spacing: 0) {
                        ForEach(0..<hours, id: \.self) { index in
                            HStack(spacing: 8) {
                                Text(interval.start.addingTimeInterval(Double(index) * 3600),
                                     format: .dateTime.hour())
                                    .font(.caption).foregroundStyle(.secondary)
                                    .frame(width: gutter - 8, alignment: .trailing)
                                Rectangle().fill(Color(uiColor: .separator)).frame(height: 0.5)
                            }
                            .frame(height: hour / 2)
                            .frame(height: hour, alignment: .top).id(index)
                        }
                    }
                    GeometryReader { bounds in
                        ForEach(slots) { slot in
                            let width = max(1, (bounds.size.width - gutter - 12) / CGFloat(slot.count))
                            let height = slot.end - slot.start - 2
                            EventButton(event: slot.event, compact: height < 46)
                                .frame(width: max(1, width - 2), height: height)
                                .offset(x: gutter + CGFloat(slot.lane) * width, y: slot.start)
                        }
                        if interval.contains(Date()) {
                            TimelineView(.everyMinute) { context in
                                HStack(spacing: 0) {
                                    Circle().frame(width: 8, height: 8)
                                    Rectangle().frame(height: 1.5)
                                }.foregroundStyle(Color.red).padding(.leading, gutter - 4)
                                    .offset(y: y(context.date) - 4)
                            }.allowsHitTesting(false)
                        }
                    }.offset(y: hour / 4)
                }.padding(.bottom, hour / 4 + 26)
            }
            .onAppear {
                let focus = interval.contains(Date()) ? y(.now) / hour : events.first.map { y($0.begins) / hour } ?? 9
                proxy.scrollTo(max(0, Int(focus) - 2), anchor: .top)
            }
        }
    }
}

private struct EventButton: View {
    let event: Agenda.Event
    let compact: Bool
    @State private var open = false

    var body: some View {
        Button { open = true } label: {
            HStack(spacing: 8) {
                RoundedRectangle(cornerRadius: 2).fill(event.tint).frame(width: 3)
                VStack(alignment: .leading, spacing: 2) {
                    Text(event.title.nonempty ?? "(No title)").font(.subheadline.weight(.semibold)).lineLimit(1)
                    if !compact { Text(event.time).font(.caption).foregroundStyle(.secondary).lineLimit(1) }
                }
                Spacer(minLength: 0)
            }.padding(.horizontal, 6).padding(.vertical, compact ? 3 : 6)
                .frame(maxWidth: .infinity, maxHeight: event.all_day ? 30 : .infinity, alignment: .topLeading)
                .background(event.tint.opacity(0.18), in: RoundedRectangle(cornerRadius: 7))
                .clipped()
        }.buttonStyle(.plain)
            .popover(isPresented: $open) { EventDetails(event: event).frame(idealWidth: 400, idealHeight: 540) }
    }
}

private struct EventDetails: View {
    let event: Agenda.Event
    @EnvironmentObject private var model: MailModel
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationPage {
            List {
                Section {
                    Label {
                        Text(event.title.nonempty ?? "(No title)").font(.title2.weight(.semibold))
                    } icon: { Circle().fill(event.tint).frame(width: 12, height: 12) }
                    Label {
                        VStack(alignment: .leading, spacing: 4) {
                            Text(event.begins, format: .dateTime.weekday(.wide).month(.wide).day().year())
                            Text(event.time).foregroundStyle(.secondary)
                        }
                    } icon: { Image(systemName: "clock") }
                    if !event.place.isEmpty { Label(event.place, systemImage: "mappin.and.ellipse") }
                    if let link = URL(string: event.meeting), link.scheme?.lowercased() == "https", link.host != nil {
                        Link(destination: link) { Label("Join Meeting", systemImage: "video.fill") }
                    }
                }
                if let me = event.guests.first(where: { $0.me && !$0.organizer && !$0.email.isEmpty }), !event.id.isEmpty {
                    Section("RSVP") {
                        HStack {
                            response("Yes", "accepted", me.response)
                            response("Maybe", "tentative", me.response)
                            response("No", "declined", me.response)
                        }.disabled(model.state?.calendar?.pending != nil)
                    }
                }
                if !event.guests.isEmpty {
                    Section("Guests") {
                        ForEach(event.guests.indices, id: \.self) { i in
                            let guest = event.guests[i]
                            HStack {
                                Image(systemName: guest.response == "accepted" ? "checkmark.circle.fill" : "person.circle")
                                    .foregroundColor(guest.response == "accepted" ? .green : .secondary)
                                Text(guest.name.nonempty ?? guest.email)
                                Spacer()
                                if guest.organizer || guest.optional {
                                    Text(guest.organizer ? "Organizer" : "Optional").font(.caption).foregroundStyle(.secondary)
                                }
                            }
                        }
                    }
                }
                if !event.description.isEmpty {
                    Section("Notes") { Text(event.description).textSelection(.enabled) }
                }
                if let url = URL(string: event.url), url.scheme?.lowercased() == "https", url.host != nil {
                    Link("Open in Google Calendar", destination: url)
                }
            }
            .navigationTitle("Event").navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button { dismiss() } label: { Label("Close", systemImage: "xmark") }
                }
            }
        }
    }

    private func response(_ title: String, _ value: String, _ current: String) -> some View {
        Button { model.send("rsvp", value, id: event.id) } label: {
            HStack(spacing: 4) {
                if current == value { Image(systemName: "checkmark") }
                Text(title)
            }.frame(maxWidth: .infinity)
        }.buttonStyle(.bordered)
            .accessibilityAddTraits(current == value ? .isSelected : [])
    }
}
