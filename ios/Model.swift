import Foundation
import SwiftUI

enum Destination: String, Hashable {
    case mail, calendar, settings, search
}

struct Snapshot: Decodable {
    let page, theme, email, route: String
    let sample, busy, hasReader: Bool
    let name, photo, notice, error: String?
    let undo, reply, attaching: Bool?
    let pdfBounds: CGRect?
    let reader: Reader?
    let editorID: String?
    let draft: Draft?
    let mail: Mailbox?
    let calendar: Agenda?
    let settings: [Preference]?
    let accounts: [Account]?
    let timing: Timing?
    let query: String?
    let contacts: [[String]]?
    let recent: [String]?

    var hasPanel: Bool { page == "panel" || accounts != nil || timing != nil }
    var usesSurface: Bool { page == "reader" || page == "panel" || page == "compose" && draft == nil }

    struct Account: Decodable, Identifiable {
        let email, name: String
        var id: String { email }
    }

    struct Timing: Decodable {
        let id: String
        let presets: [Preset]
        let phrase: String
        let due, parsed: TimeInterval?
        let reminder, canChoose, ifNoReply: Bool

        struct Preset: Decodable {
            let title: String
            let due: TimeInterval
        }
    }

    struct Reader: Decodable, Equatable {
        let id, name, address: String
        let starred, unread, unsubscribe, restore, previous, next: Bool
        let menu: String?
    }

    struct Draft: Decodable {
        let id, from, to, cc, bcc, subject, body: String
        let revision, cursor, pending: Int
        let aliases, files: [String]
        let tracking, checkSpelling, autocorrect: Bool
        let field: String?
        let suggestions: [[String]]
    }
}

struct Mailbox: Decodable {
    let folder, title, filter: String
    let localDrafts: Int
    let more, failed: Bool
    let splits: [Split]
    let folders: [Folder]
    let rows: [Conversation]
    let icons: [String: Icon]
    let extra: [Extra]

    struct Split: Decodable, Identifiable {
        let id, name: String
        let count: Int
        let active: Bool
    }

    struct Folder: Decodable, Identifiable {
        let index, depth: Int
        let name: String
        let active, divider: Bool
        var id: Int { index }
    }

    struct Conversation: Decodable, Identifiable {
        let id, sender, subject, preview, domain: String
        let date: TimeInterval
        let unread, starred, files, selected, draft, sent: Bool
        let count: Int
        var displayName: String {
            if draft { return sender.isEmpty ? "Draft" : "Draft to \(sender)" }
            if sent { return sender.isEmpty ? "Sent" : "To \(sender)" }
            return sender.nonempty ?? "Unknown Sender"
        }
    }

    struct Extra: Decodable, Identifiable {
        let id, title, detail, action: String
        let date: TimeInterval
    }

    struct Icon: Decodable {
        let tone: String
        let pixels: Data
        let width, height: Int
        var image: UIImage? {
            guard let provider = CGDataProvider(data: pixels as CFData),
                  let image = CGImage(width: width, height: height, bitsPerComponent: 8,
                    bitsPerPixel: 32, bytesPerRow: width * 4, space: CGColorSpaceCreateDeviceRGB(),
                    bitmapInfo: CGBitmapInfo(rawValue: CGImageAlphaInfo.premultipliedLast.rawValue),
                    provider: provider, decode: nil, shouldInterpolate: true, intent: .defaultIntent)
            else { return nil }
            return UIImage(cgImage: image)
        }
    }
}

struct Preference: Decodable, Identifiable {
    let group, title, hint, kind: String
    var id: String { title }
}

struct Agenda: Decodable {
    let week: TimeInterval
    let pending: String?
    let events: [Event]

    struct Event: Decodable, Identifiable {
        let id, color, description, meeting, title, place, url: String
        let start, end: TimeInterval
        let all_day: Bool
        let guests: [Guest]

        struct Guest: Decodable {
            let name, email, response: String
            let organizer, optional, me: Bool
        }
    }
}

@MainActor
final class MailModel: ObservableObject {
    @Published private(set) var state: Snapshot?
    @Published private(set) var tab = Destination.mail
    private(set) var profile: UIImage?
    private var encodedPhoto: String?
    var dispatch: ((Data) -> Void)?

    func receive(_ snapshot: Snapshot, destination: Destination) {
        if encodedPhoto != snapshot.photo {
            encodedPhoto = snapshot.photo
            profile = nil
            if let photo = snapshot.photo {
                var base64 = photo.replacingOccurrences(of: "-", with: "+")
                    .replacingOccurrences(of: "_", with: "/")
                base64 += String(repeating: "=", count: (4 - base64.count % 4) % 4)
                if let data = Data(base64Encoded: base64) { profile = UIImage(data: data) }
            }
        }
        state = snapshot
        if tab != destination { tab = destination }
    }

    func send(_ action: String, _ value: String = "", id: String = "", reader: String = "") {
        let request = ["action": action, "value": value, "id": id, "reader": reader]
        guard let data = try? JSONEncoder().encode(request) else { return }
        dispatch?(data)
    }

    func edit(_ action: String, id: String, revision: Int, field: String = "",
              value: String = "", cursor: Int = 0) {
        let request: [String: Any] = ["action": action, "id": id, "revision": revision,
                                      "field": field, "value": value, "cursor": cursor]
        guard let data = try? JSONSerialization.data(withJSONObject: request) else { return }
        dispatch?(data)
    }

    func select(_ destination: Destination) {
        guard destination != tab else { return }
        tab = destination
        send("tab", destination.rawValue)
    }

    func refresh() async {
        send("refresh")
        // Give the mail core a frame to start the sync before testing its status.
        try? await Task.sleep(nanoseconds: 250_000_000)
        while state?.busy == true && !Task.isCancelled {
            try? await Task.sleep(nanoseconds: 150_000_000)
        }
    }
}
