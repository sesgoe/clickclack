import { expect, test, type Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { createGeneralChannel } from "./channel-fixture";

// A browser tab shows the unread count in its title and a dot on its favicon,
// counting messages that reach the open conversation while the page is hidden.
test("tab title and favicon follow the unread count", async ({ page }) => {
  const { workspace, channel, route } = await createGeneralChannel(page, "Unread title", true);
  const otherResponse = await page.request.post(`/api/workspaces/${workspace.id}/channels`, {
    data: { name: "other", kind: "public" },
  });
  expect(otherResponse.ok()).toBe(true);
  const other = ((await otherResponse.json()) as { channel: { id: string; name: string } }).channel;
  const senderID = execFileSync(
    "go",
    [
      "run",
      "./apps/api/cmd/clickclack",
      "admin",
      "user",
      "create",
      "--data",
      "./data/e2e",
      "--workspace",
      workspace.id,
      "--name",
      "Unread Sender",
      "--email",
      `unread-sender-${workspace.id}@example.com`,
    ],
    { cwd: process.cwd(), encoding: "utf8" },
  ).trim();
  const post = async (channelID: string, body: string) => {
    const response = await page.request.post(`/api/channels/${channelID}/messages`, {
      headers: { "X-ClickClack-User": senderID },
      data: { body },
    });
    expect(response.ok()).toBe(true);
  };
  const favicon = () => page.locator('link[rel="icon"]').getAttribute("href");

  await page.goto(route);
  await expect(page.getByRole("heading", { name: `#${channel.name}` })).toBeVisible();
  await expect(page).toHaveTitle("ClickClack");
  expect(await favicon()).toMatch(/\/favicon\.svg$/);

  await post(other.id, "elsewhere");
  await expect(page).toHaveTitle("(1) ClickClack");
  await expect.poll(favicon).toMatch(/^data:image\/svg\+xml,/);

  await setHidden(page, true);
  await post(channel.id, "while you were away");
  await expect(page).toHaveTitle("(2) ClickClack");

  await setHidden(page, false);
  await expect(page).toHaveTitle("(1) ClickClack");

  await page.getByRole("link", { name: `# ${other.name}` }).click();
  await page.getByRole("button", { name: "Mark as read" }).click();
  await expect(page).toHaveTitle("ClickClack");
  await expect.poll(favicon).toMatch(/\/favicon\.svg$/);
});

async function setHidden(page: Page, hidden: boolean) {
  await page.evaluate((value) => {
    Object.defineProperty(document, "visibilityState", {
      configurable: true,
      get: () => (value ? "hidden" : "visible"),
    });
    document.dispatchEvent(new Event("visibilitychange"));
  }, hidden);
}
