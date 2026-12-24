#if targetEnvironment(simulator)
import XCTest

@MainActor final class NativeTests: XCTestCase {
    let app = XCUIApplication(bundleIdentifier: "email.iridium.mail")
    override func setUp() async throws {
        continueAfterFailure = false
        if XCUIDevice.shared.orientation != .portrait { XCUIDevice.shared.orientation = .portrait }
        app.launchArguments = ["--demo", "--scene", "inbox", "-AppleLanguages", "(en)", "-AppleLocale", "en_US"]
        app.launch()
        XCTAssertTrue(partnership.waitForExistence(timeout: 8), "The sample inbox did not load.")
    }

    private var partnership: XCUIElement {
        app.buttons.containing(NSPredicate(format: "label CONTAINS[c] 'Partnership opportunity'")).firstMatch
    }

    func shot(_ name: String) {
        let item = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        item.name = name
        item.lifetime = .keepAlways
        add(item)
    }
    func tap(_ name: String) {
        let b = app.buttons[name].firstMatch
        XCTAssertTrue(b.waitForExistence(timeout: 4), "\(name) is missing\n\(app.debugDescription)")
        b.tap()
    }

    func testInboxKeyboard() {
        app.launchArguments = ["--demo", "--scene", "splits", "-AppleLanguages", "(en)"]
        app.launch()
        let important = app.buttons["Important inbox"]
        let calendar = app.buttons["Calendar inbox"]
        let custom = app.buttons["from:alex inbox"]
        let starred = app.buttons["Starred inbox"]
        let other = app.buttons["Other inbox"]
        XCTAssertTrue(important.waitForExistence(timeout: 5))
        XCTAssertTrue(important.isSelected)
        for tab in [calendar, custom, starred, other, important] {
            app.typeKey(.tab, modifierFlags: [])
            XCTAssertTrue(tab.wait(for: \.isSelected, toEqual: true, timeout: 3))
            XCTAssertTrue(tab.isHittable)
        }
        for tab in [other, starred, custom, calendar, important] {
            app.typeKey(.tab, modifierFlags: .shift)
            XCTAssertTrue(tab.wait(for: \.isSelected, toEqual: true, timeout: 3))
            XCTAssertTrue(tab.isHittable)
        }
    }

    func testInboxBar() {
        let important = app.buttons["Important inbox"]
        let other = app.buttons["Other inbox"]
        let mail = app.buttons["Mail"].firstMatch
        XCTAssertTrue(important.waitForExistence(timeout: 4), app.debugDescription)
        XCTAssertTrue(important.isSelected)
        XCTAssertFalse(app.segmentedControls["Inbox"].exists)
        XCTAssertGreaterThan(important.frame.minY, app.frame.height * 0.7)
        XCTAssertLessThanOrEqual(important.frame.maxY, mail.frame.minY)
        XCTAssertEqual(important.frame.midY, other.frame.midY, accuracy: 1)
        let position = important.frame
        partnership.swipeUp()
        XCTAssertEqual(important.frame, position)
        XCTAssertTrue(other.isHittable)
        other.tap()
        XCTAssertTrue(other.isSelected)
        XCTAssertFalse(important.isSelected)
        let digest = app.buttons.containing(NSPredicate(format: "label CONTAINS 'morning digest'")).firstMatch
        XCTAssertTrue(digest.waitForExistence(timeout: 4), app.debugDescription)
        shot("other-inbox")
        digest.tap()
        XCTAssertTrue(app.buttons["Reply"].waitForExistence(timeout: 4))
        drag(.init(dx: 0.005, dy: 0.45), .init(dx: 0.92, dy: 0.45))
        XCTAssertTrue(other.waitForExistence(timeout: 4))
        XCTAssertTrue(other.isSelected)
        tap("Calendar")
        XCTAssertTrue(app.buttons["Today"].waitForExistence(timeout: 4))
        XCTAssertFalse(other.exists)
        tap("Mail")
        XCTAssertTrue(other.waitForExistence(timeout: 4))
        XCTAssertTrue(other.isSelected)
        important.tap()
        XCTAssertTrue(partnership.waitForExistence(timeout: 4))
        XCTAssertTrue(important.isSelected)
    }

