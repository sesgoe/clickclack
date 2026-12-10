<script lang="ts">
  import { api, readableAPIError } from "../../lib/api";
  import { channelDisplayTitle } from "../../lib/chat/channels";
  import type { Channel, WorkspaceMember } from "../../lib/types";

  type ChannelAudience = {
    restricted: boolean;
    member_user_ids: string[];
  };

  type Props = {
    channel: Channel;
    saving?: boolean;
    error?: string;
    canManageAudience?: boolean;
    currentUserID?: string;
    workspaceMembers?: WorkspaceMember[];
    workspaceMembersLoading?: boolean;
    onClose: () => void;
    onArchivedChange: (archived: boolean) => void;
    onAudienceChange?: (
      restricted: boolean,
      memberUserIDs: string[],
      nextKind?: "public" | "private",
    ) => Promise<ChannelAudience | null>;
  };

  let {
    channel,
    saving = false,
    error = "",
    canManageAudience = false,
    currentUserID = "",
    workspaceMembers = [],
    workspaceMembersLoading = false,
    onClose,
    onArchivedChange,
    onAudienceChange,
  }: Props = $props();

  let confirmingArchive = $state(false);
  let audience = $state<ChannelAudience | null>(null);
  let audienceLoading = $state(false);
  let audienceBusy = $state(false);
  let audienceError = $state("");

  const archived = $derived(Boolean(channel.archived_at));
  const isPrivate = $derived(channel.kind === "private");
  const isGuestChannel = $derived(channel.name === "guest");
  const channelTitle = $derived(`${isPrivate ? "🔒 " : "#"}${channelDisplayTitle(channel)}`);
  const nonGuestMembers = $derived(
    workspaceMembers.filter((member) => member.role !== "guest"),
  );
  const memberByID = $derived(
    new Map(nonGuestMembers.map((member) => [member.user.id, member])),
  );
  const audienceIDSet = $derived(new Set(audience?.member_user_ids ?? []));
  const invitedHumans = $derived(
    (audience?.member_user_ids ?? [])
      .map((id) => memberByID.get(id)?.user)
      .filter((person): person is NonNullable<typeof person> => Boolean(person) && person.kind !== "bot")
      .sort((a, b) => a.display_name.localeCompare(b.display_name)),
  );
  const invitableHumans = $derived(
    nonGuestMembers
      .map((member) => member.user)
      .filter((person) => person.kind !== "bot" && !audienceIDSet.has(person.id))
      .sort((a, b) => a.display_name.localeCompare(b.display_name)),
  );
  const allWorkspaceBotIDs = $derived(
    nonGuestMembers
      .filter((member) => member.user.kind === "bot")
      .map((member) => member.user.id),
  );
  const membersReady = $derived(!workspaceMembersLoading && workspaceMembers.length > 0);

  $effect(() => {
    if (!canManageAudience || isGuestChannel) {
      audience = null;
      audienceLoading = false;
      audienceError = "";
      return;
    }
    const channelID = channel.id;
    audienceLoading = true;
    audienceError = "";
    void api<ChannelAudience>(`/api/channels/${channelID}/audience`)
      .then((data) => {
        if (channel.id === channelID) {
          audience = {
            restricted: Boolean(data.restricted),
            member_user_ids: data.member_user_ids ?? [],
          };
        }
      })
      .catch((err) => {
        if (channel.id === channelID) {
          audienceError = readableAPIError(err, "Could not load channel access");
        }
      })
      .finally(() => {
        if (channel.id === channelID) audienceLoading = false;
      });
  });

  function currentBotIDs(): string[] {
    if (audience?.restricted) {
      return audience.member_user_ids.filter((id) => memberByID.get(id)?.user.kind === "bot");
    }
    return allWorkspaceBotIDs;
  }

  async function addHuman(userID: string) {
    if (audienceBusy || !onAudienceChange || !audience) return;
    audienceBusy = true;
    audienceError = "";
    try {
      const nextIDs = Array.from(new Set([...audience.member_user_ids, userID]));
      const updated = await onAudienceChange(true, nextIDs);
      if (updated) audience = updated;
    } catch (err) {
      audienceError = readableAPIError(err, "Could not add member");
    } finally {
      audienceBusy = false;
    }
  }

  async function removeHuman(userID: string) {
    if (audienceBusy || !onAudienceChange || !audience) return;
    audienceBusy = true;
    audienceError = "";
    try {
      const nextIDs = audience.member_user_ids.filter((id) => id !== userID);
      const updated = await onAudienceChange(true, nextIDs);
      if (updated) audience = updated;
    } catch (err) {
      audienceError = readableAPIError(err, "Could not remove member");
    } finally {
      audienceBusy = false;
    }
  }

  async function makePrivate() {
    if (audienceBusy || !onAudienceChange || !membersReady || !currentUserID) return;
    audienceBusy = true;
    audienceError = "";
    try {
      const nextIDs = Array.from(new Set([currentUserID, ...currentBotIDs()]));
      const updated = await onAudienceChange(true, nextIDs, "private");
      if (updated) audience = updated;
    } catch (err) {
      audienceError = readableAPIError(err, "Could not make channel private");
    } finally {
      audienceBusy = false;
    }
  }

  async function makePublic() {
    if (audienceBusy || !onAudienceChange) return;
    audienceBusy = true;
    audienceError = "";
    try {
      const updated = await onAudienceChange(false, [], "public");
      if (updated) audience = updated;
    } catch (err) {
      audienceError = readableAPIError(err, "Could not make channel public");
    } finally {
      audienceBusy = false;
    }
  }

  function close() {
    if (!saving && !audienceBusy) onClose();
  }
