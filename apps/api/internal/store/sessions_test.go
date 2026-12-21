package store

import (
	"testing"
	"time"
)

func TestRenewedSessionExpiry(t *testing.T) {
	now := time.Date(2026, 12, 21, 15, 0, 0, 0, time.UTC)
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339Nano) }
	want := now.Add(SessionLifetime).Format(time.RFC3339Nano)
	for name, tc := range map[string]struct {
		expiresAt string
		renewed   bool
	}{
		"a 30-day session three days from its end": {at(3 * 24 * time.Hour), true},
		"one renewed more than a day ago":          {at(SessionLifetime - 25*time.Hour), true},
		"one renewed within the day":               {at(SessionLifetime - time.Hour), false},
		"one already ended":                        {at(-time.Second), false},
		"one ending this instant":                  {at(0), false},
		"an unreadable expiry":                     {"invalid", false},
	} {
		got, renewed := RenewedSessionExpiry(tc.expiresAt, now)
		if renewed != tc.renewed {
			t.Errorf("%s: renewed = %v, want %v", name, renewed, tc.renewed)
		}
		if renewed && got != want {
			t.Errorf("%s: expiry = %s, want %s", name, got, want)
		}
	}
}
