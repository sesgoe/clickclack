import test from "node:test";
import assert from "node:assert/strict";
import { setAppBadgeCount, unreadTitle, withUnreadDot } from "./unread-indicator.ts";

test("unreadTitle prefixes the count and replaces an earlier one", () => {
  assert.equal(unreadTitle("ClickClack", 3), "(3) ClickClack");
  assert.equal(unreadTitle("(3) ClickClack", 4), "(4) ClickClack");
  assert.equal(unreadTitle("(99+) ClickClack", 0), "ClickClack");
  assert.equal(unreadTitle("ClickClack", 0), "ClickClack");
});

test("unreadTitle caps a large count", () => {
  assert.equal(unreadTitle("ClickClack", 100), "(99+) ClickClack");
  assert.equal(unreadTitle("ClickClack", 99), "(99) ClickClack");
});

test("unreadTitle leaves a title that merely starts with a bracket", () => {
  assert.equal(unreadTitle("(draft) notes", 2), "(2) (draft) notes");
});

test("withUnreadDot draws the dot last, inside the svg", () => {
  const svg = '<svg viewBox="0 0 64 64"><rect width="64" height="64"/></svg>';
  const dotted = withUnreadDot(svg);
  assert.match(dotted, /<rect width="64" height="64"\/><circle [^>]*\/><\/svg>$/);
  assert.equal(withUnreadDot("not an svg"), "not an svg");
});

test("setAppBadgeCount sets a count and clears at zero", async () => {
  const calls: string[] = [];
  const nav = {
    setAppBadge: async (count?: number) => void calls.push(`set ${count}`),
    clearAppBadge: async () => void calls.push("clear"),
  };
  setAppBadgeCount(nav, 5);
  setAppBadgeCount(nav, 0);
  assert.deepEqual(calls, ["set 5", "clear"]);
});

test("setAppBadgeCount ignores a browser without the badging API or one that refuses it", async () => {
  setAppBadgeCount(undefined, 2);
  setAppBadgeCount({}, 2);
  setAppBadgeCount(
    { setAppBadge: () => Promise.reject(new Error("denied")), clearAppBadge: async () => {} },
    2,
  );
  await new Promise((resolve) => setTimeout(resolve, 0));
});
