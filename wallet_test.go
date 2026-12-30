package arseeding

import (
	"crypto/rand"
	"crypto/rsa"
	"os"
	"path/filepath"
	"testing"

	"github.com/everFinance/goar"
	"github.com/everFinance/gojwk"
	"github.com/stretchr/testify/require"
)

func TestLoadBundlerWallet(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	jwk, err := gojwk.PrivateKey(key)
	require.NoError(t, err)
	data, err := gojwk.Marshal(jwk)
	require.NoError(t, err)
	want := goar.NewSignerByPrivateKey(key).Address
	const node = "http://localhost"
	path := filepath.Join(t.TempDir(), "wallet.json")

	t.Run("JSON needs no file", func(t *testing.T) {
		wallet, err := loadBundlerWallet(path, "  "+string(data)+"\n", node)
		require.NoError(t, err)
		require.Equal(t, want, wallet.Signer.Address)
		require.NoFileExists(t, path)
	})

	require.NoError(t, os.WriteFile(path, data, 0600))
	t.Run("blank JSON uses the file", func(t *testing.T) {
		t.Setenv("KEY_JSON", "ignored outside the CLI")
		for _, blank := range []string{"", " \n\t"} {
			wallet, err := loadBundlerWallet(path, blank, node)
			require.NoError(t, err)
			require.Equal(t, want, wallet.Signer.Address)
		}
	})

	t.Run("invalid JSON never falls back or exposes input", func(t *testing.T) {
		for _, invalid := range []string{`{"kty":"secret"}`, `{"d":"secret"`, `{"kty":"RSA"}`} {
			wallet, err := loadBundlerWallet(path, invalid, node)
			require.Nil(t, wallet)
			require.ErrorContains(t, err, "KEY_JSON")
			require.NotContains(t, err.Error(), "secret")
		}
	})
}
