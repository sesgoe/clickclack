<script lang="ts">
  import { api, readableAPIError } from "../../lib/api";
  import { channelDisplayTitle } from "../../lib/chat/channels";
  import type { Channel, User } from "../../lib/types";

  type Props = {
    channel: Channel;
    saving?: boolean;
    error?: string;
    canArchive?: boolean;
    workspacePeople?: User[];
    onClose: () => void;
    onArchivedChange: (archived: boolean) => void;
  };

  let {
    channel,
    saving = false,
    error = "",
    canArchive = true,
    workspacePeople = [],
    onClose,
    onArchivedChange,
  }: Props = $props();

  let confirmingArchive = $state(false);
  let members = $state<User[]>([]);
  let membersLoading = $state(false);
  let membersBusy = $state(false);
  let membersError = $state("");

  const archived = $derived(Boolean(channel.archived_at));
  const isPrivate = $derived(channel.kind === "private");
  const channelTitle = $derived(`${isPrivate ? "🔒 " : "#"}${channelDisplayTitle(channel)}`);
  const memberIDs = $derived(new Set(members.map((m) => m.id)));
  const invitableHumans = $derived(
    workspacePeople.filter((person) => person.kind !== "bot" && !memberIDs.has(person.id)),
  );

  $effect(() => {
    if (!isPrivate) {
      members = [];
      return;
    }
    const channelID = channel.id;
    membersLoading = true;
    membersError = "";
    void api<{ members: User[] }>(`/api/channels/${channelID}/members`)
      .then((data) => {
        if (channel.id === channelID) members = data.members ?? [];
      })
      .catch((err) => {
        if (channel.id === channelID) membersError = readableAPIError(err, "Could not load channel members");
      })
      .finally(() => {
        if (channel.id === channelID) membersLoading = false;
      });
  });

  async function addMember(userID: string) {
    if (membersBusy) return;
    membersBusy = true;
    membersError = "";
    try {
      const data = await api<{ members: User[] }>(`/api/channels/${channel.id}/members`, {
        method: "POST",
        body: JSON.stringify({ user_id: userID }),
      });
      members = data.members ?? [];
    } catch (err) {
      membersError = readableAPIError(err, "Could not add member");
    } finally {
      membersBusy = false;
    }
  }

  async function removeMember(userID: string) {
    if (membersBusy) return;
    membersBusy = true;
    membersError = "";
    try {
      const data = await api<{ members: User[] }>(`/api/channels/${channel.id}/members/${userID}`, {
        method: "DELETE",
      });
      members = data.members ?? [];
    } catch (err) {
      membersError = readableAPIError(err, "Could not remove member");
    } finally {
      membersBusy = false;
    }
  }

  function close() {
    if (!saving && !membersBusy) onClose();
  }
</script>

<div class="modal-scrim channel-settings-scrim" role="presentation">
  <button
    class="modal-backdrop"
    type="button"
    aria-label="Close channel settings"
    disabled={saving || membersBusy}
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
      <button type="button" aria-label="Close channel settings" disabled={saving || membersBusy} onclick={close}>
        &times;
      </button>
    </header>

    <div class="channel-settings-content">
      <div>
        <strong class="channel-settings-name">{channelTitle}</strong>
        <p id="channel-settings-description">
          {#if isPrivate}
            Only invited people and workspace bots can see this channel.
          {:else}
            Archived channels move to the Archived section and keep their full message history.
          {/if}
        </p>
      </div>

      {#if isPrivate}
        <div class="channel-members-section">
          <h3>People with access</h3>
          {#if membersError}
            <p class="profile-status error" role="alert">{membersError}</p>
          {/if}
          {#if membersLoading}
            <p class="channel-members-hint">Loading members…</p>
          {:else}
            <ul class="channel-members-list">
              {#each members as member (member.id)}
                <li>
                  <span>{member.display_name}{member.handle ? ` (@${member.handle})` : ""}</span>
                  <button
                    type="button"
                    class="ghost-action channel-member-btn"
                    disabled={membersBusy || members.length <= 1}
                    title={members.length <= 1 ? "A private channel must keep at least one person" : `Remove ${member.display_name}`}
                    onclick={() => void removeMember(member.id)}
                  >
                    Remove
                  </button>
                </li>
              {/each}
            </ul>
            {#if invitableHumans.length > 0}
              <div class="channel-members-add">
                <span>Invite to channel:</span>
                <div class="channel-members-add-list">
                  {#each invitableHumans as person (person.id)}
                    <button
                      type="button"
                      class="ghost-action channel-member-btn"
                      disabled={membersBusy}
                      onclick={() => void addMember(person.id)}
                    >
                      + {person.display_name}
                    </button>
                  {/each}
                </div>
              </div>
            {/if}
          {/if}
          <p class="channel-members-hint">Workspace bots always have access automatically.</p>
        </div>
      {/if}

      {#if error}
        <p class="profile-status error" role="alert">{error}</p>
      {/if}

      {#if !canArchive}
        <div class="profile-actions channel-settings-actions">
          <button type="button" class="ghost-action" disabled={membersBusy} onclick={close}>
            Done
          </button>
        </div>
      {:else if archived}
        <div class="profile-actions channel-settings-actions">
          <button type="button" class="ghost-action" disabled={saving} onclick={close}>
            Cancel
          </button>
          <button
            type="button"
            class="primary-action"
            disabled={saving}
            onclick={() => onArchivedChange(false)}
          >
            {saving ? "Restoring..." : "Restore channel"}
          </button>
        </div>
      {:else if confirmingArchive}
        <p class="channel-settings-warning">
          Archive {channelTitle}? The channel will remain available under Archived.
        </p>
        <div class="profile-actions channel-settings-actions">
          <button
            type="button"
            class="ghost-action"
            disabled={saving}
            onclick={() => (confirmingArchive = false)}
          >
            Cancel
          </button>
          <button
            type="button"
            class="danger-action"
            disabled={saving}
            onclick={() => onArchivedChange(true)}
          >
            {saving ? "Archiving..." : "Archive channel"}
          </button>
        </div>
      {:else}
        <div class="profile-actions channel-settings-actions">
          <button type="button" class="ghost-action" disabled={saving} onclick={close}>
            Cancel
          </button>
          <button
            type="button"
            class="danger-action"
            disabled={saving}
            onclick={() => (confirmingArchive = true)}
          >
            Archive channel
          </button>
        </div>
      {/if}
    </div>
  </div>
</div>
