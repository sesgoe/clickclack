// A server's operator can name an outside page that a tap on one channel's
// notifications opens in place of the conversation: an approvals dashboard
// the channel only announces. The server puts that page in the push from its
// own configuration, never from a message, so nobody who can post chooses
// where a tap goes. This is the worker's own check on top of that: only an
// absolute https page, with no credentials in it, is ever opened. A pure
// helper with no imports, so the unit tests load it as it is.

// pushOutsideLink answers the page to open, or null when the push names none
// the worker will open.
export function pushOutsideLink(value: unknown): string | null {
  if (typeof value !== "string" || !value) return null;
  let url: URL;
  try {
    url = new URL(value);
  } catch {
    return null;
  }
  if (url.protocol !== "https:" || url.username || url.password) return null;
  return url.href;
}
