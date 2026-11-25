---
read_when:
  - changing channel notification preferences or mention delivery
  - changing the unread count in a browser tab's title, favicon, or app icon
---

# Channel notifications

Each channel member can choose one notification preference:

- `all` delivers alerts for every message and is the compatibility default.
- `mentions` delivers alerts only when the event's `mentioned_user_ids` includes the member.
- `muted` suppresses alerts.

The preference applies to Pushover, [web push](push-notifications.md), and browser or
desktop realtime alerts. Direct-message notifications are unchanged.

## Unread count in the browser

In a browser, the app shows the unread count the desktop app puts on its dock icon:

- The tab title reads `(3) ClickClack`, capped at `99+`, and the favicon gains a red dot.
- An installed app's icon gets the count through the Badging API (`navigator.setAppBadge`), where the
  browser and platform draw one.
- A message that reaches the open conversation while the page is hidden is marked read on arrival, so
  it adds one to the count until the page is shown again.
- With no app window open, the service worker marks the app icon with a dot when a push arrives; the
  app replaces it with the real count when it opens.

The count is the sidebar's: every channel and direct message, muted channels included.

## Endpoints

```http
GET   /api/channels/{channel_id}/notification-settings
PATCH /api/channels/{channel_id}/notification-settings
```

The PATCH body is `{ "preference": "all" | "mentions" | "muted" }`. Both endpoints require
membership in the channel's workspace.

Message events expose `mentioned_user_ids` as a top-level array. Clients use that durable event
metadata when applying `mentions` mode, including for messages received while another channel is
selected.
