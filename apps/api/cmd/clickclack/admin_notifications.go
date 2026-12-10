package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/openclaw/clickclack/apps/api/internal/store"
)

const adminUserNotificationsUsage = "usage: clickclack admin user notifications (--user USER_ID | --email EMAIL_OR_HANDLE) [--default all|mentions|muted] [--channel CHANNEL_ID --preference all|mentions|muted]..."

// adminUserNotifications sets or shows another user's channel notification
// preferences: the default every channel without an explicit setting follows
// (rooms created later included), and explicit per-channel settings. It
// exists for accounts whose owner will not open the settings page. It always
// ends by printing the user's default and every explicit per-channel setting.
func adminUserNotifications(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("admin user notifications", flag.ContinueOnError)
	data := flags.String("data", defaultData(), "data directory")
	dbURL := flags.String("db", defaultDB(), "database URL")
	email := flags.String("email", "", "account email or handle")
	userID := flags.String("user", "", "account user id")
	defaultPreference := flags.String("default", "", "preference for channels without an explicit setting: all, mentions, or muted")
	var channels, preferences []string
	flags.Func("channel", "channel id to set; pair each with --preference (repeatable)", func(value string) error {
		channels = append(channels, strings.TrimSpace(value))
		return nil
	})
	flags.Func("preference", "preference for the matching --channel: all, mentions, or muted (repeatable)", func(value string) error {
		preferences = append(preferences, strings.TrimSpace(value))
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 || (strings.TrimSpace(*email) == "") == (strings.TrimSpace(*userID) == "") {
		return errors.New(adminUserNotificationsUsage)
	}
	if len(channels) != len(preferences) {
		return fmt.Errorf("each --channel needs one --preference (got %d channels, %d preferences)", len(channels), len(preferences))
	}
	// Check every value before writing any, so a typo cannot leave half the
	// requested changes applied.
	if *defaultPreference != "" && !isChannelNotificationPreference(*defaultPreference) {
		return fmt.Errorf("--default must be all, mentions, or muted, not %q", *defaultPreference)
	}
	for _, preference := range preferences {
		if !isChannelNotificationPreference(preference) {
			return fmt.Errorf("--preference must be all, mentions, or muted, not %q", preference)
		}
	}
	st, err := openStore(resolveDB(*data, *dbURL))
	if err != nil {
		return err
	}
	defer st.Close()
	ctx := context.Background()
	if err := st.Migrate(ctx); err != nil {
		return err
	}
	user, err := adminLookupUser(ctx, st, strings.TrimSpace(*userID), strings.TrimSpace(*email))
	if err != nil {
		return err
	}
	if *defaultPreference != "" {
		if err := st.SetDefaultChannelNotificationPreference(ctx, user.ID, *defaultPreference); err != nil {
			return fmt.Errorf("--default %q: %w", *defaultPreference, err)
		}
	}
	for index, channelID := range channels {
		if err := st.UpsertChannelNotificationSettings(ctx, store.ChannelNotificationInput{
			ChannelID:  channelID,
			UserID:     user.ID,
			Preference: preferences[index],
		}); err != nil {
			return fmt.Errorf("--channel %s --preference %s: %w", channelID, preferences[index], err)
		}
	}
	return printUserNotifications(ctx, st, user.ID, out)
}

func isChannelNotificationPreference(value string) bool {
	switch value {
	case store.ChannelNotifyAll, store.ChannelNotifyMentions, store.ChannelNotifyMuted:
		return true
	}
	return false
}

func adminLookupUser(ctx context.Context, st databaseStore, userID, email string) (store.User, error) {
	if userID != "" {
		user, err := st.GetUser(ctx, userID)
		if errors.Is(err, sql.ErrNoRows) {
			return store.User{}, fmt.Errorf("no user found for id %q", userID)
		}
		return user, err
	}
	login, err := st.GetPasswordLogin(ctx, email)
	if err != nil {
		return store.User{}, fmt.Errorf("no account found for %q: %w", email, err)
	}
	return login.User, nil
}

func printUserNotifications(ctx context.Context, st databaseStore, userID string, out io.Writer) error {
	user, err := st.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	defaultPreference := store.ChannelNotifyAll
	if user.NotificationSettings != nil && user.NotificationSettings.DefaultChannelPreference != "" {
		defaultPreference = user.NotificationSettings.DefaultChannelPreference
	}
	rows, err := st.ListChannelNotificationSettings(ctx, userID)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "user=%s name=%q default=%s\n", user.ID, user.DisplayName, defaultPreference)
	for _, row := range rows {
		fmt.Fprintf(out, "channel=%s name=%q preference=%s\n", row.ChannelID, row.ChannelName, row.Preference)
	}
	return nil
}