    func testLargeInboxTabsScrollIndependently() {
        app.launchArguments += ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
        app.launch()
        let important = app.buttons["Important inbox"]
        let other = app.buttons["Other inbox"]
        XCTAssertTrue(important.waitForExistence(timeout: 5))
        let start = partnership.frame
        let y = important.frame.midY / app.frame.height
        drag(.init(dx: 0.88, dy: y), .init(dx: 0.12, dy: y))
        XCTAssertTrue(other.isHittable, app.debugDescription)
        XCTAssertEqual(partnership.frame, start)
        other.tap()
        XCTAssertTrue(other.isSelected)
        shot("large-inbox-tabs")
        tap("Settings")
        XCTAssertTrue(app.navigationBars["Settings"].waitForExistence(timeout: 4))
        tap("Mail")
        XCTAssertTrue(other.waitForExistence(timeout: 4))
        XCTAssertTrue(other.isHittable)
        XCTAssertTrue(other.isSelected)
    }

    func testLastMessageClearsInboxBar() {
        let last = app.buttons.containing(NSPredicate(format: "label CONTAINS 'Workshop schedule'")).firstMatch
        let bar = app.buttons["Important inbox"]
        for _ in 0..<6 {
            app.swipeUp(velocity: .fast)
            if last.exists && last.frame.maxY <= bar.frame.minY { break }
        }
        XCTAssertTrue(last.isHittable)
        XCTAssertLessThanOrEqual(last.frame.maxY, bar.frame.minY)
        shot("bottom-of-inbox")
    }

