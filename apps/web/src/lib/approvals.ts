export type ApprovalDecision = "allow-once" | "allow-always" | "deny";

export type ApprovalPrompt = {
  id: string;
  decisions: ApprovalDecision[];
  expiresAtMs?: number;
};

export type ApprovalResolution = "approved" | "denied" | "expired" | "resolved";

const KNOWN_DECISIONS: ReadonlySet<string> = new Set<ApprovalDecision>([
  "allow-once",
  "allow-always",
  "deny",
]);

const DECISION_LABELS: Record<ApprovalDecision, string> = {
  "allow-once": "Allow once",
  "allow-always": "Allow always",
  deny: "Deny",
};

const REPLY_LINE_RE = /reply\s+with:\s*`?\/approve\s+([^\s`|]+)\s+([a-z-]+(?:\s*\|\s*[a-z-]+)*)`?/i;

const EXPIRES_IN_RE = /expires\s+in:\s*(\d+)\s*(s|sec|secs|seconds|m|min|mins|minutes)\b/i;

const USER_APPROVE_RE = /^\/approve\s+([^\s]+)\s+(allow-once|allow-always|deny)\b/i;

const BOT_RESOLVED_ID_RE = /\bID:\s*([^\s.,;)`]+)/i;

export function approvalDecisionLabel(decision: ApprovalDecision): string {
  return DECISION_LABELS[decision];
}

export function approvalCommand(id: string, decision: ApprovalDecision): string {
  return `/approve ${id} ${decision}`;
}

export function parseApprovalPrompt(
  body: string | undefined | null,
  createdAt?: string,
): ApprovalPrompt | null {
  if (!body) return null;
  const match = REPLY_LINE_RE.exec(body);
  if (!match) return null;
  const id = match[1].trim();
  if (!id) return null;

  const decisions: ApprovalDecision[] = [];
  for (const part of match[2].split("|")) {
    const normalized = part.trim().toLowerCase();
    if (KNOWN_DECISIONS.has(normalized) && !decisions.includes(normalized as ApprovalDecision)) {
      decisions.push(normalized as ApprovalDecision);
    }
  }
  if (decisions.length === 0) return null;

  let expiresAtMs: number | undefined;
  const expMatch = EXPIRES_IN_RE.exec(body);
  if (expMatch && createdAt) {
    const createdMs = Date.parse(createdAt);
    const amount = Number(expMatch[1]);
    if (Number.isFinite(createdMs) && Number.isFinite(amount) && amount > 0) {
      const unit = expMatch[2].toLowerCase();
      const multiplier = unit.startsWith("m") ? 60_000 : 1_000;
      expiresAtMs = createdMs + amount * multiplier;
    }
  }

  return { id, decisions, expiresAtMs };
}

export type ApprovalMessageLike = {
  body?: string | null;
  deleted_at?: string | null;
  author?: { kind?: string | null } | null;
};

/**
 * Scans a conversation's messages (in chronological order) to build a map from
 * approval ID to its resolution status, based on either a user `/approve` reply
 * or a bot's resolution notice naming `ID: <id>`.
 */
export function collectApprovalResolutions(
  messages: readonly ApprovalMessageLike[],
): Map<string, ApprovalResolution> {
  const resolutions = new Map<string, ApprovalResolution>();
  for (const message of messages) {
    if (message.deleted_at) continue;
    const body = (message.body ?? "").trim();
    if (!body) continue;

    const userReply = USER_APPROVE_RE.exec(body);
    if (userReply) {
      const id = userReply[1];
      const decision = userReply[2].toLowerCase();
      resolutions.set(id, decision === "deny" ? "denied" : "approved");
      continue;
    }

    if (message.author?.kind !== "bot") continue;
    // Skip the prompt itself.
    if (REPLY_LINE_RE.test(body)) continue;
    const idMatch = BOT_RESOLVED_ID_RE.exec(body);
    if (!idMatch) continue;
    const id = idMatch[1];
    const lower = body.toLowerCase();
    if (lower.includes("expired") || lower.includes("timed out")) {
      resolutions.set(id, "expired");
    } else if (
      lower.includes("denied") ||
      lower.includes("rejected") ||
      lower.includes("cancelled") ||
      lower.includes("canceled")
    ) {
      resolutions.set(id, "denied");
    } else if (lower.includes("approved") || lower.includes("allowed")) {
      resolutions.set(id, "approved");
    } else if (lower.includes("resolved")) {
      resolutions.set(id, "resolved");
    }
  }
  return resolutions;
}
