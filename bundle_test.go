package arseeding

import (
	"os"
	"testing"

	"github.com/everFinance/goar"
	"github.com/stretchr/testify/assert"
)

func TestSaveDelItem(t *testing.T) {
	dbPath := "./data/tmp.db"
	signer, err := goar.NewSignerFromPath("./test-keyfile.json") // your key file path
	assert.NoError(t, err)
	bundlSigner, err := goar.NewItemSigner(signer)
	assert.NoError(t, err)
	item, err := bundlSigner.CreateAndSignItem([]byte("data 01"), "", "", nil)
	assert.NoError(t, err)
	s, err := NewBoltStore(dbPath)
	assert.NoError(t, err)
	aa := &Arseeding{
		store: s,
	}
	err = aa.saveItem(item)
	assert.NoError(t, err)
	err = aa.DelItem(item.Id)
	assert.NoError(t, err)
	err = os.RemoveAll(dbPath)
	assert.NoError(t, err)
}

func TestParseAndSaveBundleItems(t *testing.T) {

	arId := "p5lopWlVbGvBiPy5kevaEWtwHHpl0coUeUv9qNQh6NA" // this arTx use bundle type
	dbPath := "./data/tmp.db"
	arNode := "https://arweave.net"
	cli := goar.NewClient(arNode)
	data, err := cli.GetTransactionData(arId)
	assert.NoError(t, err)
	s, err := NewBoltStore(dbPath)
	assert.NoError(t, err)
	aa := &Arseeding{
		store: s,
	}
	err = aa.ParseAndSaveBundleItems(arId, data)
	assert.NoError(t, err)
	err = os.RemoveAll(dbPath)
	assert.NoError(t, err)
}
