package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
)

// adminUserSignOut ends every session of one account, for a lost or stolen
// device: each of its devices drops to the sign-in screen on its next request,
// and their push subscriptions stop with the sessions.
func adminUserSignOut(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("admin user sign-out", flag.ExitOnError)
	data := flags.String("data", defaultData(), "data directory")
	dbURL := flags.String("db", defaultDB(), "database URL")
	email := flags.String("email", "", "account email or handle")
	userID := flags.String("user", "", "account user id")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if (*email == "") == (*userID == "") {
		return errors.New("usage: clickclack admin user sign-out (--email EMAIL | --user USER_ID)")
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
	id := strings.TrimSpace(*userID)
	if id == "" {
		login, err := st.GetPasswordLogin(ctx, *email)
		if err != nil {
			return fmt.Errorf("no account found for %q: %w", *email, err)
		}
		id = login.User.ID
	}
	ended, err := st.RevokeUserSessions(ctx, id)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "signed out %d session(s) for %s\n", ended, id)
	return nil
}
