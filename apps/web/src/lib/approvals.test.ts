import assert from "node:assert/strict";
import test from "node:test";
import {
  approvalCommand,
  approvalDecisionLabel,
  collectApprovalResolutions,
  parseApprovalPrompt,
} from "./approvals.ts";

const SAMPLE_PROMPT = [
  "🛡️ Plugin approval required",
  "Title: Gordy: click “Submit”",
  "Description: Gordy wants to click button “Submit” on example.com.",
  "Tool: browser",
  "Plugin: fleet-tap",
  "Agent: main",
  "ID: plugin:d675f278-30e0-4f9d-b8c9-8ee89b69a1e6",
  "Expires in: 540s",
  "Reply with: /approve plugin:d675f278-30e0-4f9d-b8c9-8ee89b69a1e6 allow-once|deny",
  "",
  "- Allow Once",
  "- Deny",
].join("\n");

test("parseApprovalPrompt extracts id, decisions, and expiry", () => {
  const prompt = parseApprovalPrompt(SAMPLE_PROMPT, "2026-12-05T22:38:50.000Z");
  assert.deepEqual(prompt, {
    id: "plugin:d675f278-30e0-4f9d-b8c9-8ee89b69a1e6",
    decisions: ["allow-once", "deny"],
    expiresAtMs: Date.parse("2026-12-05T22:38:50.000Z") + 540_000,
  });
});

test("parseApprovalPrompt handles allow-always and backtick-wrapped commands", () => {
  const prompt = parseApprovalPrompt(
    "Exec approval required\nExpires in: 5m\nReply with: `/approve exec:abc123 allow-once|allow-always|deny`",
    "2026-12-05T22:00:00.000Z",
  );
  assert.deepEqual(prompt, {
    id: "exec:abc123",
    decisions: ["allow-once", "allow-always", "deny"],
    expiresAtMs: Date.parse("2026-12-05T22:00:00.000Z") + 300_000,
  });
});

test("parseApprovalPrompt ignores ordinary messages", () => {
  assert.equal(parseApprovalPrompt("Hello world"), null);
  assert.equal(parseApprovalPrompt("Reply with: /approve foo unknown-action"), null);
});

test("approvalCommand and approvalDecisionLabel format commands", () => {
  assert.equal(
    approvalCommand("plugin:123", "allow-once"),
    "/approve plugin:123 allow-once",
  );
  assert.equal(approvalDecisionLabel("allow-once"), "Allow once");
  assert.equal(approvalDecisionLabel("allow-always"), "Allow always");
  assert.equal(approvalDecisionLabel("deny"), "Deny");
});

test("collectApprovalResolutions tracks bot notices and user replies", () => {
  const resolutions = collectApprovalResolutions([
    { author: { kind: "bot" }, body: SAMPLE_PROMPT },
    {
      author: { kind: "bot" },
      body: "✅ Plugin approval denied. Resolved by approval-scope-closed. ID: plugin:d675f278-30e0-4f9d-b8c9-8ee89b69a1e6",
    },
    {
      author: { kind: "human" },
      body: "/approve plugin:second-id allow-once",
    },
    {
      author: { kind: "bot" },
      body: "⏱️ Approval expired. ID: plugin:third-id",
    },
  ]);

  assert.equal(resolutions.get("plugin:d675f278-30e0-4f9d-b8c9-8ee89b69a1e6"), "denied");
  assert.equal(resolutions.get("plugin:second-id"), "approved");
  assert.equal(resolutions.get("plugin:third-id"), "expired");
});
