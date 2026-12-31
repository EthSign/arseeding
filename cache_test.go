package arseeding

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCache_GetPeers(t *testing.T) {
	// key->val ,node->weight
	peerMap := map[string]int64{
		"node1": 20,
		"node2": 10,
		"node3": 2,
		"node4": 31,
	}
	c := &Cache{peerMap: peerMap}
	// Rank the discovered peers by weight.
	expectPeers := []string{"node4", "node1", "node2", "node3"}
	peers := c.GetPeers()
	assert.Equal(t, expectPeers, peers)
}
