package postgres

import (
	"testing"

	"github.com/openclaw/clickclack/apps/api/internal/store/storetest"
)

func TestDefaultChannelNotificationPreference(t *testing.T) {
	st := newIsolatedPostgresTestStore(t)
	if err := st.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	storetest.DefaultChannelNotificationPreference(t, st)
}
