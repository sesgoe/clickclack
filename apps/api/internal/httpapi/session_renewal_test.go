package httpapi

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/openclaw/clickclack/apps/api/internal/realtime"
	"github.com/openclaw/clickclack/apps/api/internal/store"
	sqlitestore "github.com/openclaw/clickclack/apps/api/internal/store/sqlite"
)

// A device on an old 30-day session that opens the app gets the session and
// its cookie moved a year out, so the browser doesn't drop the cookie at the
// old expiry. A bearer caller's session is renewed without a cookie.
func TestMeRenewsAnAgingSessionAndItsCookie(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "clickclack.db")
	st, err := sqlitestore.Open("sqlite://" + path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	owner, err := st.EnsureBootstrap(ctx, "Owner", "renewal@example.com")
	if err != nil {
		t.Fatal(err)
	}
	server := New(st, realtime.NewHub(), Options{})
	listener := httptest.NewServer(server.Handler())
	t.Cleanup(listener.Close)
	httpServer := listener.URL
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	for _, transport := range []string{"cookie", "bearer"} {
		session, err := st.CreateSession(ctx, owner.ID)
		if err != nil {
			t.Fatal(err)
		}
		oldExpiry := time.Now().UTC().Add(72 * time.Hour).Format(time.RFC3339Nano)
		if _, err := db.ExecContext(ctx, `UPDATE sessions SET expires_at = ? WHERE id = ?`, oldExpiry, session.ID); err != nil {
			t.Fatal(err)
		}
		me := func() *http.Response {
			t.Helper()
			req, err := http.NewRequest(http.MethodGet, httpServer+"/api/me", nil)
			if err != nil {
				t.Fatal(err)
			}
			if transport == "cookie" {
				req.AddCookie(&http.Cookie{Name: server.cookies.Session, Value: session.Token})
			} else {
				req.Header.Set("Authorization", "Bearer "+session.Token)
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("%s: /api/me returned %d", transport, resp.StatusCode)
			}
			return resp
		}

		before := time.Now().UTC()
		resp := me()
		var stored string
		if err := db.QueryRowContext(ctx, `SELECT expires_at FROM sessions WHERE id = ?`, session.ID).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		expiry, err := time.Parse(time.RFC3339Nano, stored)
		if err != nil || expiry.Before(before.Add(store.SessionLifetime)) {
			t.Fatalf("%s: stored expiry %s, want a year from now", transport, stored)
		}
		var cookie *http.Cookie
		for _, c := range resp.Cookies() {
			if c.Name == server.cookies.Session {
				cookie = c
			}
		}
		if transport == "bearer" {
			if cookie != nil {
				t.Fatalf("bearer: got a session cookie %v, want none", cookie)
			}
			continue
		}
		if cookie == nil || cookie.Value != session.Token || !cookie.HttpOnly {
			t.Fatalf("cookie: got %v, want the same session's cookie sent again", cookie)
		}
		if cookie.Expires.Before(before.Add(store.SessionLifetime - time.Minute)) {
			t.Fatalf("cookie: expires %s, want a year from now", cookie.Expires)
		}

		// Within the day it is not rewritten again.
		for _, c := range me().Cookies() {
			if c.Name == server.cookies.Session {
				t.Fatalf("cookie: sent again on the second request within a day")
			}
		}
	}
}
