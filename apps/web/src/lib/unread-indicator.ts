// Shows a browser tab's unread count where a person looks for it: the tab
// title, a dot on the favicon, and the installed app's icon badge. The desktop
// app has its own dock badge (desktop.setUnreadCount), so this is for the web.
//
// The app passes one number: unread messages across every conversation, plus
// any that arrived in the open conversation while the page was hidden (those
// are marked read on arrival, so the unread counts never see them).

const TITLE_PREFIX = /^\(\d+\+?\) /;
const ICON_PATH = "/favicon.svg";
const DOT = '<circle cx="50" cy="14" r="12" fill="#f0353f" stroke="#141926" stroke-width="3"/>';

type BadgingNavigator = {
  setAppBadge?: (count?: number) => Promise<void>;
  clearAppBadge?: () => Promise<void>;
};

export function unreadTitle(title: string, count: number): string {
  const base = title.replace(TITLE_PREFIX, "");
  if (count <= 0) return base;
  return `(${count > 99 ? "99+" : count}) ${base}`;
}

// Adds a red dot to the top-right corner of the 64 by 64 favicon.
export function withUnreadDot(svg: string): string {
  const end = svg.lastIndexOf("</svg>");
  if (end < 0) return svg;
  return `${svg.slice(0, end)}${DOT}${svg.slice(end)}`;
}

export function setAppBadgeCount(nav: BadgingNavigator | undefined, count: number): void {
  if (!nav?.setAppBadge || !nav.clearAppBadge) return;
  // The badge is a nicety: a browser that refuses it changes nothing else.
  const done = count > 0 ? nav.setAppBadge(count) : nav.clearAppBadge();
  void done.catch(() => {});
}

let shownCount = -1;
let dottedIcon: Promise<string> | undefined;

export function showUnreadCount(count: number): void {
  if (typeof document === "undefined" || count === shownCount) return;
  const wasUnread = shownCount > 0;
  shownCount = count;
  document.title = unreadTitle(document.title, count);
  setAppBadgeCount(navigator as BadgingNavigator, count);
  if (count > 0 !== wasUnread) void setFavicon(count > 0);
}

async function setFavicon(dotted: boolean): Promise<void> {
  const link = document.querySelector<HTMLLinkElement>('link[rel="icon"]');
  if (!link) return;
  if (!dotted) {
    link.href = ICON_PATH;
    return;
  }
  dottedIcon ??= fetch(ICON_PATH)
    .then((response) =>
      response.ok ? response.text() : Promise.reject(new Error(String(response.status))),
    )
    .then((svg) => `data:image/svg+xml,${encodeURIComponent(withUnreadDot(svg))}`)
    .catch((error) => {
      dottedIcon = undefined;
      throw error;
    });
  try {
    const href = await dottedIcon;
    // The count may have dropped to zero while the icon loaded.
    if (shownCount > 0) link.href = href;
  } catch {
    // The title still shows the count.
  }
}
