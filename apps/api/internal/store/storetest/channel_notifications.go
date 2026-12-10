package storetest

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/openclaw/clickclack/apps/api/internal/store"
)

// DefaultChannelNotificationPreference exercises a user's default channel
// preference on both databases: channels without an explicit row follow it
// (including channels created after it was set), an explicit row wins over
// it, and a user who never set one keeps the historical `all`.
func DefaultChannelNotificationPreference(t *testing.T, st store.Store) {
	t.Helper()
	ctx := context.Background()
	suffix := fmt.Sprint(time.Now().UnixNano())
	owner, err := st.CreateUser(ctx, store.CreateUserInput{DisplayName: "Owner", Email: suffix + "-owner@defaults.test"})
	if err != nil {
		t.Fatal(err)
	}
	member, err := st.CreateUser(ctx, store.CreateUserInput{DisplayName: "Laura", Email: suffix + "-laura@defaults.test"})
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := st.CreateWorkspace(ctx, store.CreateWorkspaceInput{Name: "House", Slug: "house-" + suffix}, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddWorkspaceMember(ctx, workspace.ID, member.ID, store.WorkspaceRoleMember); err != nil {
		t.Fatal(err)
	}
	general, _, err := st.CreateChannel(ctx, store.CreateChannelInput{WorkspaceID: workspace.ID, UserID: owner.ID, Name: "general", Kind: "public"})
	if err != nil {
		t.Fatal(err)
	}
	const pushoverKey = "l12345678901234567890123456789"
	if _, err := st.UpdateCurrentUser(ctx, store.UpdateCurrentUserInput{
		UserID:               member.ID,
		NotificationSettings: &store.NotificationSettings{PushoverEnabled: true, PushoverUserKey: pushoverKey},
	}); err != nil {
		t.Fatal(err)
	}

	preference := func(channelID, userID string) string {
		t.Helper()
		got, err := st.GetChannelNotificationPreference(ctx, channelID, userID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	pushed := func(channelID string) bool {
		t.Helper()
		message, _, err := st.CreateMessage(ctx, store.CreateMessageInput{ChannelID: channelID, AuthorID: owner.ID, Body: "dinner is ready"})
		if err != nil {
			t.Fatal(err)
		}
		recipients, err := st.ListPushNotificationRecipients(ctx, message.ID, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, recipient := range recipients {
			if recipient.UserID == member.ID {
				return true
			}
		}
		return false
	}
	defaultOf := func(userID string) string {
		t.Helper()
		user, err := st.GetUser(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		if user.NotificationSettings == nil {
			t.Fatalf("expected notification settings on %s", userID)
		}
		return user.NotificationSettings.DefaultChannelPreference
	}

	// Nobody set a default: both the user with a settings row and the one
	// without keep the historical `all`.
	if got := preference(general.ID, owner.ID); got != store.ChannelNotifyAll {
		t.Fatalf("owner without a settings row: preference %q, want all", got)
	}
	if got := defaultOf(owner.ID); got != store.ChannelNotifyAll {
		t.Fatalf("owner without a settings row: default %q, want all", got)
	}
	if got := preference(general.ID, member.ID); got != store.ChannelNotifyAll {
		t.Fatalf("member with default all: preference %q, want all", got)
	}
	if !pushed(general.ID) {
		t.Fatal("member with default all should be a push recipient")
	}

	if err := st.SetDefaultChannelNotificationPreference(ctx, member.ID, "loud"); err == nil {
		t.Fatal("expected an invalid default to be rejected")
	}
	if err := st.SetDefaultChannelNotificationPreference(ctx, member.ID, store.ChannelNotifyMuted); err != nil {
		t.Fatal(err)
	}
	user, err := st.GetUser(ctx, member.ID)
	if err != nil {
		t.Fatal(err)
	}
	if settings := user.NotificationSettings; settings == nil || !settings.PushoverEnabled || settings.PushoverUserKey != pushoverKey || settings.DefaultChannelPreference != store.ChannelNotifyMuted {
		t.Fatalf("setting the default must keep Pushover settings: %#v", settings)
	}
	if got := preference(general.ID, member.ID); got != store.ChannelNotifyMuted {
		t.Fatalf("muted default without a row: preference %q, want muted", got)
	}
	if pushed(general.ID) {
		t.Fatal("muted default without a row should not push")
	}

	// A room created after the default was set (as a bot would) follows it.
	later, _, err := st.CreateChannel(ctx, store.CreateChannelInput{WorkspaceID: workspace.ID, UserID: owner.ID, Name: "laundry", Kind: "public"})
	if err != nil {
		t.Fatal(err)
	}
	if got := preference(later.ID, member.ID); got != store.ChannelNotifyMuted {
		t.Fatalf("new room under a muted default: preference %q, want muted", got)
	}
	if pushed(later.ID) {
		t.Fatal("new room under a muted default should not push")
	}

	// An explicit row wins over the default.
	if err := st.UpsertChannelNotificationSettings(ctx, store.ChannelNotificationInput{ChannelID: general.ID, UserID: member.ID, Preference: store.ChannelNotifyAll}); err != nil {
		t.Fatal(err)
	}
	if got := preference(general.ID, member.ID); got != store.ChannelNotifyAll {
		t.Fatalf("explicit all under a muted default: preference %q, want all", got)
	}
	if !pushed(general.ID) {
		t.Fatal("explicit all should push despite a muted default")
	}
	if pushed(later.ID) {
		t.Fatal("an explicit row for one room must not unmute another")
	}
	rows, err := st.ListChannelNotificationSettings(ctx, member.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ChannelID != general.ID || rows[0].ChannelName != "general" || rows[0].Preference != store.ChannelNotifyAll {
		t.Fatalf("explicit rows: %#v", rows)
	}

	// A profile update that only knows the Pushover fields keeps the default;
	// one that names a default replaces it.
	state, err := st.UpdateCurrentUser(ctx, store.UpdateCurrentUserInput{
		UserID:               member.ID,
		NotificationSettings: &store.NotificationSettings{PushoverEnabled: true, PushoverUserKey: pushoverKey},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := state.User.NotificationSettings.DefaultChannelPreference; got != store.ChannelNotifyMuted {
		t.Fatalf("Pushover-only update changed the default to %q", got)
	}
	if _, err := st.UpdateCurrentUser(ctx, store.UpdateCurrentUserInput{
		UserID:               member.ID,
		NotificationSettings: &store.NotificationSettings{DefaultChannelPreference: "loud"},
	}); err == nil {
		t.Fatal("expected an invalid default in a profile update to be rejected")
	}
	state, err = st.UpdateCurrentUser(ctx, store.UpdateCurrentUserInput{
		UserID:               member.ID,
		NotificationSettings: &store.NotificationSettings{PushoverEnabled: true, PushoverUserKey: pushoverKey, DefaultChannelPreference: store.ChannelNotifyAll},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := state.User.NotificationSettings.DefaultChannelPreference; got != store.ChannelNotifyAll {
		t.Fatalf("profile update default: %q, want all", got)
	}
	if got := preference(later.ID, member.ID); got != store.ChannelNotifyAll {
		t.Fatalf("default back to all: preference %q, want all", got)
	}
	if !pushed(later.ID) {
		t.Fatal("default back to all should push again")
	}
}
