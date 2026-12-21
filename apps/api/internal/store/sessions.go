package store

import "time"

// SessionLifetime is how long a session lasts after sign-in, and after each
// renewal. A session in use is renewed (RenewedSessionExpiry), so a device that
// keeps using the app never signs out; one left unused this long does.
const SessionLifetime = 365 * 24 * time.Hour

// SessionRenewInterval is how often, at most, a session is renewed, so a
// signed-in client rewrites its session row about once a day, not per request.
const SessionRenewInterval = 24 * time.Hour

// RenewedSessionExpiry returns the new expiry for a live session that expires
// at expiresAt, and false when the session has ended or was renewed within the
// last SessionRenewInterval.
func RenewedSessionExpiry(expiresAt string, now time.Time) (string, bool) {
	current, err := time.Parse(time.RFC3339Nano, expiresAt)
	now = now.UTC()
	if err != nil || !now.Before(current) {
		return "", false
	}
	target := now.Add(SessionLifetime)
	if target.Sub(current) < SessionRenewInterval {
		return "", false
	}
	return target.Format(time.RFC3339Nano), true
}
