# Require each scene's primary element to be visible, interactive and entirely on screen.
def visible($key):
  .viewport as [$width, $height] |
  any(.elements[];
    .key == $key and .opacity > 0 and .layerOpacity > 0 and (.inert | not)
    and (.rect as [$x, $y, $w, $h] |
      $x >= 0 and $y >= 0 and $w > 0 and $h > 0 and
      $x + $w <= $width + 0.01 and $y + $h <= $height + 0.01));

def monochrome:
  # Only attachment tiles use the warm paper color from the reference.
  all(.elements[] | select(.fill != null);
    (.fill[1:3] == .fill[3:5] and .fill[3:5] == .fill[5:7]) or
    ((.key // "" | startswith("file-")) and (.fill == "#f2f0ecff" or .fill == "#3a3937ff")));

(.viewport[0] < 600) as $phone |
{
  inbox: "row-0", dark: "row-0", reader: "letter-0", conversation: "letter-1",
  "message-header": "header-details-0",
  meeting: "message-0",
  contact: (if $phone then "row-0" else "contact-domain" end),
  inline: "inline-0-1",
  invitation: "invite-0-0-art", cancellation: "invite-0-0-art", html:"message-0", shipping:"message-0",
  compose: "body", reply: "body", draft: "body", selected: "bulk-Done", calendar: "today", event: "event-popover",
  attachments: "file-message-0-1", "attachments-dark": "file-message-0-1",
  recipients: "recipient-0",
  scheduled: "edit-scheduled",
  "compose-file": "file-draft-0", "compose-image": "file-draft-0",
  "attachment-preview": "preview-full",
  "pdf-preview": "preview-pdf-viewport",
  "pdf-tile": "pdf-thumbnail-file-message-0-0",
  splits: (if $phone then "calendar-tab" else "split-0" end), "split-settings": "dialog-SplitSettings",
  command: "dialog-Commands", folders: "mailbox-drawer", preferences: "dialog-Preferences",
  shortcuts: "dialog-Shortcuts", snippets: "dialog-Snippets", schedule: "dialog-Schedule",
  remind: "dialog-Remind", "remind-time": "dialog-Remind",
  search: "search-surface", "search-dark": "search-surface",
  accounts: "dialog-Accounts", settings: "settings-sidebar"
} as $primary |
.viewport == ($size | split("x") | map(tonumber)) and
.settle.ready == true and
.settle.timedOut == false and
.elements[0].path == "iridium" and
any(.elements[]; .path == "iridium/workspace") and
((["calendar","event","shipping","invitation","cancellation","remind","remind-time","schedule","scheduled"] | index($scene)) != null or monochrome) and
($primary[$scene] != null and visible($primary[$scene])) and
(if $scene == "inbox" then visible(if $phone then "bottom-Compose" else "context" end)
    and visible("favicon-placeholder-0") and visible("favicon-2")
 elif $scene == "conversation" then
    visible("letter-0") and visible("quoted-text-1") and
    ([.elements[] | select((.text // "") | contains("Could you send the details"))] | length == 1)
 elif $scene == "inline" then visible("quoted-text-0")
 elif $scene == "shipping" then
    visible("inline-0-0") and
    any(.elements[]; .text == "Track package") and
    all(.elements[] | select(.path | contains("/letter-0/")); ((.text // "") | contains("https://") | not))
 elif $scene == "remind-time" then
    visible("choice-0") and
    any(.elements[]; (.path | contains("/choice-0/")) and ((.text // "") | startswith("3:00 PM")))
 elif $scene == "settings" then
    any(.elements[]; .label == "Auto-load external images, On" and .role == "button")
 elif $scene == "splits" then
    [.elements[] | select(.path | contains("/inbox-tabs/")) | select(.role == "button") | .key] ==
    ["tab-Important", "calendar-tab", "split-0", "split-1", "tab-Other"]
 elif $scene == "split-settings" then
    visible("split-open-Important") and visible("split-calendar") and
    visible("split-edit-0") and visible("split-open-Other")
 elif $scene == "invitation" or $scene == "cancellation" then
    visible("invite-subject") and
    (if $phone then true else visible("agenda-date") and visible("agenda-invite") and visible("agenda-zone") end)
 elif $scene == "selected" then
    visible("select-0") and visible("select-4") and visible("clear") and
    any(.elements[]; .text == "4 selected") and
    ([.elements[] | select((.key // "" | startswith("checkbox-")) and (.fill | endswith("ff"))) | .key]
      == ["checkbox-0", "checkbox-1", "checkbox-2", "checkbox-3"])
 elif $scene == "search" or $scene == "search-dark" then
    (.elements[] | select(.key == "workspace").fill) as $background |
    any(.elements[]; .key == "search-surface" and .fill == $background) and visible("search-close")
 elif $scene == "attachments" or $scene == "attachments-dark" then
    visible("file-message-0-0") and visible("file-message-0-2")
 elif $scene == "compose-file" or $scene == "compose-image" then
    any(.elements[]; .key == "file-draft-0" and .rect[2:] == [154,103]) and
    any(.elements[]; .key == "remove-file-0" and .opacity == (if $phone then 1 else 0 end))
 elif $scene == "attachment-preview" then visible("preview-close") and visible("preview-download")
 elif $scene == "pdf-preview" then
    visible("preview-close") and visible("preview-download") and
    visible("pdf-pages") and visible("pdf-fit") and visible("pdf-next") and visible("pdf-zoom-in")
 elif $scene == "reply" and $phone then visible("bottom-Send")
 else true end)
