<script lang="ts">
  import { onDestroy } from "svelte";
  import {
    approvalCommand,
    approvalDecisionLabel,
    type ApprovalDecision,
    type ApprovalPrompt,
    type ApprovalResolution,
  } from "../../lib/approvals";

  type Props = {
    prompt: ApprovalPrompt;
    resolution?: ApprovalResolution;
    disabled?: boolean;
    onRespond: (command: string) => Promise<void>;
  };

  let { prompt, resolution, disabled = false, onRespond }: Props = $props();

  let sending = $state<ApprovalDecision | null>(null);
  let sentDecision = $state<ApprovalDecision | null>(null);
  let errorText = $state("");
  let nowMs = $state(Date.now());

  const expired = $derived(
    !resolution && !sentDecision && prompt.expiresAtMs !== undefined && nowMs >= prompt.expiresAtMs,
  );

  let expiryTimer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => {
    clearTimeout(expiryTimer);
    if (resolution || sentDecision || prompt.expiresAtMs === undefined) return;
    const remaining = prompt.expiresAtMs - Date.now();
    if (remaining <= 0) {
      nowMs = Date.now();
      return;
    }
    expiryTimer = setTimeout(() => {
      nowMs = Date.now();
    }, Math.min(remaining + 250, 2_147_483_647));
  });

  onDestroy(() => {
    clearTimeout(expiryTimer);
  });

  const effectiveStatus = $derived.by(() => {
    if (resolution === "approved") return { kind: "approved", label: "Approved" };
    if (resolution === "denied") return { kind: "denied", label: "Denied" };
    if (resolution === "expired") return { kind: "expired", label: "Expired" };
    if (resolution === "resolved") return { kind: "resolved", label: "Resolved" };
    if (sentDecision) {
      return {
        kind: sentDecision === "deny" ? "denied" : "approved",
        label: `Sent: ${approvalDecisionLabel(sentDecision)}`,
      };
    }
    if (expired) return { kind: "expired", label: "Expired" };
    return null;
  });

  async function choose(decision: ApprovalDecision) {
    if (sending || effectiveStatus || disabled) return;
    sending = decision;
    errorText = "";
    try {
      await onRespond(approvalCommand(prompt.id, decision));
      sentDecision = decision;
    } catch (error) {
      errorText = error instanceof Error ? error.message : "Could not send approval";
    } finally {
      sending = null;
    }
  }
</script>

<div class="approval-actions" role="group" aria-label="Approval actions">
  {#if effectiveStatus}
    <span class="approval-status approval-status--{effectiveStatus.kind}">
      {effectiveStatus.label}
    </span>
  {:else}
    {#each prompt.decisions as decision (decision)}
      <button
        type="button"
        class="approval-btn"
        class:approval-btn--allow={decision === "allow-once"}
        class:approval-btn--always={decision === "allow-always"}
        class:approval-btn--deny={decision === "deny"}
        disabled={disabled || sending !== null}
        onclick={() => void choose(decision)}
      >
        {sending === decision ? "Sending…" : approvalDecisionLabel(decision)}
      </button>
    {/each}
  {/if}
  {#if errorText}
    <span class="approval-error" role="alert">{errorText}</span>
  {/if}
</div>
