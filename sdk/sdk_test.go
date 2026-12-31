package sdk

import (
	"crypto/rand"
	"crypto/rsa"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/everFinance/goar"
	"github.com/everFinance/goar/utils"
	"github.com/stretchr/testify/require"
)

func TestSignedUpload(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 4096)
	require.NoError(t, err)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bundle/tx" || r.Header.Get("X-API-KEY") != "test-key" || r.Header.Get("Sort") != "true" {
			t.Error("wrong signed upload request")
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		item, err := utils.DecodeBundleItem(body)
		if err != nil || utils.VerifyBundleItem(*item) != nil {
			t.Error("invalid item")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"itemId":"signed"}`)
	}))
	defer srv.Close()
	client, err := NewSDK(srv.URL, goar.NewSignerByPrivateKey(key))
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "index.html"), []byte("test"), 0600))
	orders, id, err := client.UploadFolderWithSequence(dir, 1, "", "test-key")
	require.NoError(t, err)
	require.Len(t, orders, 2)
	require.Equal(t, "signed", id)
}
