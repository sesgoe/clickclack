import assert from "node:assert/strict";
import { test } from "node:test";
import { avatarCrop, isUploadedAvatarURL } from "./avatar-image.ts";

test("avatarCrop keeps the centered square of a photo", () => {
  assert.deepEqual(avatarCrop(4000, 3000), { sx: 500, sy: 0, side: 3000 });
  assert.deepEqual(avatarCrop(3000, 4000), { sx: 0, sy: 500, side: 3000 });
  assert.deepEqual(avatarCrop(256, 256), { sx: 0, sy: 0, side: 256 });
  assert.deepEqual(avatarCrop(101, 50), { sx: 25, sy: 0, side: 50 });
  assert.deepEqual(avatarCrop(0, 50), { sx: 0, sy: 25, side: 0 });
});

test("isUploadedAvatarURL matches only this server's stored photos", () => {
  assert.equal(
    isUploadedAvatarURL("/api/users/usr_01m7ybm05zawcwwpff405czp2s/avatar?v=0123456789ab"),
    true,
  );
  for (const other of [
    "",
    null,
    undefined,
    "https://example.com/avatar.png",
    "https://example.com/api/users/usr_1/avatar?v=0123456789ab",
    "/api/users/usr_1/avatar",
    "/api/users/usr_1/avatar?v=0123456789ab&x=1",
    "/api/uploads/upl_1",
  ]) {
    assert.equal(isUploadedAvatarURL(other), false, String(other));
  }
});
