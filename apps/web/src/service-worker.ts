// ClickClack's service worker exists for one job: showing a notification the
// server pushed, opening the right conversation when it is tapped (or the
// outside page the server's operator configured for its channel), and marking
// that conversation read from the notification's "Mark as read" button.
//
// It installs no fetch handler and caches nothing, so a release behaves
// exactly as it does without a worker. The app registers it only after
// someone turns push on, never on load and never from an embed.

import { pushLandingURL } from "./lib/push-landing";
import { pushOutsideLink } from "./lib/push-link";

interface ExtendableEvent extends Event {
  waitUntil(promise: Promise<unknown>): void;
}

interface PushMessageData {
  json(): unknown;
}

interface PushEvent extends ExtendableEvent {
  readonly data: PushMessageData | null;
}

interface NotificationEvent extends ExtendableEvent {
  readonly notification: Notification;
  readonly action: string;
}

interface WindowClient {
  readonly url: string;
  focus(): Promise<WindowClient>;
  postMessage(message: unknown, transfer?: Transferable[]): void;
  navigate(url: string): Promise<WindowClient | null>;
}

interface WorkerClients {
  claim(): Promise<void>;
  matchAll(options?: { type?: string; includeUncontrolled?: boolean }): Promise<WindowClient[]>;
  openWindow(url: string): Promise<WindowClient | null>;
}

interface WorkerScope {
  readonly clients: WorkerClients;
  readonly navigator: {
    setAppBadge?: (count?: number) => Promise<void>;
    clearAppBadge?: () => Promise<void>;
  };
  readonly registration: ServiceWorkerRegistration;
  skipWaiting(): Promise<void>;
  addEventListener(type: "install" | "activate", listener: (event: ExtendableEvent) => void): void;
  addEventListener(type: "push", listener: (event: PushEvent) => void): void;
  addEventListener(type: "notificationclick", listener: (event: NotificationEvent) => void): void;
  addEventListener(
    type: "pushsubscriptionchange",
    listener: (event: ExtendableEvent) => void,
  ): void;
}

type PushPayload = {
  user_id?: string;
  title?: string;
  body?: string;
  tag?: string;
  url?: string;
  read_path?: string;
  read_seq?: number;
  open_url?: string;
};

const worker = self as unknown as WorkerScope;

const FALLBACK_TITLE = "ClickClack";
const FALLBACK_URL = "/app";
const MARK_READ_ACTION = "mark-read";

// What a "Mark as read" tap posts: the conversation's read call, the message's
// sequence, and the account the notification was shown to.
type ReadTarget = { path: string; seq: number; userID: string };

worker.addEventListener("install", () => {
  void worker.skipWaiting();
});

worker.addEventListener("activate", (event) => {
  event.waitUntil(worker.clients.claim());
});

worker.addEventListener("push", (event) => {
  event.waitUntil(showPushNotification(readPayload(event.data)));
});

async function showPushNotification(payload: PushPayload): Promise<void> {
  // A relay can deliver after this browser switches accounts. Verify before
  // showing any preview; Safari still requires a visible alert on failure.
  let authorized = false;
  if (typeof payload.user_id === "string" && payload.user_id) {
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), 5000);
    try {
      const response = await fetch("/api/me", {
        credentials: "same-origin",
        cache: "no-store",
        signal: controller.signal,
      });
      if (response.ok) {
        const me = (await response.json()) as { user?: { id?: string } };
        authorized = me.user?.id === payload.user_id;
      }
    } catch {
      // Offline or unverifiable accounts receive no private preview.
    } finally {
      clearTimeout(timeout);
    }
  }
  const url =
    authorized && typeof payload.url === "string" && payload.url.startsWith("/app")
      ? payload.url
      : FALLBACK_URL;
  const read = authorized ? readTarget(payload) : null;
  const openURL = authorized ? pushOutsideLink(payload.open_url) : null;
  await worker.registration.showNotification((authorized && payload.title) || FALLBACK_TITLE, {
    body: (authorized && payload.body) || "Open ClickClack to check your messages.",
    tag: (authorized && payload.tag) || "clickclack",
    icon: "/icon-192.png",
    // Android draws the status-bar badge from the alpha channel alone: an opaque icon is a white square.
    badge: "/badge-96.png",
    data: { url, read, openURL },
    // Chrome on Android and desktop draw these; Safari ignores them.
    ...(read ? { actions: [{ action: MARK_READ_ACTION, title: "Mark as read" }] } : {}),
  } as NotificationOptions);
  if (authorized) await markAppIcon();
}

// With no app window open, nothing else knows a message came, so the worker
// marks the installed app's icon. It can't count unread messages, so the mark
// is a plain dot; the app sets the real count, or clears it, once it opens. An
// open window counts for itself and keeps its own badge.
async function markAppIcon(): Promise<void> {
  if (!worker.navigator.setAppBadge) return;
  const clients = await worker.clients.matchAll({ type: "window", includeUncontrolled: true });
  if (clients.some((client) => new URL(client.url).pathname.startsWith("/app"))) return;
  await worker.navigator.setAppBadge().catch(() => {});
}

