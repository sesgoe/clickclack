<script lang="ts">
  import { onDestroy } from "svelte";
  import {
    VOICE_CANCEL_PX,
    VOICE_NOTE_MAX_MS,
    formatVoiceDuration,
    voiceErrorMessage,
    voiceReleaseAction,
    type VoiceRecording,
  } from "../../lib/voice-note";
  import { startVoiceRecording, type ActiveVoiceRecording } from "../../lib/voice-recorder";

  type Props = {
    disabled?: boolean;
    onSend: (recording: VoiceRecording) => void;
    onError: (message: string) => void;
    onActive?: (active: boolean) => void;
  };

  let { disabled = false, onSend, onError, onActive = () => {} }: Props = $props();

  // idle: the mic button. starting: waiting for the microphone. holding: recording while
  // the button is held. locked: recording hands-free, with Cancel and Send.
  type Phase = "idle" | "starting" | "holding" | "locked";

  let phase: Phase = $state("idle");
  let elapsedMS = $state(0);
  let dragX = $state(0);

  let recording: ActiveVoiceRecording | null = null;
  let pressed = false;
  let pressX = 0;
  let pressedAt = 0;
  let discardWhenReady = false;
  let lockedByThisPress = false;
  let ticker: ReturnType<typeof setInterval> | undefined;

  const willCancel = $derived(phase === "holding" && dragX <= -VOICE_CANCEL_PX);

  function setPhase(next: Phase) {
    const wasActive = phase !== "idle";
    phase = next;
    if (wasActive !== (next !== "idle")) onActive(next !== "idle");
  }

  function reset() {
    clearInterval(ticker);
    ticker = undefined;
    recording = null;
    pressed = false;
    discardWhenReady = false;
    dragX = 0;
    elapsedMS = 0;
    setPhase("idle");
  }

  async function begin(hold: boolean) {
    setPhase("starting");
    let started: ActiveVoiceRecording;
    try {
      started = await startVoiceRecording();
    } catch (error) {
      reset();
      onError(voiceErrorMessage(error));
      return;
    }
    if (discardWhenReady || phase !== "starting") {
      started.cancel();
      if (phase === "starting") reset();
      return;
    }
    recording = started;
    ticker = setInterval(tick, 200);
    // Letting go before the microphone was ready (the permission prompt, a slow start)
    // leaves nothing to send yet, so the note records hands-free instead.
    setPhase(hold && pressed ? "holding" : "locked");
  }

  function tick() {
    if (!recording) return;
    elapsedMS = recording.elapsedMS();
    if (elapsedMS >= VOICE_NOTE_MAX_MS) void send();
  }

  async function send() {
    const active = recording;
    if (!active) return;
    reset();
    try {
      onSend(await active.finish());
    } catch {
      onError("Could not finish the recording.");
    }
  }

  function discard() {
    recording?.cancel();
    reset();
  }

  function handlePointerDown(event: PointerEvent) {
    lockedByThisPress = false;
    if (disabled || phase !== "idle" || (event.pointerType === "mouse" && event.button !== 0)) return;
    event.preventDefault();
    (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
    pressed = true;
    pressX = event.clientX;
    pressedAt = performance.now();
    dragX = 0;
    void begin(true);
  }

  function handlePointerMove(event: PointerEvent) {
    if (pressed) dragX = Math.min(0, event.clientX - pressX);
  }

  function release(action: "send" | "lock" | "cancel") {
    if (!pressed) return;
    pressed = false;
    if (phase === "starting") {
      discardWhenReady = action === "cancel";
      return;
    }
    if (phase !== "holding") return;
    if (action === "cancel") discard();
    else if (action === "send") void send();
    else {
      dragX = 0;
      lockedByThisPress = true;
      setPhase("locked");
    }
  }

  function handlePointerUp(event: PointerEvent) {
    release(voiceReleaseAction(performance.now() - pressedAt, Math.min(0, event.clientX - pressX)));
  }

  // The browser took the gesture away (a scroll, an incoming call): keep what was said.
  function handlePointerCancel() {
    release("lock");
  }

  function handleClick(event: MouseEvent) {
    if (disabled) return;
    if (event.detail === 0) {
      // Keyboard and assistive activation: a click with no pointer press behind it.
      if (phase === "idle") void begin(false);
      else if (phase === "locked") void send();
      return;
    }
    // A pointer press was handled as it happened. Its click only matters as the tap on
    // Send, and the click that ends the very tap that locked the recording is not one.
    const sendTap = phase === "locked" && !lockedByThisPress;
    lockedByThisPress = false;
    if (sendTap) void send();
  }

  $effect(() => {
    if (disabled && phase !== "idle") discard();
  });

  onDestroy(() => {
    clearInterval(ticker);
    recording?.cancel();
  });
</script>

<div class="voice-note" class:is-active={phase !== "idle"}>
  {#if phase !== "idle"}
    {#if phase === "locked"}
      <button type="button" class="voice-note__cancel" aria-label="Discard voice note" onclick={discard}>
        <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true">
          <path fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" d="M6 6l12 12M18 6 6 18" />
        </svg>
      </button>
    {/if}
    <div class="voice-note__status" role="status" aria-live="polite">
      <span class="voice-note__dot" class:is-waiting={phase === "starting"} aria-hidden="true"></span>
      {#if phase === "starting"}
        <span class="voice-note__hint">Waiting for the microphone…</span>
      {:else}
        <span class="voice-note__time">{formatVoiceDuration(elapsedMS)}</span>
        {#if phase === "holding"}
          <span
            class="voice-note__hint"
            class:will-cancel={willCancel}
            style={`transform: translateX(${Math.max(dragX, -VOICE_CANCEL_PX) / 2}px)`}
          >
            {willCancel ? "Release to cancel" : "Slide left to cancel"}
          </span>
        {:else}
          <span class="voice-note__hint">Recording</span>
        {/if}
      {/if}
    </div>
  {/if}
  <button
    type="button"
    class="voice-note__button"
    class:is-recording={phase === "holding"}
    class:is-send={phase === "locked"}
    title={phase === "locked" ? "Send voice note" : "Hold to record a voice note, or tap to record hands-free"}
    aria-label={phase === "locked" ? "Send voice note" : "Record voice note"}
    {disabled}
    onpointerdown={handlePointerDown}
    onpointermove={handlePointerMove}
    onpointerup={handlePointerUp}
    onpointercancel={handlePointerCancel}
    onclick={handleClick}
    oncontextmenu={(event) => event.preventDefault()}
  >
    {#if phase === "locked"}
      <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true">
        <path fill="currentColor" d="M3 3.5 21 12 3 20.5l3.6-7.5L15 12 6.6 11l-3.6-7.5Z" />
      </svg>
    {:else}
      <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true">
        <path
          fill="none"
          stroke="currentColor"
          stroke-width="2"
          stroke-linecap="round"
          stroke-linejoin="round"
          d="M12 3a3 3 0 0 0-3 3v6a3 3 0 0 0 6 0V6a3 3 0 0 0-3-3ZM5 11a7 7 0 0 0 14 0M12 18v3"
        />
      </svg>
    {/if}
  </button>
</div>
