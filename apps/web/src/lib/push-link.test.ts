import test from "node:test";
import assert from "node:assert/strict";
import { pushOutsideLink } from "./push-link.ts";

test("an absolute https page is opened as it is", () => {
  assert.equal(
    pushOutsideLink("https://dashboard.example.com/requests?tab=open#top"),
    "https://dashboard.example.com/requests?tab=open#top",
  );
  assert.equal(pushOutsideLink("https://dashboard.example.com"), "https://dashboard.example.com/");
});

test("a push that names no page opens none", () => {
  for (const value of [undefined, null, "", 7, {}, ["https://dashboard.example.com"]]) {
    assert.equal(pushOutsideLink(value), null);
  }
});

test("anything but a plain https page is refused", () => {
  for (const value of [
    "http://dashboard.example.com",
    "javascript:alert(1)",
    "data:text/html,<p>hi</p>",
    "intent://dashboard.example.com#Intent;scheme=https;end",
    "/app/wsp_1/chn_1",
    "//dashboard.example.com/requests",
    "dashboard.example.com/requests",
    "https://user:password@dashboard.example.com",
    "https://user@dashboard.example.com",
  ]) {
    assert.equal(pushOutsideLink(value), null, value);
  }
});