worker.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const data = event.notification.data as
    | { url?: string; read?: ReadTarget | null; openURL?: string | null }
    | undefined;
  if (event.action === MARK_READ_ACTION) {
    if (data?.read) event.waitUntil(markRead(data.read));
    return;
  }
  const url = typeof data?.url === "string" ? data.url : FALLBACK_URL;
  const outside = pushOutsideLink(data?.openURL);
  event.waitUntil(outside ? openOutside(outside, url, data?.read ?? null) : openApp(url));
});

// The channel's notifications open an outside page the server's operator
// configured, not the conversation. The tap is also the reading: the person
// may never open the channel, so the conversation is marked read through the
// notified message, as the button does. A browser that refuses the page gets
// the conversation, as before.
async function openOutside(link: string, url: string, read: ReadTarget | null): Promise<void> {
  const opened = worker.clients.openWindow(link).then(
    () => true,
    () => false,
  );
  if (read) await markRead(read);
  if (!(await opened)) await openApp(url);
}

// Only a read call the server named, for one of the app's own read endpoints,
// becomes a button.
function readTarget(payload: PushPayload): ReadTarget | null {
  const path = payload.read_path;
  const seq = payload.read_seq;
  if (typeof path !== "string" || !/^\/api\/(channels|dms)\/[^/]+\/read$/.test(path)) return null;
  if (typeof seq !== "number" || !Number.isInteger(seq) || seq <= 0) return null;
  if (typeof payload.user_id !== "string" || !payload.user_id) return null;
  return { path, seq, userID: payload.user_id };
}

// Marks the conversation read through the notified message without opening
// the app. The cookies sent are whoever is signed in now, so it first checks
// that is still the account the notification was for. The server tells every
// open app about the new read marker, which clears its unread count.
async function markRead(read: ReadTarget): Promise<void> {
  try {
    const me = await fetch("/api/me", { credentials: "same-origin", cache: "no-store" });
    if (!me.ok) return;
    const body = (await me.json()) as { user?: { id?: string } };
    if (body.user?.id !== read.userID) return;
    await fetch(read.path, {
      method: "POST",
      credentials: "same-origin",
      headers: {
        Accept: "application/json",
        "Content-Type": "application/json",
        "X-ClickClack-CSRF": "1",
      },
      body: JSON.stringify({ seq: read.seq }),
    });
  } catch {
    return;
  }
  // Older notifications from the same conversation are read now too.
  const shown = await worker.registration.getNotifications();
  for (const notification of shown) {
    const other = (notification.data as { read?: ReadTarget | null } | undefined)?.read;
    if (other && other.path === read.path && other.seq <= read.seq) notification.close();
  }
  if (shown.every((n) => n.data?.read?.path === read.path && n.data.read.seq <= read.seq)) {
    await worker.navigator.clearAppBadge?.().catch(() => {});
  }
}

// The browser replaced or dropped this device's subscription on its own. The
// worker never registers the replacement: it cannot know which account on this
// device turned push on, and the cookies it would send belong to whoever is
// signed in now, who may never have opted in. It asks an open app window to
// run the account-scoped heal instead, which registers only for a user who
// turned push on here. The cost is deliberate: a device whose subscription
// rotates while the app is closed re-registers the next time the app opens,
// and receives nothing until then.
worker.addEventListener("pushsubscriptionchange", (event) => {
  event.waitUntil(askAppToRenew());
});

function readPayload(data: PushMessageData | null): PushPayload {
  if (!data) return {};
  try {
    const parsed = data.json();
    return parsed && typeof parsed === "object" ? (parsed as PushPayload) : {};
  } catch {
    return {};
  }
}

async function openApp(url: string): Promise<void> {
  const clients = await worker.clients.matchAll({ type: "window", includeUncontrolled: true });
  // Only the app itself is a navigation target. An embedded channel lives
  // inside someone else's page and must never be steered.
  const appClient = clients.find((client) => new URL(client.url).pathname.startsWith("/app"));
  if (appClient) {
    await appClient.focus().catch(() => {});
    if (await requestAppNavigation(appClient, url)) return;
    // A suspended/reloading window may never receive the message. Carry the
    // destination through a real navigation so boot can consume it.
    const navigated = await appClient.navigate(pushLandingURL(url)).catch(() => null);
    if (navigated) {
      await navigated.focus().catch(() => {});
      return;
    }
  }
  // A fresh window may not be listening yet when a message would arrive, so
  // the tap travels in the URL instead.
  await worker.clients.openWindow(pushLandingURL(url));
}

async function requestAppNavigation(client: WindowClient, url: string): Promise<boolean> {
  const channel = new MessageChannel();
  let timeout: ReturnType<typeof setTimeout> | undefined;
  try {
    return await new Promise<boolean>((resolve) => {
      channel.port1.onmessage = (event) => {
        if (event.data === "clickclack:notification-opened") resolve(true);
      };
      timeout = setTimeout(() => resolve(false), 1500);
      try {
        client.postMessage({ type: "clickclack:notification-click", url }, [channel.port2]);
      } catch {
        resolve(false);
      }
    });
  } finally {
    clearTimeout(timeout);
    channel.port1.close();
    channel.port2.close();
  }
}

async function askAppToRenew(): Promise<void> {
  const clients = await worker.clients.matchAll({ type: "window", includeUncontrolled: true });
  for (const client of clients) {
    // Embedded channels live inside someone else's page; only the app heals.
    if (new URL(client.url).pathname.startsWith("/app")) {
      client.postMessage({ type: "clickclack:push-renew" });
    }
  }
}
