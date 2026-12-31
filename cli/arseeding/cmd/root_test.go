package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/everFinance/arseeding/schema"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestWalletConfig(t *testing.T) {
	oldCfg, oldFile := cfg, cfgFile
	t.Cleanup(func() {
		cfg, cfgFile = oldCfg, oldFile
		viper.Reset()
	})
	t.Setenv("NO_FEE_API_KEY", "test-key")
	t.Setenv("ROLLUPKEYJSON", "")
	t.Setenv("ROLLUPKEYPATH", "")
	cfgFile = filepath.Join(t.TempDir(), "arseeding.yaml")
	for _, tc := range []struct {
		name, yaml, envPath, envJSON, wantPath, wantJSON string
	}{
		{"existing config", "rollupKeyPath: wallet.json", "", "", "wallet.json", ""},
		{"inline JSON", `rollupKeyJSON: '{"source":"yaml"}'`, "", "", "", `{"source":"yaml"}`},
		{"environment only", "{}", "env.json", `{"source":"env"}`, "env.json", `{"source":"env"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			viper.Reset()
			cfg = schema.Config{}
			t.Setenv("KEY_PATH", tc.envPath)
			t.Setenv("KEY_JSON", tc.envJSON)
			require.NoError(t, os.WriteFile(cfgFile, []byte(tc.yaml), 0600))
			initConfig()
			require.Equal(t, "test-key", cfg.NoFeeAPIKey)
			require.Equal(t, tc.wantPath, cfg.RollupKeyPath)
			require.Equal(t, tc.wantJSON, cfg.RollupKeyJSON)
		})
	}
}
