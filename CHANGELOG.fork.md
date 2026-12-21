# Fork Changelog (`sesgoe/clickclack`)

This file tracks fork-specific changes on top of `openclaw/clickclack`. Keeping
fork notes here (instead of editing upstream's `CHANGELOG.md`) avoids merge
conflicts on every rebase.

## Fork Maintenance Rules

- **Migrations:** Name fork-only SQL migrations `ses_NNNN_<slug>.sql` (in
  `apps/api/internal/store/{sqlite,postgres}/migrations/` and
  `infra/migrations/sqlite/`). ClickClack's migrator keys `schema_migrations` by
  full filename and sorts lexicographically, so `ses_` always sorts after every
  upstream `0001_`..`9999_` migration and never trips upstream cutoff tests. Once
  shipped to the droplet, never rename a migration without updating
  `schema_migrations`.
- **Database objects:** Prefix any new fork-only table or index with `ses_` so it
  cannot collide with future upstream tables.
- **Upstream primitives first:** When upstream ships a feature overlapping a fork
  addition, adopt upstream's schema and enforcement engine and shrink the fork to
  a thin shim.
- **Build artifacts:** Keep `apps/api/internal/webassets/dist/` out of feature
  commits; rebuild it in a single top commit before tagging a release.

## Releases

### `v0.10.0-ses.3`

- **Sessions renew while used, and last a year.** Upstream's sessions end a fixed 30 days after sign-in,
  which signed people out monthly however often they used the app. Now each `GET /api/me` (every app start
  and every push the app handles) moves a live session's expiry to a year from now, at most once a day, and
  sends the cookie again with it; existing 30-day sessions are renewed the same way on their next use. An
  ended or signed-out session is never revived.
- **`clickclack admin user sign-out --email EMAIL`** ends every session of one account, for a lost device.

### `v0.10.0-ses.2`

- **A channel's push notifications can open an outside page.** The operator maps a channel id to an
  `https` page in `CLICKCLACK_WEBPUSH_CHANNEL_LINKS` (config key `webpush_channel_links`); a tap on a
  push from that channel opens the page and marks the channel read, instead of opening the
  conversation. Only the server's configuration sets the page: nothing in a message, and no API, can.
  `docs/features/push-notifications.md`, "Opening an outside page instead".

### `v0.10.0-ses.1` (rebased onto upstream `v0.10.0`)

- Rebased onto upstream `v0.10.0` (personal message/thread follow-ups `#347` and
  explicit channel audiences `#348`).
- Replaced the fork's standalone `channel_members` implementation and custom
  `/api/channels/{id}/members` endpoints with a thin shim on upstream's
  `channel_audiences` + `channel_members` tables:
  - Atomic `kind: "private"` creation with optional `member_ids` on
    `POST /api/workspaces/{id}/channels` (seeds creator, requested humans, and
    all current workspace bots; restricts `channel.created` delivery).
  - Auto-adds newly created workspace bots to existing restricted channels.
  - Lock icons in Sidebar and Topbar, Public/Private selector in Create Channel,
    and Channel Settings member + visibility management backed directly by
    upstream's `GET/PUT /api/channels/{id}/audience` (preserving existing bot
    membership so per-room bot exclusions stay intact).
- Moved the per-user `default_channel_preference` migration to
  `ses_0001_default_channel_notification_preference.sql`.
- Retained all prior fork features: voice notes composer, Android monochrome
  notification badge (`/badge-96.png`), high-urgency web push, uploaded profile
  photos, browser tab/favicon/app unread badges, one-tap `/approve` buttons,
  touch/mobile multiline Enter, push notification "Mark as read", read-on-open,
  and per-user default channel notification preference + `admin user notifications`.
