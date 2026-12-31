package arseeding

import (
	"io"
	"os"
	"testing"

	"github.com/everFinance/goar/utils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTempFile(t *testing.T) {
	file, err := os.CreateTemp(".", "arseed")
	assert.NoError(t, err)
	t.Log(file.Name())
	defer func() {
		file.Close()
		os.Remove(file.Name())
	}()
}

func TestDataSizeByStream(t *testing.T) {
	itemBinary, err := os.ReadFile("test.item")
	require.NoError(t, err)
	item, err := utils.DecodeBundleItem(itemBinary)
	require.NoError(t, err)
	require.Nil(t, item.DataReader)
	want, err := utils.Base64Decode(item.Data)
	require.NoError(t, err)

	binaryStream, err := os.Open("test.item")
	require.NoError(t, err)
	defer binaryStream.Close()
	streamed, err := utils.DecodeBundleItemStream(binaryStream)
	require.NoError(t, err)
	require.NotNil(t, streamed.DataReader)
	defer os.Remove(streamed.DataReader.Name())
	defer streamed.DataReader.Close()
	got, err := io.ReadAll(streamed.DataReader)
	require.NoError(t, err)
	require.Equal(t, want, got)
}
