package config

import (
	"testing"

	"github.com/everFinance/arseeding/config/schema"
	"github.com/stretchr/testify/require"
)

func TestLegacyWhitelistIndex(t *testing.T) {
	w := NewSqliteDb(t.TempDir())
	defer w.Close()
	require.NoError(t, w.Db.Exec("CREATE TABLE ip_rate_whitelists (origin_or_ip text, available numeric, description text)").Error)
	require.NoError(t, w.Db.Exec("CREATE INDEX idx1 ON ip_rate_whitelists (available)").Error)
	for range 2 {
		require.NoError(t, w.Migrate())
		require.True(t, w.Db.Migrator().HasIndex(&schema.IpRateWhitelist{}, "idx1"))
		require.False(t, w.Db.Migrator().HasIndex(&schema.IpRateWhitelist{}, "idx3"))
	}
}
