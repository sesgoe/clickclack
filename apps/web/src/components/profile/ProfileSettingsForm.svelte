<script lang="ts">
  import { onDestroy } from "svelte";
  import Avatar from "../avatar/Avatar.svelte";
  import AccountSettingsForm from "./AccountSettingsForm.svelte";
  import BrowserNotificationSetting from "./BrowserNotificationSetting.svelte";
  import { api, readableAPIError } from "../../lib/api";
  import { requestCurrentUser } from "../../lib/appearance";
  import { isUploadedAvatarURL, prepareAvatarImage } from "../../lib/avatar-image";
  import type { User } from "../../lib/types";

  type Props = {
    user: User;
    hideCommentary: boolean;
    hideToolCalls: boolean;
    userAlign: "left" | "right";
    otherAlign: "left" | "right";
    isDesktop?: boolean;
    onUserUpdated: (user: User) => void;
    onSaved?: () => void;
    onHideCommentary: (value: boolean) => void;
    onHideToolCalls: (value: boolean) => void;
    onUserAlign: (value: "left" | "right") => void;
    onOtherAlign: (value: "left" | "right") => void;
    onBrowserNotificationsChanged?: (enabled: boolean) => void;
  };

  let {
    user,
    hideCommentary,
    hideToolCalls,
    userAlign,
    otherAlign,
    isDesktop = false,
    onUserUpdated,
    onSaved,
    onHideCommentary,
    onHideToolCalls,
    onUserAlign,
    onOtherAlign,
    onBrowserNotificationsChanged,
  }: Props = $props();

  let displayName = $state("");
  let handle = $state("");
  let avatarURL = $state("");

  const previewName = $derived(displayName.trim() || user.display_name || "Your name");
  const previewHandle = $derived(handle.trim().replace(/^@+/, "") || user.handle || "");

  let photoInput = $state<HTMLInputElement | null>(null);
  let uploadingPhoto = $state(false);
  let photoStatus = $state("");
  let photoStatusError = $state(false);
  const lifetime = new AbortController();
  const uploadedPhoto = $derived(isUploadedAvatarURL(avatarURL));

  onDestroy(() => lifetime.abort());

  // Each field follows the account only when the account's own value for it
  // changes. A photo upload saves the photo alone, and must not throw away a
  // name or handle the person has typed and not yet saved.
  let synced: { displayName: string; handle: string; avatarURL: string } | null = null;
  $effect(() => {
    const next = {
      displayName: user.display_name,
      handle: user.handle ?? "",
      avatarURL: user.avatar_url,
    };
    if (!synced || synced.displayName !== next.displayName) displayName = next.displayName;
    if (!synced || synced.handle !== next.handle) handle = next.handle;
    if (!synced || synced.avatarURL !== next.avatarURL) avatarURL = next.avatarURL;
    synced = next;
  });

  function clearAvatar() {
    avatarURL = "";
    photoStatus = "";
  }

  // A picked photo is scaled down here, stored, and saved as the avatar in
  // one go: nobody expects a second button after choosing a picture.
  async function uploadPhoto(file: File | undefined) {
    if (!file || uploadingPhoto) return;
    uploadingPhoto = true;
    photoStatus = "";
    photoStatusError = false;
    try {
      const body = new FormData();
      body.append("file", await prepareAvatarImage(file), "avatar.jpg");
      const stored = await api<{ avatar_url: string }>("/api/me/avatar", {
        method: "POST",
        body,
        signal: lifetime.signal,
      });
      const data = await requestCurrentUser({
        method: "PATCH",
        body: JSON.stringify({ avatar_url: stored.avatar_url }),
        signal: lifetime.signal,
      });
      lifetime.signal.throwIfAborted();
      onUserUpdated(data.user);
      photoStatus = "Photo updated";
    } catch (error) {
      if (lifetime.signal.aborted) return;
      photoStatus = readableAPIError(error, "Could not upload that photo");
      photoStatusError = true;
    } finally {
      uploadingPhoto = false;
      if (photoInput) photoInput.value = "";
    }
  }
</script>

<AccountSettingsForm
  section="profile"
  {onUserUpdated}
  {onSaved}
  payload={() => ({
    display_name: displayName,
    handle: handle.trim().replace(/^@+/, ""),
    avatar_url: avatarURL,
  })}
