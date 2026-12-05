<script lang="ts">
  type ChannelVisibility = "public" | "private";

  type Props = {
    channelName: string;
    channelKind?: ChannelVisibility;
    pending: boolean;
    error: string;
    onChannelName: (value: string) => void;
    onChannelKind?: (value: ChannelVisibility) => void;
    onClose: () => void;
    onCreate: () => void;
  };

  let {
    channelName,
    channelKind = "public",
    pending,
    error,
    onChannelName,
    onChannelKind,
    onClose,
    onCreate,
  }: Props = $props();
</script>

<div class="modal-scrim" role="presentation">
  <button class="modal-backdrop" type="button" aria-label="Close channel dialog" onclick={onClose}></button>
  <section class="profile-modal create-modal" aria-label="Create channel">
    <header>
      <div>
        <p>Channels</p>
        <h2>Create channel</h2>
      </div>
      <button type="button" aria-label="Close channel dialog" onclick={onClose}>×</button>
    </header>
    <form
      class="profile-form"
      onsubmit={(event) => {
        event.preventDefault();
        onCreate();
      }}
    >
      <label class="field">
        <span>Channel name</span>
        <input
          value={channelName}
          disabled={pending}
          aria-label="Channel name"
          placeholder="product-launch"
          autocomplete="off"
          oninput={(event) => onChannelName(event.currentTarget.value)}
        />
      </label>
      {#if onChannelKind}
        <fieldset class="field channel-visibility-group" disabled={pending}>
          <legend>Visibility</legend>
          <div class="channel-visibility-options">
            <button
              type="button"
              class="visibility-option"
              class:selected={channelKind === "public"}
              aria-pressed={channelKind === "public"}
              onclick={() => onChannelKind("public")}
            >
              <strong># Public</strong>
              <span>Everyone in the workspace</span>
            </button>
            <button
              type="button"
              class="visibility-option"
              class:selected={channelKind === "private"}
              aria-pressed={channelKind === "private"}
              onclick={() => onChannelKind("private")}
            >
              <strong>🔒 Private</strong>
              <span>Only you &amp; bots (invite others anytime)</span>
            </button>
          </div>
        </fieldset>
      {/if}
      {#if error}<p class="profile-status error" role="alert">{error}</p>{/if}
      <div class="profile-actions">
        <button type="button" class="ghost-action" onclick={onClose}>Cancel</button>
        <button type="submit" class="primary-action" disabled={pending || !channelName.trim()}>{pending ? "Creating…" : "Create channel"}</button>
      </div>
    </form>
  </section>
</div>
