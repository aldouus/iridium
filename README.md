# Iridium

Iridium is a keyboard-driven Gmail client for macOS, iOS and the web. It opens a local demo mailbox before you connect Google. The demo cannot send mail.

The [feature map](.docs/feature-map.md) defines the rewrite. The [verification guide](.docs/verification.md) covers the tests and their limits.

[Desktop inbox](.docs/inbox.png) · [Conversation](.docs/reader.png) · [iPhone](.docs/iphone.png)

## Run the app

Install stable Rust and Xcode on macOS. The UI uses PP Neue Corp from the private `aldouus/www-fonts` repository. You need SSH access to this repository.

```sh
git submodule update --init fonts
cargo run --locked
```

Press `⌘ ?` for the [shortcut reference](.docs/superhuman/README.md). Press `⌘ K` or `Ctrl K` for commands. On a phone, tap **Command**.

| To | Press |
| --- | --- |
| Move between threads | `J` or `K` |
| Open a thread, then reply to all | `Enter` twice |
| Show or hide details for the selected message | `Shift H` |
| Select a thread or extend the selection | `X` or `Shift J/K` |
| Mark done, undo, or set a reminder | `E`, `Z`, or `H` |
| Search, label, or move | `/`, `L`, or `V` |
| Compose, reply, reply to all, or forward | `C`, `R`, `A`, or `F` |
| Attach files in a draft | `⌘ Shift U` |
| Open an attachment in a conversation | `⌘ O` |
| Keep an unfinished message locally, or resume one | `Escape` or `⌘ D` |
| Save a draft, send and archive, or schedule | `⌘ S`, `⌘ Enter`, or `⌘ Shift L` |
| Send immediately without an undo period | `⌘ Shift Z` |
| Open a separate draft or change its view | `Shift C` or `⌘ Shift P` |
| Open Calendar or Chat | `G C` or `G K` |
| Switch accounts | `Ctrl 1` through `Ctrl 9` |
| Open settings or switch appearance | `,` or `⌘ Shift L` |

Hover over a conversation to reveal its checkbox. Click the checkbox. Shift-click another row to select both conversations and all conversations between them. Press `Escape` to clear the selection.

Click the names in a message header to see full addresses and the local date and time. Click the timestamp to hide these details. On a phone, tap the carets. On desktop, hover over the header to reply to or forward that specific message.

## Mail links

The web app restores the account, submitted search and open conversation when you refresh. Use the browser's Back and Forward buttons to revisit these views.

| View | Example path |
| --- | --- |
| Conversation | `/sam@example.org/thread/1a284019c0a6cdc2` |
| Search results | `/sam@example.org/search/luma` |
| Selected result | `/sam@example.org/search/luma/thread/1a27c85016067373` |

Press `Ctrl /` to copy a private link to the conversation. The link requires access to the same mailbox. Browser history can contain the email address, search terms and conversation ID.

## Read a conversation

Press `Shift O` to expand all messages. Iridium hides quoted replies inside each message. Select **…** to show or hide the quoted text for that message.

## Preview a PDF

