---
read_when:
  - changing user profile fields, account settings UI, or /api/me
---

# Profiles

Each user has a display name, optional handle, optional avatar URL, and
per-user notification settings. Email-backed users without an explicit or
provider-supplied avatar use a Gravatar generated from their normalized email.

The handle is the human-friendly short name shown as `@name` in the app. The
API accepts it with or without the leading `@`, normalizes it to lowercase, and
stores it without the `@`.

## API

```http
GET /api/me

PATCH /api/me
{
  "display_name": "Peter Steinberger",
  "handle": "@steipete",
  "avatar_url": "https://example.com/avatar.png",
  "notification_settings": {
    "pushover_enabled": true,
    "pushover_user_key": "uQiRzpo4DXghDmr9QzzfQu27cmVRsG",
    "default_channel_preference": "muted"
  }
}
```

`PATCH /api/me` returns `{ "user": ... }`. Omitted fields are unchanged, so a
client can update a profile field, notifications, or appearance independently.
`notification_settings.default_channel_preference` (`all`, `mentions`, or
`muted`) is kept when left out; see
[Channel notifications](channel-notifications.md#default-for-unset-rooms).
Handles must be unique when set and must be 2-32 characters using letters,
numbers, `_`, or `-`. Avatar URLs can be
blank, an `http`/`https` URL, or the path of an uploaded photo (below). An
explicit URL takes precedence over Gravatar;
clearing it restores the email-backed Gravatar fallback. Gravatar requests are
served by `gravatar.com`, so clients loading those images contact that external
service.

### Uploaded photos

```http
POST /api/me/avatar          multipart/form-data, one part named "file"
GET  /api/users/{user_id}/avatar?v={version}
```

`POST /api/me/avatar` stores a photo for the caller and returns
`{ "avatar_url": "/api/users/{user_id}/avatar?v={version}" }`. It does not
change the profile: send that value as `avatar_url` in `PATCH /api/me` to use
it. The photo must be a PNG, JPEG, GIF, or WebP of at most 1 MB, judged by its
bytes, not its name or declared type; SVG is refused. Bot tokens cannot upload.

`GET` serves the photo to any signed-in user or bot. The version is the
photo's content hash, so the response is cacheable for good and a new photo has
a new URL.

Photos are files in `avatars/` under the data directory, on local disk even
when message uploads go to R2, so a deployment with more than one server needs
that directory shared. They are not message uploads and do not count against
the upload quota. An upload removes the caller's older photos, keeping the new
one and the one their profile still points at. Clearing the avatar leaves the
last photo on disk until the next upload. `clickclack backup` copies the
database only: back up `avatars/` with it.

Pushover notifications require `CLICKCLACK_PUSHOVER_API_TOKEN` on the server.
Each user opts in from account settings with their own 30-character Pushover
user key. Message-created pushes are delivered to opted-in workspace members
except the author; DMs are delivered only to opted-in conversation members
except the author.

## App

The current user's profile control sits at the bottom of the channel sidebar.
Click or right-click it to open account settings and edit display name, handle,
profile photo, conversation display preferences, and notification settings.
**Upload photo** takes any picture the browser can open, keeps its centered
square, scales it to 256 pixels as a JPEG, and saves it as the avatar at once,
without saving or discarding a name or handle that is being edited. A public
image URL can be pasted instead and is saved with the rest of the profile.
The account settings rail shows one Workspace group. When the account belongs
to more than one workspace, a selector under the heading chooses which one the
group's sections apply to; it opens on the workspace the user is standing in,
whose name carries a "(current)" marker in the list, so a workspace section
opens that workspace rather than whichever one the API listed first. With a
single workspace the heading names it and there is no selector. Opening account
settings on a phone closes the navigation drawer.

Profile and notification saves update only their respective sections. Saving
one section preserves changes to another section made in another tab or device.
Fields stay disabled while their save is pending. Leaving a section or closing
account settings prevents its delayed response from replacing a newer draft,
reverting appearance, or closing another dialog. Each section refreshes when
opened, so saves already accepted by the server remain visible when returning.

Conversation display preferences can hide agent commentary or tool calls and
independently place the current user's messages and other human or agent
messages on the left or right. These preferences are stored on the local
device, not in the user profile returned by `/api/me`.

Clicking a message avatar or author name opens a Slack-style profile pane in
the right rail. The pane shows the user's avatar, display name, handle,
presence, user ID, and a Message action for starting or jumping to a DM.
Opening or closing a profile keeps the URL on the visible conversation and
supersedes an older navigation that is still loading. Opening a profile from
a thread returns to that thread's parent conversation.

Message lists, search results, threads, DMs, and the profile control all hydrate
avatars from the user attached to each message or conversation member.
The member directory uses the same avatar fallback: an unavailable image shows
the user's initial while retaining the member or bot styling.

## Personal channel order

Drag a channel, use its move handle with the arrow keys, or choose a move action
from its menu to change your personal sidebar order. The order is saved with your
account and appears on other browsers and devices when they next load the app.
Other members' sidebars are unchanged. Same-browser tabs still share updates;
the local cache keeps reordering usable offline or when an account save fails.
A later reorder retries saving. Local edits take precedence for the current page;
reload to fetch changes made on another device.

`GET /api/me` includes `user.sidebar_preferences.channel_order`, keyed by workspace
ID. `PATCH /api/me` accepts `sidebar_preferences: { channel_order: { "workspace-id":
["channel-id"] } }`. Each supplied workspace replaces only its own order; an empty
array clears it. The caller must belong to the workspace. Unknown channel IDs are
dropped and duplicates keep their first position. Up to 100 workspaces and 500
channel IDs per workspace can be saved per request. Larger local orders retain
their tail on the browser where they were arranged. Appearance and sidebar
preferences update independently.

SQLite and PostgreSQL JSON exports include the saved per-workspace channel order,
including explicit clears, in `user_sidebar_channel_order`.
