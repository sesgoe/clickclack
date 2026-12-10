package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/openclaw/clickclack/apps/api/internal/store"
	sqlitestore "github.com/openclaw/clickclack/apps/api/internal/store/sqlite"
)

type notificationsCLIFixture struct {
	dataDir, dbURL string
	member         store.User
	general        store.Channel
	laundry        store.Channel
}

func newNotificationsCLIFixture(t *testing.T) notificationsCLIFixture {
	t.Helper()
	dataDir := t.TempDir()
	dbURL := "sqlite://" + filepath.Join(dataDir, "clickclack.db")
	st, err := sqlitestore.Open(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	owner, err := st.CreateUser(ctx, store.CreateUserInput{DisplayName: "Ses", Email: "ses@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	member, err := st.CreateUser(ctx, store.CreateUserInput{DisplayName: "Laura", Email: "laura@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := st.CreateWorkspace(ctx, store.CreateWorkspaceInput{Name: "House", Slug: "house"}, owner.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddWorkspaceMember(ctx, workspace.ID, member.ID, store.WorkspaceRoleMember); err != nil {
		t.Fatal(err)
	}
	fixture := notificationsCLIFixture{dataDir: dataDir, dbURL: dbURL, member: member}
	for name, target := range map[string]*store.Channel{"general": &fixture.general, "laundry": &fixture.laundry} {
		*target, _, err = st.CreateChannel(ctx, store.CreateChannelInput{WorkspaceID: workspace.ID, UserID: owner.ID, Name: name, Kind: "public"})
		if err != nil {
			t.Fatal(err)
		}
	}
	return fixture
}

func runAdminUserNotifications(t *testing.T, fixture notificationsCLIFixture, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := adminUserNotifications(append([]string{"--data", fixture.dataDir, "--db", fixture.dbURL}, args...), &out)
	return out.String(), err
}

func TestAdminUserNotificationsSetsDefaultAndChannels(t *testing.T) {
	fixture := newNotificationsCLIFixture(t)

	out, err := runAdminUserNotifications(t, fixture, "--email", "LAURA@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if want := "user=" + fixture.member.ID + " name=\"Laura\" default=all\n"; out != want {
		t.Fatalf("show before any change: got %q, want %q", out, want)
	}

	out, err = runAdminUserNotifications(t, fixture, "--user", fixture.member.ID, "--default", "muted",
		"--channel", fixture.general.ID, "--preference", "all",
		"--channel", fixture.laundry.ID, "--preference", "mentions")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"default=muted",
		"channel=" + fixture.general.ID + " name=\"general\" preference=all",
		"channel=" + fixture.laundry.ID + " name=\"laundry\" preference=mentions",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output %q is missing %q", out, want)
		}
	}

	st, err := sqlitestore.Open(fixture.dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	if got, err := st.GetChannelNotificationPreference(ctx, fixture.general.ID, fixture.member.ID); err != nil || got != store.ChannelNotifyAll {
		t.Fatalf("general: got %q, %v", got, err)
	}
	if got, err := st.GetChannelNotificationPreference(ctx, fixture.laundry.ID, fixture.member.ID); err != nil || got != store.ChannelNotifyMentions {
		t.Fatalf("laundry: got %q, %v", got, err)
	}
}

func TestAdminUserNotificationsRejectsBadInput(t *testing.T) {
	fixture := newNotificationsCLIFixture(t)
	for name, args := range map[string][]string{
		"no user":             {"--default", "muted"},
		"both user and email": {"--user", fixture.member.ID, "--email", "laura@example.com"},
		"unknown email":       {"--email", "nobody@example.com"},
		"bad default":         {"--user", fixture.member.ID, "--default", "loud"},
		"unpaired channel":    {"--user", fixture.member.ID, "--channel", fixture.general.ID},
		"bad preference":      {"--user", fixture.member.ID, "--channel", fixture.general.ID, "--preference", "loud"},
		"unknown channel":     {"--user", fixture.member.ID, "--channel", "chn_missing", "--preference", "all"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := runAdminUserNotifications(t, fixture, args...); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
	out, err := runAdminUserNotifications(t, fixture, "--user", fixture.member.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "default=all") || strings.Contains(out, "channel=") {
		t.Fatalf("rejected input changed settings: %q", out)
	}
}