Select a PDF in a message or draft to open it in [Darkline](https://github.com/anomalyco/darkline). The viewer runs inside Iridium. Use the arrows to change pages. Select **Download** to save the file. Press Escape to return to the message or draft.

Iridium shows the first page on the attachment tile. It fetches Gmail PDFs up to 4 MiB for thumbnails when you read the message. Larger files load when you open them. Enter the password if the PDF requires one. Iridium does not save the password.

The demo message **Studio open house** includes a two-page PDF.

## Read HTML email

Iridium uses the HTML version when a message includes HTML and plain text. The reader preserves nested tables, buttons, inline links, and images. Images use the sender’s alignment or center by default. A message with a light background can keep that background in dark mode. The reader ignores scripts, remote stylesheets, and media queries.

If the reader cannot display the layout, it shows the text. Select **Links and attachments** to access additional links.

## External images

Iridium loads external images automatically in expanded messages and event covers. Images in hidden quotes wait until you reveal them. A unique image URL can tell the sender when you open a message.

Disable **Settings → Reading → Auto-load external images** to load images individually. This setting applies to all accounts on this device. Embedded images still appear.

## Read an invitation

Iridium shows a card above the original message for each event in an iCalendar invitation. Select **Show more** to read a long description. The right sidebar shows the local day and highlights the event. On narrow screens, select **View day**.

You can respond when the event matches an invitation on your primary Google calendar. A cancellation shows the original time for reference. Opening the message does not change your calendar. Press **⌘ O** to access the original calendar file.

**Send Later** and **Remind Me** also show the selected day in the sidebar. Your main calendar keeps its position.

## Connect Google

1. Enable the Gmail, Google Calendar and Google Chat APIs for your Google Cloud project.
2. Create a web OAuth client with the redirect URI `http://localhost:8081/v1/auth/google/callback`.
3. Set `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET` in the server environment or the root `.env` file.
4. Start the server with `cargo run --locked -p iridium-server`.
5. Select **Settings → Accounts → Connect Google** in the app.
6. Complete consent in your browser.
7. In the native app, paste the code from the browser.

The web app receives the code automatically. Server environment variables take precedence over the local file. Git ignores `.env`. The demo and tests need no credentials.

## Build for Apple platforms

The simulator build targets Apple silicon. The script prints the path to each bundle.

```sh
rustup target add aarch64-apple-ios-sim aarch64-apple-ios
scripts/apple macos release
scripts/apple sim
IRIDIUM_BACKEND=https://mail.example.org scripts/apple ios release
```

Use your server URL for a physical device. Sign the iOS bundle with your certificate and provisioning profile before installation. The script signs the macOS and simulator bundles locally.

## Send Later

Press `⌘ ⇧ L` while composing. Scheduled replies default to **If no reply**. Press `Tab` to switch to **Regardless**. New conversations have no thread to check.

Smart Send suggests a weekday time for each recipient with observed activity. It uses the hours of incoming messages and gives tracked opens twice the weight. Times use the device time zone. Iridium does not send addresses to a time zone service.

Open **Scheduled** with `G Q`. Select a message to preview its recipients, body and attachment names. Rescheduling changes the existing job. Editing stops the scheduled send before opening the composer. Schedule the edited message again to deliver it later.

Manual cancellation and replies that stop a delivery return the message to Iridium’s **Drafts** folder. Open a restored draft and select **Edit** to move it to the local composer. The server checks for replies before sending, even when the client is closed.

## Reminders

Press `H` to set a reminder. Iridium archives the conversation in Gmail. The default **If no reply** mode cancels the reminder when someone replies. Press `Tab` for **Regardless** to keep the reminder even after a reply.

When the reminder is due, the server inserts a private message from `reminder@iridium.invalid` into the Gmail thread. Only your mailbox receives it. Iridium shows a clock and the return time while keeping the original sender, preview and reply target. The Reminders folder lists pending and failed reminders.

## Build for the web

The script uses wasm-bindgen 0.2.129. It installs the CLI under `target/tools/` if your PATH lacks that version.

```sh
rustup target add wasm32-unknown-unknown
scripts/web
cargo run --locked -p iridium-server
```

Open [localhost on port 8081](http://localhost:8081/). The server serves `dist/` and the API on one origin. The service worker caches the static app for offline use.

Iridium sends external image URLs to your Iridium server. The server retrieves public HTTPS images without forwarding your credentials. The reader limits automatic downloads to four at a time. After 64 MiB in a conversation, you can load additional images individually.

For visible mail rows, Iridium requests favicons from Google through the image proxy. Google receives only the registered domain of the sender or the first recipient. The device stores up to 2,048 icons for 90 days and remembers missing icons for one day. The list shows an initial when an icon is unavailable.

## Workspace

The [Hex workspace](https://github.com/anomalyco/hex) informed the structure. The app started from [Rune hello](https://github.com/anomalyco/rune/tree/3c76441d696fe65c5c92b9a8dbdfbb5045c83730/examples/hello).

| Path | Responsibility |
| --- | --- |
| [src/](src/) | Rune app, mail model, device storage, Gmail transport and input |
| [crates/server/](crates/server/) | Axum service, OAuth, SQLite storage, events and delivery worker |
| [crates/types/](crates/types/) | Shared requests, responses and event types |
| [app/](app/), [ios/](ios/), [web/](web/) | Platform resources |
| [scripts/](scripts/) | Build and headless verification commands |

Gmail holds the original messages. Each device keeps a mailbox per account in SQLite or IndexedDB. The app queues edits locally and retries temporary failures. Check Gmail before you retry an uncertain delivery.

Google refresh tokens, reminders, snippets, preferences and tracking records live on the server. The server encrypts Google tokens and pending scheduled messages. Auto Drafts use server templates. The server has no inbox copy.

Use a new database and a new session. Iridium does not import Go databases or terminal settings. See the [server guide](crates/server/README.md) for configuration and the HTTP interface.
