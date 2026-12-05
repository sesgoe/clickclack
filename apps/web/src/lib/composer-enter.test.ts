import assert from "node:assert/strict";
import test from "node:test";
import { shouldEnterSend } from "./composer-enter.ts";

test("desktop sends on plain Enter and inserts newline on Shift+Enter", () => {
  assert.equal(
    shouldEnterSend({ key: "Enter", shiftKey: false, coarsePointer: false, mouseActive: true }),
    true,
  );
  assert.equal(
    shouldEnterSend({ key: "Enter", shiftKey: false, coarsePointer: false, mouseActive: false }),
    true,
  );
  assert.equal(
    shouldEnterSend({ key: "Enter", shiftKey: true, coarsePointer: false, mouseActive: true }),
    false,
  );
});

test("touch devices insert newline on Enter until the Send button is tapped", () => {
  assert.equal(
    shouldEnterSend({ key: "Enter", shiftKey: false, coarsePointer: true, mouseActive: false }),
    false,
  );
  // A tablet/hybrid device with an active mouse still sends on Enter.
  assert.equal(
    shouldEnterSend({ key: "Enter", shiftKey: false, coarsePointer: true, mouseActive: true }),
    true,
  );
});

test("IME composition never triggers send on Enter", () => {
  assert.equal(
    shouldEnterSend({
      key: "Enter",
      shiftKey: false,
      isComposing: true,
      coarsePointer: false,
      mouseActive: true,
    }),
    false,
  );
  assert.equal(
    shouldEnterSend({
      key: "Enter",
      shiftKey: false,
      keyCode: 229,
      coarsePointer: false,
      mouseActive: true,
    }),
    false,
  );
});
