package sqlite

import (
	"testing"

	"github.com/openclaw/clickclack/apps/api/internal/store/storetest"
)

func TestDefaultChannelNotificationPreference(t *testing.T) {
	t.Parallel()
	storetest.DefaultChannelNotificationPreference(t, newTestStore(t))
}
