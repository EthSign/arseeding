package sdk

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNativeUpload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bundle/data" || r.Method != "POST" || r.Header.Get("X-API-KEY") != "test-key" || r.URL.Query().Get("Content-Type") != "application/json" {
			t.Error("unexpected upload request")
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != "{}" {
			t.Error("invalid body")
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"itemId":"test-id","size":1100}`)
	}))
	defer srv.Close()
	result, err := New(srv.URL).SubmitNativeData("test-key", []byte("{}"), "application/json", nil)
	require.NoError(t, err)
	require.Equal(t, "test-id", result.ItemId)
	require.Equal(t, int64(1100), result.Size)
}
