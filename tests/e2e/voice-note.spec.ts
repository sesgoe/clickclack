import { expect, test, type Page } from "@playwright/test";
import { waitForAppReady } from "./app-ready";
import { createGeneralChannel } from "./channel-fixture";

// Chromium's fake capture device stands in for a microphone, and its fake UI grants it.
test.use({
  permissions: ["microphone"],
  launchOptions: {
    args: ["--use-fake-ui-for-media-stream", "--use-fake-device-for-media-stream"],
  },
});

async function openChannel(page: Page) {
  const data = await createGeneralChannel(page, "Voice notes");
  await page.goto(data.route);
  await waitForAppReady(page);
  return data;
}

function recordButton(page: Page) {
  return page.getByRole("button", { name: "Record voice note" });
}

function voiceNoteMessages(page: Page) {
  return page.locator(".message-row", { hasText: /Voice note \(\d+:\d\d\)/ });
}

// Presses the record button, holds it while the note records, and lets go after an
// optional drag: the gesture a thumb makes on a phone.
async function holdRecordButton(page: Page, holdMS: number, dragX = 0) {
  const box = await recordButton(page).boundingBox();
  if (!box) throw new Error("record button is not on the page");
  const x = box.x + box.width / 2;
  const y = box.y + box.height / 2;
  await page.mouse.move(x, y);
  await page.mouse.down();
  await expect(page.locator(".voice-note__time")).toBeVisible();
  await page.waitForTimeout(holdMS);
  if (dragX) await page.mouse.move(x + dragX, y, { steps: 6 });
  return { release: () => page.mouse.up() };
}

test("holding the record button and letting go sends a voice note", async ({ page }, testInfo) => {
  await openChannel(page);
  await page.getByLabel("Message body").fill("a draft that must survive");

  const hold = await holdRecordButton(page, 1200);
  await expect(page.getByText("Slide left to cancel")).toBeVisible();
  await expect(page.getByLabel("Message body")).toBeHidden();
  await page.screenshot({ path: testInfo.outputPath("voice-note-holding.png") });
  await hold.release();

  const sent = voiceNoteMessages(page);
  await expect(sent).toHaveCount(1);
  await expect(sent.locator(".audio-attachment strong")).toHaveText(
    /^voice-note-\d{8}-\d{6}\.webm$/,
  );
  await expect(sent.locator(".audio-attachment small")).toContainText(/^0:0[12] · /);
  await expect(sent.locator("audio")).toHaveAttribute("src", /\/api\/uploads\//);
  await expect(page.getByLabel("Message body")).toHaveValue("a draft that must survive");
  await expect(recordButton(page)).toBeVisible();
  await page.screenshot({ path: testInfo.outputPath("voice-note-sent.png") });

  // The audio is real: the server stored it as audio and serves bytes back.
  const src = await sent.locator("audio").getAttribute("src");
  const audio = await page.request.get(src!);
  expect(audio.ok()).toBe(true);
  expect(audio.headers()["content-type"]).toBe("audio/webm");
  expect((await audio.body()).byteLength).toBeGreaterThan(200);
});

test("sliding left before letting go discards the recording", async ({ page }) => {
  await openChannel(page);

  const hold = await holdRecordButton(page, 600, -140);
  await expect(page.getByText("Release to cancel")).toBeVisible();
  await hold.release();

  await expect(recordButton(page)).toBeVisible();
  await expect(page.getByLabel("Message body")).toBeVisible();
  await page.getByLabel("Message body").fill("still here");
  await page.getByRole("button", { name: "Send", exact: true }).click();
  await expect(page.locator(".message-row", { hasText: "still here" })).toHaveCount(1);
  await expect(voiceNoteMessages(page)).toHaveCount(0);
});

test("a tap records hands-free until Send, and Discard throws it away", async ({
  page,
}, testInfo) => {
  await openChannel(page);

  await recordButton(page).click();
  await expect(page.locator(".voice-note__hint")).toHaveText("Recording");
  await page.waitForTimeout(300);
  await page.screenshot({ path: testInfo.outputPath("voice-note-hands-free.png") });
  await page.getByRole("button", { name: "Discard voice note" }).click();
  await expect(recordButton(page)).toBeVisible();

  await recordButton(page).click();
  await expect(page.locator(".voice-note__hint")).toHaveText("Recording");
  await page.waitForTimeout(1100);
  await page.getByRole("button", { name: "Send voice note" }).click();

  await expect(voiceNoteMessages(page)).toHaveCount(1);
  await expect(voiceNoteMessages(page).locator("audio")).toHaveCount(1);
});

test("the keyboard starts and sends a voice note", async ({ page }) => {
  await openChannel(page);

  await recordButton(page).focus();
  await page.keyboard.press("Enter");
  await expect(page.locator(".voice-note__hint")).toHaveText("Recording");
  await page.waitForTimeout(600);
  await page.getByRole("button", { name: "Send voice note" }).press("Enter");

  await expect(voiceNoteMessages(page)).toHaveCount(1);
});

test("a blocked microphone says so and leaves the composer usable", async ({ page }) => {
  await page.addInitScript(() => {
    navigator.mediaDevices.getUserMedia = () =>
      Promise.reject(new DOMException("denied", "NotAllowedError"));
  });
  await openChannel(page);

  await recordButton(page).click();

  await expect(page.locator(".composer-notice--error")).toContainText(
    "Microphone access is blocked",
  );
  await expect(page.getByLabel("Message body")).toBeVisible();
  await expect(voiceNoteMessages(page)).toHaveCount(0);
});

test("the record button fits a phone-width composer", async ({ page }, testInfo) => {
  await page.setViewportSize({ width: 390, height: 780 });
  await openChannel(page);

  const record = await recordButton(page).boundingBox();
  const send = await page.getByRole("button", { name: "Send", exact: true }).boundingBox();
  expect(record && send).toBeTruthy();
  expect(record!.x + record!.width).toBeLessThanOrEqual(send!.x + 1);
  expect(send!.x + send!.width).toBeLessThanOrEqual(390);
  await page.screenshot({ path: testInfo.outputPath("voice-note-phone-idle.png") });

  const hold = await holdRecordButton(page, 500);
  await page.screenshot({ path: testInfo.outputPath("voice-note-phone-holding.png") });
  await hold.release();
  await expect(voiceNoteMessages(page)).toHaveCount(1);
});