    func testTabs() {
        tap("Calendar")
        XCTAssertTrue(app.buttons["Today"].waitForExistence(timeout: 5))
        shot("calendar")
        tap("Settings")
        XCTAssertTrue(app.navigationBars["Settings"].waitForExistence(timeout: 5))
        tap("Mail")
        tap("Mailboxes")
        shot("folders")
        tap("Starred")
        XCTAssertTrue(app.navigationBars["Starred"].waitForExistence(timeout: 4))
        XCTAssertFalse(app.buttons["Important inbox"].exists)
        tap("Compose")
        XCTAssertTrue(app.navigationBars["New Message"].waitForExistence(timeout: 5))
        shot("compose")
    }
    func testCompose() {
        tap("Compose")
        let field = app.textFields["To"]
        XCTAssertTrue(field.waitForExistence(timeout: 5))
        if app.buttons["Continue"].exists { app.buttons["Continue"].firstMatch.tap() }
        field.tap()
        field.typeText("alex")
        let person = app.buttons.containing(NSPredicate(format:"label CONTAINS[c] 'Alex Morgan'")).firstMatch
        XCTAssertTrue(person.waitForExistence(timeout: 5),app.debugDescription)
        shot("suggestions")
        person.tap()
        let accepted = XCTNSPredicateExpectation(predicate: NSPredicate(format:"value == 'alex.morgan@example.org'"), object: field)
        XCTAssertEqual(XCTWaiter.wait(for: [accepted], timeout: 5), .completed,app.debugDescription)
        tap("Cc/Bcc")
        XCTAssertTrue(app.textFields["Bcc"].waitForExistence(timeout: 3))
        let subject = app.textFields["Subject"]
        subject.tap()
        subject.typeText("Native test")
        let body = app.textViews["Message body"]
        body.tap()
        body.typeText("A test in the sample inbox.")
        shot("draft")
        tap("Close")
        tap("Save Draft")
        tap("Mailboxes")
        tap("Drafts")
        XCTAssertTrue(app.buttons.containing(NSPredicate(format:"label CONTAINS[c] 'Native test'")).firstMatch.waitForExistence(timeout: 5),app.debugDescription)
        shot("saved")
    }
    func testSearch() {
        tap("Search")
        let field = app.searchFields.firstMatch
        XCTAssertTrue(field.waitForExistence(timeout: 5))
        field.tap()
        field.typeText("partnership\n")
        XCTAssertTrue(partnership.waitForExistence(timeout: 4))
        shot("results")
        partnership.tap()
        XCTAssertTrue(app.buttons["Reply"].waitForExistence(timeout: 4))
        if #available(iOS 26, *) {
            drag(.init(dx: 0.27, dy: 0.5), .init(dx: 0.95, dy: 0.5))
        } else {
            tap("Back")
        }
        XCTAssertTrue(partnership.waitForExistence(timeout: 4))
        XCTAssertEqual(field.value as? String, "partnership")
    }
    func testReader() {
        partnership.tap()
        tap("Reply")
        let replyAll = app.buttons["Reply All"].firstMatch
        XCTAssertTrue(replyAll.waitForExistence(timeout: 4))
        XCTAssertTrue(replyAll.isHittable)
        XCTAssertFalse(app.keyboards.firstMatch.exists)
        shot("reader-menu")
        replyAll.tap()
        XCTAssertTrue(app.navigationBars["Reply"].waitForExistence(timeout: 5))
        shot("reply")
    }

    func testPDFSwipeOverText() {
        tap("Mailboxes")
        tap("Starred")
        let thread = app.buttons.containing(NSPredicate(format: "label CONTAINS 'Studio open house'")).firstMatch
        XCTAssertTrue(thread.waitForExistence(timeout: 5), app.debugDescription)
        thread.tap()
        tap("Visitor guide.pdf")
        let next = app.buttons["Next page"]
        let previous = app.buttons["Previous page"]
        XCTAssertTrue(next.waitForExistence(timeout: 6), app.debugDescription)
        XCTAssertFalse(previous.exists)
        shot("pdf-first-page")
        drag(.init(dx: 0.36, dy: 0.535), .init(dx: 0.36, dy: 0.145))
        shot("pdf-after-swipe")
        XCTAssertTrue(previous.waitForExistence(timeout: 3), app.debugDescription)
        XCTAssertFalse(next.exists)
        drag(.init(dx: 0.36, dy: 0.35), .init(dx: 0.36, dy: 0.77))
        XCTAssertTrue(next.waitForExistence(timeout: 3), app.debugDescription)
        XCTAssertFalse(previous.exists)
        let zoom = app.staticTexts["pdf-zoom"]
        XCTAssertTrue(zoom.exists)
        let before = zoom.label
        app.otherElements["preview-pdf-viewport"].pinch(withScale: 6, velocity: 4)
        shot("pdf-after-pinch")
        XCTAssertNotEqual(zoom.label, before, app.debugDescription)
        // A drag from the sheet header still dismisses the preview.
        drag(.init(dx: 0.5, dy: 0.105), .init(dx: 0.5, dy: 0.86))
        XCTAssertTrue(app.buttons["Reply"].waitForExistence(timeout: 4))
    }

    func testReaderControls() {
        partnership.tap()
        let comment = app.buttons["Add private comment"]
        XCTAssertTrue(comment.waitForExistence(timeout: 4), app.debugDescription)
        let reply = app.buttons["Compose reply all"]
        let dictate = app.buttons["Dictate reply all"]
        let archive = app.buttons["Archive"]
        XCTAssertGreaterThan(comment.frame.minY, app.frame.height * 0.65)
        XCTAssertEqual(reply.frame.midY, comment.frame.midY, accuracy: 1)
        XCTAssertEqual(dictate.frame.midY, reply.frame.midY, accuracy: 1)
        XCTAssertLessThan(reply.frame.maxY, archive.frame.minY)
        for item in ["Mark as Unread", "Remind Me", "Archive", "Star", "Navigate conversations"] {
            let button = app.buttons[item]
            XCTAssertTrue(button.isHittable, item)
            XCTAssertEqual(button.frame.midY, archive.frame.midY, accuracy: 1)
            XCTAssertGreaterThanOrEqual(button.frame.width, 44)
        }
        tap("Star")
        tap("Unstar")
        tap("Mark as Unread")
        tap("Mark as Read")
        // A touch on the message returns keyboard focus to the render surface.
        app.coordinate(withNormalizedOffset: .init(dx: 0.5, dy: 0.50)).tap()
        tap("Navigate conversations")
        let move = app.buttons["Next conversation"].firstMatch
        XCTAssertTrue(move.waitForExistence(timeout: 4))
        XCTAssertTrue(move.isHittable)
        XCTAssertFalse(app.keyboards.firstMatch.exists)
        move.tap()
        let next = app.navigationBars.buttons.containing(NSPredicate(format: "label CONTAINS 'Ksenia Park'")).firstMatch
        XCTAssertTrue(next.waitForExistence(timeout: 4), app.debugDescription)
        tap("Navigate conversations")
        tap("Previous conversation")
        let first = app.navigationBars.buttons.containing(NSPredicate(format: "label CONTAINS 'Alex Morgan'")).firstMatch
        XCTAssertTrue(first.waitForExistence(timeout: 4), app.debugDescription)
        first.tap()
        shot("reader-details")
        tap("Compose reply all")
        XCTAssertTrue(app.navigationBars["Reply"].waitForExistence(timeout: 5))
    }

    func testReaderCommentAndDictation() {
        partnership.tap()
        tap("Add private comment")
        let field = app.alerts.textFields.firstMatch
        XCTAssertTrue(field.waitForExistence(timeout: 4))
        field.tap()
        field.typeText("Check the schedule.")
        tap("Add comment")
        XCTAssertTrue(app.buttons["Archive"].isHittable)
        shot("reader-comment")
        tap("Dictate reply all")
        XCTAssertTrue(app.navigationBars["Reply"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.textViews["Message body"].waitForExistence(timeout: 4))
        XCTAssertTrue(app.staticTexts["Tap the microphone on your keyboard to dictate your reply."].exists)
        shot("reader-dictate")
    }

    func testReaderThreadAndUndo() {
        let thread = app.buttons.containing(NSPredicate(format: "label CONTAINS 'Studio visit'")).firstMatch
        if !thread.isHittable {
            drag(.init(dx: 0.5, dy: 0.65), .init(dx: 0.5, dy: 0.36))
        }
        XCTAssertTrue(thread.isHittable)
        thread.tap()
        tap("Expand message from Me")
        let first = app.buttons["Show message details, Me"]
        let second = app.buttons["Show message details, Alex Morgan"]
        XCTAssertTrue(first.waitForExistence(timeout: 4))
        XCTAssertTrue(second.isHittable)
        XCTAssertEqual(first.frame.minX, 20, accuracy: 1)
        XCTAssertEqual(first.frame.minX, second.frame.minX, accuracy: 1)
        XCTAssertLessThan(first.frame.maxY, second.frame.minY)
        XCTAssertEqual(app.buttons.matching(identifier: "Message actions").count, 2)
        XCTAssertEqual(app.buttons.matching(identifier: "Compose reply all").count, 1)
        shot("reader-thread")
        tap("Archive")
        XCTAssertTrue(app.buttons["Undo"].waitForExistence(timeout: 4))
        XCTAssertFalse(thread.exists)
        app.buttons["Undo"].tap()
        XCTAssertTrue(thread.waitForExistence(timeout: 4))
    }

    func testMessageActions() {
        partnership.tap()
        tap("Message actions")
        tap("Forward")
        XCTAssertTrue(app.textViews["Message body"].waitForExistence(timeout: 4))
        let text = app.textViews["Message body"].value as? String
        XCTAssertTrue(text?.contains("Forwarded message") == true)
    }

    func testReaderRichMessage() {
        app.launchArguments = ["--demo", "--scene", "shipping", "-AppleLanguages", "(en)"]
        app.launch()
        let reply = app.buttons["Compose reply all"]
        XCTAssertTrue(reply.waitForExistence(timeout: 5))
        let footer = app.descendants(matching: .any).matching(
            NSPredicate(format: "label CONTAINS 'Privacy Notice'")
        ).firstMatch
        func checkFooter(_ name: String) {
            let start = reply.frame
            let middle = app.coordinate(withNormalizedOffset: .init(dx: 0.5, dy: 0.7))
            let top = app.coordinate(withNormalizedOffset: .init(dx: 0.5, dy: 0.24))
            for _ in 0..<3 {
                middle.press(forDuration: 0.05, thenDragTo: top, withVelocity: .fast, thenHoldForDuration: 0)
                if footer.waitForExistence(timeout: 1), footer.frame.maxY < start.minY { break }
            }
            shot(name)
            XCTAssertEqual(start, reply.frame)
            XCTAssertTrue(footer.exists, app.debugDescription)
            XCTAssertLessThan(footer.frame.maxY, reply.frame.minY)
            XCTAssertGreaterThan(footer.frame.minY, app.navigationBars.firstMatch.frame.maxY)
        }
        shot("reader-rich")
        checkFooter("reader-rich-end")
        let device = XCUIDevice.shared
        defer { device.orientation = .portrait }
        device.orientation = .landscapeLeft
        XCTAssertGreaterThan(app.frame.width, app.frame.height)
        XCTAssertTrue(reply.isHittable)
        XCTAssertTrue(app.buttons["Navigate conversations"].isHittable)
        XCTAssertEqual(reply.frame.midY, app.buttons["Archive"].frame.midY, accuracy: 1)
        checkFooter("reader-landscape")
    }

    private func drag(_ start: CGVector, _ finish: CGVector) {
        let handle = app.coordinate(withNormalizedOffset: start)
        handle.press(forDuration: 0.1, thenDragTo: app.coordinate(withNormalizedOffset: finish),
                     withVelocity: .slow, thenHoldForDuration: 0.35)
    }

    func testInteractiveReader() {
        partnership.tap()
        XCTAssertTrue(app.buttons["Reply"].waitForExistence(timeout: 4))
        shot("reader")
        drag(.init(dx: 0.005, dy: 0.45), .init(dx: 0.18, dy: 0.45))
        XCTAssertTrue(app.buttons["Reply"].isHittable)
        drag(.init(dx: 0.005, dy: 0.45), .init(dx: 0.92, dy: 0.45))
        XCTAssertTrue(partnership.waitForExistence(timeout: 4), app.debugDescription)
        partnership.tap()
        tap("Back")
        XCTAssertTrue(partnership.waitForExistence(timeout: 4))
    }

    private func dismissSheet(_ title: String, revealing element: XCUIElement) {
        let bar = app.navigationBars[title].firstMatch
        XCTAssertTrue(bar.waitForExistence(timeout: 4))
        // A short swipe inside a 44-point navigation bar can leave the sheet
        // in place. UIKit can still expose elements behind it to XCTest.
        let handle = bar.coordinate(withNormalizedOffset: .init(dx: 0.5, dy: 0.5))
        handle.press(forDuration: 0.1, thenDragTo: app.coordinate(withNormalizedOffset: .init(dx: 0.5, dy: 0.88)))
        let visible = XCTNSPredicateExpectation(predicate: NSPredicate(format: "hittable == true"), object: element)
        XCTAssertEqual(XCTWaiter.wait(for: [visible], timeout: 4), .completed, app.debugDescription)
        XCTAssertFalse(bar.exists)
    }

    func testMailboxAccountSheet() {
        tap("Mailboxes")
        let account = app.buttons.containing(NSPredicate(format: "label CONTAINS 'Sample Mailbox'")).firstMatch
        XCTAssertTrue(account.waitForExistence(timeout: 4))
        account.tap()
        dismissSheet("Accounts", revealing: partnership)
        shot("after-accounts")
        partnership.tap()
        tap("Archive")
        tap("Undo")
        XCTAssertTrue(partnership.waitForExistence(timeout: 4))
    }

    func testSwipeDownSavesDraft() {
        tap("Compose")
        let field = app.textFields["Subject"]
        XCTAssertTrue(field.waitForExistence(timeout: 4))
        if app.buttons["Continue"].exists { app.buttons["Continue"].firstMatch.tap() }
        field.tap()
        field.typeText("Keep this draft")
        let bar = app.navigationBars["New Message"]
        let grab = bar.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
        grab.press(forDuration: 0.1, thenDragTo: grab.withOffset(.init(dx: 0, dy: 74)),
                   withVelocity: .slow, thenHoldForDuration: 0.35)
        XCTAssertEqual(field.value as? String, "Keep this draft")
        dismissSheet("New Message", revealing: partnership)
        tap("Mailboxes")
        tap("Drafts")
        XCTAssertTrue(app.buttons["On this device (1)"].waitForExistence(timeout: 4), app.debugDescription)
    }

    func testInteractiveSheetsOnReply() {
        partnership.tap()
        tap("Reply")
        tap("Reply All")
        tap("More")
        tap("Send Later")
        dismissSheet("Send Later", revealing: app.buttons["More"])
        dismissSheet("Reply", revealing: app.buttons["Reply"])
        tap("Back")
        XCTAssertTrue(partnership.waitForExistence(timeout: 4))
    }

    func testCalendarDaySwipes() {
        tap("Calendar")
        let calendar = Calendar.current
        let sunday = calendar.date(byAdding: .day, value: 1 - calendar.component(.weekday, from: .now), to: .now)!
        let saturday = calendar.date(byAdding: .day, value: -1, to: sunday)!
        let sundayLabel = sunday.formatted(date: .complete, time: .omitted)
        let saturdayLabel = saturday.formatted(date: .complete, time: .omitted)
        tap(sundayLabel)
        drag(.init(dx: 0.2, dy: 0.63), .init(dx: 0.91, dy: 0.63))
        XCTAssertTrue(app.buttons[saturdayLabel].waitForExistence(timeout: 4), app.debugDescription)
        XCTAssertTrue(app.buttons[saturdayLabel].isSelected)
        drag(.init(dx: 0.8, dy: 0.63), .init(dx: 0.12, dy: 0.63))
        XCTAssertTrue(app.buttons[sundayLabel].waitForExistence(timeout: 4))
        XCTAssertTrue(app.buttons[sundayLabel].isSelected)
        drag(.init(dx: 0.7, dy: 0.76), .init(dx: 0.7, dy: 0.38))
        XCTAssertTrue(app.buttons[sundayLabel].isSelected)
    }
    func testCalendar() {
        tap("Calendar")
        // Next week's sample invitation stays in view regardless of the local time.
        tap("Next Week")
        let calendar = Calendar.current
        let monday = calendar.date(byAdding: .day, value: 9 - calendar.component(.weekday, from: .now), to: .now)!
        tap(monday.formatted(date: .complete, time: .omitted))
        let event = app.buttons.containing(NSPredicate(format:"label CONTAINS[c] 'Onboarding'")).firstMatch
        XCTAssertTrue(event.waitForExistence(timeout: 4),app.debugDescription)
        event.tap()
        XCTAssertTrue(app.navigationBars["Event"].waitForExistence(timeout: 5))
        tap("Yes")
        XCTAssertTrue(app.buttons["Yes"].firstMatch.isSelected)
        shot("rsvp")
        tap("Close")
        tap("Today")
        let today = Date.now.formatted(date: .complete, time: .omitted)
        XCTAssertTrue(app.buttons[today].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons[today].isSelected)
    }

    func testSelectionAndUndo() {
        tap("Mail Options")
        tap("Select All")
        XCTAssertTrue(app.buttons["Selection Actions"].waitForExistence(timeout: 5))
        shot("selection")
        tap("Archive")
        tap("Undo")
        XCTAssertTrue(partnership.waitForExistence(timeout: 5))
    }

    func testReminderPhrase() {
        partnership.tap()
        tap("Remind Me")
        let field = app.textFields["Enter a time"]
        XCTAssertTrue(field.waitForExistence(timeout: 4))
        field.tap()
        field.typeText("tomorrow at ")
        XCTAssertTrue(app.staticTexts["Enter a future date and time."].waitForExistence(timeout: 4))
        XCTAssertFalse(app.buttons["Set Reminder"].isEnabled)
        field.typeText("3pm\n")
        let preview = app.staticTexts.containing(NSPredicate(format: "label CONTAINS '3:00'")).firstMatch
        XCTAssertTrue(preview.waitForExistence(timeout: 4), app.debugDescription)
        XCTAssertTrue(app.buttons["Set Reminder"].isEnabled)
        shot("reminder-phrase")
        tap("Set Reminder")
        XCTAssertTrue(app.buttons["Mail"].waitForExistence(timeout: 5))
        XCTAssertFalse(partnership.exists)
    }

    func testScheduleAndReminder() {
        partnership.tap()
        tap("Remind Me")
        XCTAssertTrue(app.navigationBars["Remind Me"].waitForExistence(timeout: 4))
        tap("Regardless")
        XCTAssertTrue(app.buttons["Regardless"].isSelected)
        shot("reminder")
        tap("Cancel")
        tap("Reply")
        tap("Reply All")
        XCTAssertTrue(app.navigationBars["Reply"].waitForExistence(timeout: 5))
        tap("More")
        tap("Send Later")
        XCTAssertTrue(app.navigationBars["Send Later"].waitForExistence(timeout: 4))
        XCTAssertTrue(app.buttons["If no reply"].isSelected)
        let tomorrow = app.buttons.containing(NSPredicate(format: "label CONTAINS 'Tomorrow'")).firstMatch
        tomorrow.tap()
        XCTAssertTrue(tomorrow.isSelected)
        shot("sendlater")
        tap("Cancel")
        XCTAssertTrue(app.navigationBars["Reply"].waitForExistence(timeout: 4))
    }

    func testAccounts() {
        tap("Settings")
        let sample = app.buttons.containing(NSPredicate(format: "label CONTAINS 'Sample Mailbox'")).firstMatch
        XCTAssertTrue(sample.waitForExistence(timeout: 4))
        sample.tap()
        XCTAssertTrue(app.navigationBars["Accounts"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["Sign in with Google"].exists)
        XCTAssertFalse(app.secureTextFields["One-time code"].exists)
        tap("Close")
        XCTAssertTrue(app.navigationBars["Settings"].waitForExistence(timeout: 4))
    }

}
#endif