>
  <section class="settings-identity" aria-label="Profile preview">
    <Avatar
      id={user.id}
      name={previewName}
      src={avatarURL}
      size={52}
      loading="eager"
      fetchPriority="auto"
    />
    <div class="settings-identity__meta">
      <strong class="settings-identity__name">{previewName}</strong>
      <span class="settings-identity__handle">
        {previewHandle ? `@${previewHandle}` : "No handle set"}
      </span>
    </div>
    <span class="settings-identity__tag">Preview</span>
  </section>

  <div class="settings-rows">
    <div class="settings-row2">
      <div class="settings-row2__desc">
        <label class="settings-row2__label" for="profile-display-name">Display name</label>
        <p class="settings-row2__hint">Shown in messages, mentions, and your profile card.</p>
      </div>
      <div class="settings-row2__control">
        <input
          id="profile-display-name"
          class="settings-input"
          bind:value={displayName}
          aria-label="Display name"
          maxlength="80"
          autocomplete="name"
        />
      </div>
    </div>

    <div class="settings-row2">
      <div class="settings-row2__desc">
        <label class="settings-row2__label" for="profile-handle">Handle</label>
        <p class="settings-row2__hint">Used in mentions and the quick switcher. Must be unique.</p>
      </div>
      <div class="settings-row2__control">
        <div class="settings-input-group">
          <span class="settings-input-group__prefix" aria-hidden="true">@</span>
          <input
            id="profile-handle"
            class="settings-input settings-input--in-group"
            bind:value={handle}
            aria-label="Handle"
            placeholder="your-handle"
            autocomplete="username"
          />
        </div>
      </div>
    </div>

    <div class="settings-row2">
      <div class="settings-row2__desc">
        <label class="settings-row2__label" for="profile-avatar-url">Profile photo</label>
        <p class="settings-row2__hint">
          Upload a picture, or paste a public image URL. Your initials show when empty.
        </p>
      </div>
      <div class="settings-row2__control">
        <div class="settings-photo-actions">
          <input
            bind:this={photoInput}
            type="file"
            accept="image/*"
            hidden
            aria-label="Profile photo file"
            onchange={(event) => void uploadPhoto(event.currentTarget.files?.[0])}
          />
          <button
            type="button"
            class="settings-button"
            disabled={uploadingPhoto}
            onclick={() => photoInput?.click()}
          >
            {uploadingPhoto ? "Uploading..." : "Upload photo"}
          </button>
          {#if avatarURL}
            <button
              type="button"
              class="settings-linklike"
              onclick={clearAvatar}
              aria-label="Remove avatar"
            >
              Remove
            </button>
          {/if}
        </div>
        <input
          id="profile-avatar-url"
          class="settings-input"
          value={uploadedPhoto ? "" : avatarURL}
          oninput={(event) => {
            avatarURL = event.currentTarget.value;
          }}
          aria-label="Avatar URL"
          placeholder={uploadedPhoto ? "Using your uploaded photo" : "https://example.com/avatar.png"}
          inputmode="url"
        />
        {#if photoStatus}
          <p class="settings-status" class:is-error={photoStatusError} role="status">
            {photoStatus}
          </p>
        {/if}
      </div>
    </div>

    <h3 class="settings-rows__head">Conversation display</h3>

    <div class="settings-row2 settings-row2--toggle">
      <div class="settings-row2__desc">
        <label class="settings-row2__label" for="profile-hide-commentary">Hide agent commentary</label>
        <p class="settings-row2__hint">Keep agent reasoning summaries out of the message timeline.</p>
      </div>
      <div class="settings-row2__control settings-row2__control--end">
        <input
          id="profile-hide-commentary"
          type="checkbox"
          class="settings-switch"
          checked={hideCommentary}
          onchange={(event) => onHideCommentary(event.currentTarget.checked)}
        />
      </div>
    </div>

    <div class="settings-row2 settings-row2--toggle">
      <div class="settings-row2__desc">
        <label class="settings-row2__label" for="profile-hide-tool-calls">Hide tool calls</label>
        <p class="settings-row2__hint">Hide tool execution details while keeping ordinary messages visible.</p>
      </div>
      <div class="settings-row2__control settings-row2__control--end">
        <input
          id="profile-hide-tool-calls"
          type="checkbox"
          class="settings-switch"
          checked={hideToolCalls}
          onchange={(event) => onHideToolCalls(event.currentTarget.checked)}
        />
      </div>
    </div>

    <div class="settings-row2">
      <div class="settings-row2__desc">
        <label class="settings-row2__label" for="profile-user-align">Your message alignment</label>
        <p class="settings-row2__hint">Choose which side of the timeline shows your messages.</p>
      </div>
      <div class="settings-row2__control">
        <select
          id="profile-user-align"
          class="settings-input"
          value={userAlign}
          onchange={(event) => onUserAlign(event.currentTarget.value === "right" ? "right" : "left")}
        >
          <option value="left">Left</option>
          <option value="right">Right</option>
        </select>
      </div>
    </div>

    <div class="settings-row2">
      <div class="settings-row2__desc">
        <label class="settings-row2__label" for="profile-other-align">Other message alignment</label>
        <p class="settings-row2__hint">Choose which side of the timeline shows messages from other people and agents.</p>
      </div>
      <div class="settings-row2__control">
        <select
          id="profile-other-align"
          class="settings-input"
          value={otherAlign}
          onchange={(event) => onOtherAlign(event.currentTarget.value === "right" ? "right" : "left")}
        >
          <option value="left">Left</option>
          <option value="right">Right</option>
        </select>
      </div>
    </div>

    <h3 class="settings-rows__head">Notifications</h3>

    <BrowserNotificationSetting
      {user}
      {isDesktop}
      onChanged={onBrowserNotificationsChanged}
    />
  </div>

</AccountSettingsForm>

<style>
  .settings-photo-actions {
    display: flex;
    align-items: center;
    gap: 12px;
  }
</style>
