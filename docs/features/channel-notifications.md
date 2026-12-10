---
read_when:
  - changing channel notification preferences or mention delivery
  - changing the unread count in a browser tab's title, favicon, or app icon
---

# Channel notifications

Each channel member can choose one notification preference:

- `all` delivers alerts for every message.
- `mentions` delivers alerts only when the event's `mentioned_user_ids` includes the member.
- `muted` suppresses alerts.

The preference applies to Pushover, [web push](push-notifications.md), and browser or
desktop realtime alerts. Direct-message notifications are unchanged.

## Default for unset rooms

A channel the member never set follows the member's default channel preference, stored as
`default_channel_preference` on `user_notification_settings`. It is `all` unless changed, so a member
who never touches it hears every room. It covers channels created later too, including ones a bot
creates, and a channel's own setting always wins over it. A household member who should hear only
the rooms set up for her gets `muted` as the default and `all` on those rooms.

The member changes it in **Settings > Notifications > New and unset rooms**, or through
`PATCH /api/me` with `notification_settings.default_channel_preference`. Leaving the field out of
that PATCH keeps the stored value. `GET /api/me` always reports it, and
`GET /api/channels/{channel_id}/notification-settings` returns the default for a channel with no
setting of its own, so clients need no fallback of their own.

An operator sets it for someone who won't open settings, together with any per-channel settings, from
the server host:

```sh
clickclack admin user notifications --email laura@example.com --default muted \
  --channel chn_... --preference all --channel chn_... --preference all
clickclack admin user notifications --email laura@example.com   # show the default and every explicit row
```

See [CLI](../cli.md#admin-user-notifications).

## Opening a conversation reads it

Opening a channel or direct message marks it read as soon as its messages are on screen. The list still
opens at the first new message, with the "New" divider above it, which then fades. A message that arrives
while the conversation is open is read too, even when the person has scrolled up, and one that arrives
while the page is hidden is read when the page is shown again. There is no "N new messages" bar and no
**Mark read** button. A channel shown through a topic filter is only part of the channel, so it is not
marked read.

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