</script>

<div class="modal-scrim channel-settings-scrim" role="presentation">
  <button
    class="modal-backdrop"
    type="button"
    aria-label="Close channel settings"
    disabled={saving || audienceBusy}
    onclick={close}
  ></button>
  <div
    class="profile-modal channel-settings-modal"
    role="dialog"
    aria-modal="true"
    aria-labelledby="channel-settings-title"
    aria-describedby="channel-settings-description"
  >
    <header>
      <div>
        <p>{isPrivate ? "Private channel" : "Channel"}</p>
        <h2 id="channel-settings-title">Channel settings</h2>
      </div>
      <button type="button" aria-label="Close channel settings" disabled={saving || audienceBusy} onclick={close}>
        &times;
      </button>
    </header>

    <div class="channel-settings-content">
      <div>
        <strong class="channel-settings-name">{channelTitle}</strong>
        <p id="channel-settings-description">
          {#if isPrivate}
            Only invited people can see this channel. Workspace bots are included automatically.
          {:else}
            Archived channels move to the Archived section and keep their full message history.
          {/if}
        </p>
      </div>

      {#if canManageAudience && onAudienceChange && !isGuestChannel}
        <section class="channel-members-section" aria-label="Channel access">
          {#if isPrivate}
            <h3>Members</h3>
            {#if audienceError}
              <p class="profile-status error" role="alert">{audienceError}</p>
            {/if}
            {#if audienceLoading || !membersReady}
              <p class="channel-members-hint">Loading members…</p>
            {:else}
              <ul class="channel-members-list">
                {#each invitedHumans as member (member.id)}
                  <li>
                    <span>{member.display_name}{member.handle ? ` (@${member.handle})` : ""}</span>
                    <button
                      type="button"
                      class="ghost-action channel-member-btn"
                      disabled={audienceBusy || invitedHumans.length <= 1 || member.id === currentUserID}
                      title={member.id === currentUserID
                        ? "You cannot remove yourself here"
                        : invitedHumans.length <= 1
                          ? "A private channel must keep at least one person"
                          : `Remove ${member.display_name}`}
                      onclick={() => void removeHuman(member.id)}
                    >
                      Remove
                    </button>
                  </li>
                {/each}
              </ul>
              {#if invitableHumans.length > 0}
                <div class="channel-members-add">
                  <span>Add person:</span>
                  <div class="channel-members-add-list">
                    {#each invitableHumans as person (person.id)}
                      <button
                        type="button"
                        class="ghost-action channel-member-btn"
                        disabled={audienceBusy}
                        onclick={() => void addHuman(person.id)}
                      >
                        + {person.display_name}
                      </button>
                    {/each}
                  </div>
                </div>
              {:else}
                <p class="channel-members-hint">Everyone in the workspace is already in this channel.</p>
              {/if}
              <div>
                <button
                  type="button"
                  class="ghost-action channel-member-btn"
                  disabled={audienceBusy}
                  onclick={() => void makePublic()}
                >
                  Make public
                </button>
              </div>
            {/if}
          {:else}
            <h3>Visibility</h3>
            {#if audienceError}
              <p class="profile-status error" role="alert">{audienceError}</p>
            {/if}
            <p class="channel-members-hint">
              Restrict this channel to yourself and bots so other people cannot see it.
            </p>
            <div>
              <button
                type="button"
                class="ghost-action channel-member-btn"
                disabled={audienceBusy || audienceLoading || !membersReady || !currentUserID}
                onclick={() => void makePrivate()}
              >
                Make private
              </button>
            </div>
          {/if}
        </section>
      {/if}

      {#if error}
        <p class="profile-status error" role="alert">{error}</p>
      {/if}

      {#if archived}
        <div class="profile-actions channel-settings-actions">
          <button type="button" class="ghost-action" disabled={saving || audienceBusy} onclick={close}>
            Cancel
          </button>
          <button
            type="button"
            class="primary-action"
            disabled={saving || audienceBusy}
            onclick={() => onArchivedChange(false)}
          >
            {saving ? "Restoring..." : "Restore channel"}
          </button>
        </div>
      {:else if confirmingArchive}
        <p class="channel-settings-warning">
          Archive {channelTitle}? The channel will remain available to members under Archived.
        </p>
        <div class="profile-actions channel-settings-actions">
          <button
            type="button"
            class="ghost-action"
            disabled={saving || audienceBusy}
            onclick={() => (confirmingArchive = false)}
          >
            Cancel
          </button>
          <button
            type="button"
            class="danger-action"
            disabled={saving || audienceBusy}
            onclick={() => onArchivedChange(true)}
          >
            {saving ? "Archiving..." : "Archive channel"}
          </button>
        </div>
      {:else}
        <div class="profile-actions channel-settings-actions">
          <button type="button" class="ghost-action" disabled={saving || audienceBusy} onclick={close}>
            Cancel
          </button>
          <button
            type="button"
            class="danger-action"
            disabled={saving || audienceBusy}
            onclick={() => (confirmingArchive = true)}
          >
            Archive channel
          </button>
        </div>
      {/if}
    </div>
  </div>
</div>
